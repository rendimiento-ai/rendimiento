package revision

import (
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- The base image and the runtime ----
//
// The images the app is built FROM (its Dockerfiles) and the ready-made
// ones it runs (rendimiento.yaml), and the runtime versions it names
// (go.mod's go, .python-version, .nvmrc): one past its end of life gets no
// more security fixes, and an image with no tag (or :latest) changes under
// the app without anyone deciding it. Both warn.

// finDeVida is when each runtime version stopped getting security fixes,
// by the image's name and its major (or major.minor) version.
var finDeVida = map[string]map[string]string{
	"python": {"2.7": "2020-01-01", "3.5": "2020-09-13", "3.6": "2021-12-23", "3.7": "2023-06-27", "3.8": "2024-10-07", "3.9": "2025-10-31", "3.10": "2026-10-31"},
	"node": {"10": "2021-04-30", "12": "2022-04-30", "14": "2023-04-30", "15": "2021-06-01", "16": "2023-09-11", "17": "2022-06-01", "18": "2025-04-30",
		"19": "2023-06-01", "20": "2026-04-30", "21": "2024-06-01", "23": "2025-06-01", "25": "2026-06-01"},
	"golang": {"1.18": "2023-02-01", "1.19": "2023-08-08", "1.20": "2024-02-06", "1.21": "2024-08-13", "1.22": "2025-02-11", "1.23": "2025-08-12",
		"1.24": "2026-02-10", "1.25": "2026-08-11"},
	"ruby": {"2.6": "2022-03-31", "2.7": "2023-03-31", "3.0": "2024-04-23", "3.1": "2025-03-31", "3.2": "2026-03-31"},
	"php":  {"7.3": "2021-12-06", "7.4": "2022-11-28", "8.0": "2023-11-26", "8.1": "2025-12-31", "8.2": "2026-12-31"},
	"java": {"9": "2018-03-20", "10": "2018-09-25", "12": "2019-09-17", "13": "2020-03-17", "14": "2020-09-15", "15": "2021-03-16", "16": "2021-09-14",
		"18": "2022-09-20", "19": "2023-03-21", "20": "2023-09-19", "22": "2024-09-17", "23": "2025-03-18", "24": "2025-09-16", "26": "2026-09-15"},
	"postgres": {"10": "2022-11-10", "11": "2023-11-09", "12": "2024-11-21", "13": "2025-11-13"},
}

// runtimeDe is the runtime an image's name stands for.
func runtimeDe(name string) string {
	switch name {
	case "python", "pypy":
		return "python"
	case "node":
		return "node"
	case "golang":
		return "golang"
	case "ruby":
		return "ruby"
	case "php":
		return "php"
	case "eclipse-temurin", "openjdk", "amazoncorretto", "ibm-semeru-runtimes", "sapmachine":
		return "java"
	case "postgres":
		return "postgres"
	}
	return ""
}

var (
	desde        = regexp.MustCompile(`(?i)^\s*FROM\s+(?:--platform=\S+\s+)?(\S+)(?:\s+AS\s+(\S+))?`)
	versionMayor = regexp.MustCompile(`^v?(\d+)(?:\.(\d+))?`)
	goDirectiva  = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+)`)
	motorExacto  = regexp.MustCompile(`^v?\d+(\.(x|\d+))?(\.(x|\d+))?$`)
)

// dockerfile says whether a file is a Dockerfile.
func dockerfile(p string) bool {
	b := path.Base(p)
	return b == "Dockerfile" || b == "Containerfile" || strings.HasPrefix(b, "Dockerfile.") || strings.HasSuffix(b, ".Dockerfile") || strings.HasSuffix(b, ".dockerfile")
}

// imagenes are the findings on images and runtimes, and how many were
// looked at.
func imagenes(files map[string][]byte, sp spec.Spec, hoy time.Time) ([]Hallazgo, int) {
	var out []Hallazgo
	n := 0
	for _, p := range ordenados(files) {
		if !dockerfile(p) || noSeLee(p) {
			continue
		}
		etapas := map[string]bool{}
		for i, line := range strings.Split(string(files[p]), "\n") {
			m := desde.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			ref := m[1]
			if m[2] != "" {
				etapas[strings.ToLower(m[2])] = true
			}
			if etapas[strings.ToLower(ref)] && m[2] != ref || ref == "scratch" || strings.Contains(ref, "$") {
				continue // an earlier stage, nothing, or a build argument
			}
			n++
			out = append(out, revisarImagen(ref, Evidencia{Archivo: p, Linea: i + 1}, hoy)...)
		}
	}
	for _, s := range sp.Services {
		if s.Image == "" {
			continue
		}
		n++
		out = append(out, revisarImagen(s.Image, Evidencia{Archivo: spec.FileName, Muestra: s.Name}, hoy)...)
	}
	// The runtimes the repository names besides its images.
	for _, p := range ordenados(files) {
		if noSeLee(p) {
			continue
		}
		var rt, v string
		switch path.Base(p) {
		case "go.mod":
			if m := goDirectiva.FindSubmatch(files[p]); m != nil {
				rt, v = "golang", string(m[1])
			}
		case ".python-version":
			rt, v = "python", strings.TrimSpace(string(files[p]))
		case ".nvmrc", ".node-version":
			rt, v = "node", strings.TrimSpace(string(files[p]))
		case "package.json":
			var pj struct {
				Engines map[string]string `json:"engines"`
			}
			if json.Unmarshal(files[p], &pj) == nil && pj.Engines["node"] != "" {
				// Only an exact major (18, 18.x): a range lets newer ones run.
				e := strings.TrimSpace(pj.Engines["node"])
				if motorExacto.MatchString(e) {
					rt, v = "node", e
				}
			}
		}
		if rt == "" || v == "" {
			continue
		}
		n++
		if h, ok := finVida(rt, v, Evidencia{Archivo: p, Version: v}, hoy); ok {
			out = append(out, h)
		}
	}
	return out, n
}

// revisarImagen are the findings on one image reference.
func revisarImagen(ref string, ev Evidencia, hoy time.Time) []Hallazgo {
	name, tag, digest := partirImagen(ref)
	ev.Paquete, ev.Version = name, tag
	var out []Hallazgo
	if digest == "" && (tag == "" || tag == "latest") {
		out = append(out, Hallazgo{
			Huella: huella("imagen-sin-version", ev.Archivo, ref), Clase: Imagen, OWASP: A06, Gravedad: Baja,
			Title:     M("The image %s has no version", ref),
			Reason:    M("Without a tag (or with :latest) the image changes under the app with no one deciding it, and no one can say which version runs."),
			Fix:       M("Name the version (python:3.13-slim), or its digest; Renovate then proposes each update."),
			Evidencia: ev,
		})
	}
	if rt := runtimeDe(path.Base(name)); rt != "" && tag != "" {
		if h, ok := finVida(rt, tag, ev, hoy); ok {
			out = append(out, h)
		}
	}
	return out
}

// partirImagen is an image reference's name (without its registry), tag
// and digest.
func partirImagen(ref string) (name, tag, digest string) {
	if i := strings.Index(ref, "@"); i >= 0 {
		ref, digest = ref[:i], ref[i+1:]
	}
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		ref, tag = ref[:i], ref[i+1:]
	}
	return strings.TrimPrefix(strings.TrimPrefix(ref, "docker.io/"), "library/"), tag, digest
}

// finVida is a finding when the runtime's version is past its end of life.
func finVida(rt, version string, ev Evidencia, hoy time.Time) (Hallazgo, bool) {
	m := versionMayor.FindStringSubmatch(strings.TrimSpace(version))
	if m == nil {
		return Hallazgo{}, false
	}
	fechas := finDeVida[rt]
	fecha, clave := fechas[m[1]+"."+m[2]], m[1]+"."+m[2]
	if m[2] == "" || fecha == "" {
		fecha, clave = fechas[m[1]], m[1]
	}
	if fecha == "" && rt == "java" {
		// Non-LTS majors before the newest LTS have ended too.
		if n, _ := strconv.Atoi(m[1]); n < 25 && n != 8 && n != 11 && n != 17 && n != 21 {
			fecha, clave = "2025-09-16", m[1]
		}
	}
	end, err := time.Parse(time.DateOnly, fecha)
	if err != nil || hoy.Before(end) {
		return Hallazgo{}, false
	}
	return Hallazgo{
		Huella: huella("fin-de-vida", ev.Archivo, rt, clave), Clase: Imagen, OWASP: A06, Gravedad: Media,
		Title:     M("%s %s is past its end of life", rt, clave),
		Reason:    M("%s %s has had no security fixes since %s: a vulnerability found now stays.", rt, clave, fecha),
		Fix:       M("Move to a supported version of %s, in the image and wherever the version is named.", rt),
		Evidencia: ev,
	}, true
}
