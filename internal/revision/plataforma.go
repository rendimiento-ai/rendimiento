package revision

import (
	"slices"
	"strings"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- What rendimiento renders: rendimiento.yaml ----
//
// The app's variables (a password written in env instead of a secret,
// debugging on) and its ingress (HTTPS turned off, CORS open to every
// origin with credentials). A literal secret stops the deploy, as one in
// the code does; the rest warns.

// depuracion are variables that turn debugging on, and the values that do.
var depuracion = map[string][]string{
	"DEBUG": {"1", "true", "True", "TRUE", "yes", "on"}, "FLASK_DEBUG": {"1", "true"}, "DJANGO_DEBUG": {"1", "true", "True"},
	"APP_DEBUG": {"1", "true"}, "NODE_ENV": {"development"}, "FLASK_ENV": {"development"}, "RAILS_ENV": {"development"},
}

// plataforma are the findings in the spec.
func plataforma(sp spec.Spec) []Hallazgo {
	var out []Hallazgo
	for _, s := range sp.Services {
		out = append(out, variables(s.Name, s.Env)...)
		if s.Ingress == nil || !s.HasIngress() {
			continue
		}
		a := s.Ingress.Annotations
		if k := "nginx.ingress.kubernetes.io/ssl-redirect"; strings.EqualFold(strings.TrimSpace(a[k]), "false") {
			{
				out = append(out, Hallazgo{
					Huella: huella("plataforma", "ssl-redirect", s.Name), Clase: Plataforma, OWASP: A02, Gravedad: Alta,
					Title:     M("HTTPS is not enforced for %s", s.Name),
					Reason:    M("With ssl-redirect off, a visitor who types the address without https stays on plain HTTP, where their requests and cookies can be read."),
					Fix:       M("Take the annotation %s out of rendimiento.yaml, so HTTP is sent to HTTPS.", k),
					Evidencia: Evidencia{Archivo: spec.FileName, Muestra: k + ": " + a[k]},
				})
			}
		}
		origin := strings.TrimSpace(a["nginx.ingress.kubernetes.io/cors-allow-origin"])
		if strings.EqualFold(a["nginx.ingress.kubernetes.io/enable-cors"], "true") && (origin == "*" || origin == "") &&
			strings.EqualFold(a["nginx.ingress.kubernetes.io/cors-allow-credentials"], "true") {
			out = append(out, Hallazgo{
				Huella: huella("plataforma", "cors", s.Name), Clase: Plataforma, OWASP: A05, Gravedad: Alta,
				Title:     M("CORS open to every origin, with credentials"),
				Reason:    M("Any site can call the app with the visitor's cookies or credentials and read the answer."),
				Fix:       M("List the origins that may call the app instead of *, or do not send credentials."),
				Evidencia: Evidencia{Archivo: spec.FileName, Muestra: s.Name + ": cors-allow-origin " + cmpOr(origin, "*")},
			})
		}
	}
	for _, j := range sp.Jobs {
		out = append(out, variables(j.Name, j.Env)...)
	}
	return out
}

// variables are the findings in a service's or job's env.
func variables(owner string, env map[string]string) []Hallazgo {
	var out []Hallazgo
	names := make([]string, 0, len(env))
	for k := range env {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, k := range names {
		v := env[k]
		if vals, ok := depuracion[k]; ok && slices.Contains(vals, strings.TrimSpace(v)) {
			out = append(out, Hallazgo{
				Huella: huella("plataforma", "debug", owner, k), Clase: Plataforma, OWASP: A05, Gravedad: Media,
				Title:     M("Debugging on in %s", owner),
				Reason:    M("With debugging on, an error shows the code, its variables and sometimes a console to whoever caused it."),
				Fix:       M("Take %s=%s out of rendimiento.yaml for production.", k, v),
				Evidencia: Evidencia{Archivo: spec.FileName, Muestra: k + "=" + v},
			})
			continue
		}
		conocida := false
		for _, c := range conocidos {
			conocida = conocida || c.re.MatchString(v) && !esRelleno(v)
		}
		if m := asignado.FindStringSubmatch(k + "=" + v); conocida || m != nil && !esRelleno(v) && aleatorio(v) {
			out = append(out, Hallazgo{
				Huella: huella("secreto", spec.FileName, owner, k), Clase: Secreto, OWASP: A07, Gravedad: Critica, Detiene: true,
				Title:     M("A secret written in rendimiento.yaml: %s", k),
				Reason:    M("Whoever reads the repository has it, and it stays in its history even after the line is taken out."),
				Fix:       M("Revoke it and make a new one, keep it in a secret, and load it with secretEnv instead of env."),
				Evidencia: Evidencia{Archivo: spec.FileName, Muestra: k + "=" + Enmascarar(v)},
			})
		}
	}
	return out
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
