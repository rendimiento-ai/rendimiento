package revision

import (
	"context"
	"path"
	"slices"
	"strings"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/osv"
	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
)

// ---- Dependencies with advisories ----
//
// Every lockfile of the app (and the exact versions of a manifest with no
// lockfile beside it: go.mod, requirements.txt with ==), looked up in OSV
// at once. A critical advisory stops the deploy; the rest warn. Without
// OSV (the mode «nothing external» and no mirror) the review says the
// dependencies were not looked at, never that they are clean.

// maxVersiones bounds the versions one review looks up.
const maxVersiones = 4000

// dependencias are the advisories on the app's dependencies, how many
// versions were looked up, and why they were not (empty when they were).
func dependencias(ctx context.Context, files map[string][]byte, c Consultor) ([]Hallazgo, int, string) {
	type dep struct {
		q       osv.Consulta
		archivo string
	}
	// A folder's lockfile wins over its manifest: the manifest has ranges.
	conLock := map[string]bool{}
	for _, p := range ordenados(files) {
		if paquetes.Lee(p) && !paquetes.Manifiesto(p) && !noSeLeeDeps(p) {
			eco, _, _ := paquetes.Versiones(p, nil)
			conLock[path.Dir(p)+" "+eco] = true
		}
	}
	var deps []dep
	seen := map[string]bool{}
	for _, p := range ordenados(files) {
		if !paquetes.Lee(p) || noSeLeeDeps(p) {
			continue
		}
		eco, versions, _ := paquetes.Versiones(p, files[p])
		manifest := paquetes.Manifiesto(p)
		if manifest && conLock[path.Dir(p)+" "+eco] {
			continue
		}
		names := make([]string, 0, len(versions))
		for n := range versions {
			names = append(names, n)
		}
		slices.Sort(names)
		for _, n := range names {
			v := versions[n]
			if v == "" || manifest && !paquetes.Exacta(v) && eco != paquetes.Go {
				continue // a range: which version runs is the lockfile's
			}
			key := eco + " " + n + " " + strings.TrimLeft(v, "=^~v")
			if seen[key] || len(deps) >= maxVersiones {
				continue
			}
			seen[key] = true
			deps = append(deps, dep{q: osv.Consulta{Ecosistema: eco, Paquete: n, Version: v}, archivo: p})
		}
	}
	if len(deps) == 0 {
		return nil, 0, ""
	}
	if c == nil {
		return nil, 0, M("dependencies: the security advisories were not looked at, because OSV is off (the mode «nothing external» with no mirror, or OSV_URL=off)")
	}
	qs := make([]osv.Consulta, len(deps))
	for i, d := range deps {
		qs[i] = d.q
	}
	res, err := c.Lote(ctx, qs)
	if err != nil {
		return nil, 0, M("dependencies: the security advisories could not be looked at: %s", err.Error())
	}
	var out []Hallazgo
	for i, avisos := range res {
		if i >= len(deps) {
			break
		}
		d := deps[i]
		for _, a := range avisos {
			g := gravedadOSV(a.Severidad)
			fix := M("Update %s to a version without the advisory.", d.q.Paquete)
			if v := arreglo(d.q.Version, a.Arreglos); v != "" {
				fix = M("Update %s to %s or later.", d.q.Paquete, v)
			}
			reason := M("Advisory %s on %s %s.", a.ID, d.q.Paquete, d.q.Version)
			if a.Resumen != "" {
				reason = M("Advisory %s on %s %s: %s", a.ID, d.q.Paquete, d.q.Version, a.Resumen)
			}
			if a.Severidad == "" {
				reason += " " + M("OSV gives it no severity: it is counted as medium.")
			}
			out = append(out, Hallazgo{
				Huella: huella("dep", d.q.Ecosistema, d.q.Paquete, d.q.Version, a.ID), Clase: Dependencia, OWASP: A06, Gravedad: g,
				Detiene: g == Critica,
				Title:   M("%s %s has a known vulnerability", d.q.Paquete, strings.TrimLeft(d.q.Version, "=^~")),
				Reason:  reason, Fix: fix,
				Evidencia: Evidencia{Archivo: d.archivo, Paquete: d.q.Paquete, Version: d.q.Version, Aviso: a.ID},
			})
		}
	}
	return out, len(deps), ""
}

// noSeLeeDeps are lockfiles that are not the app's: installed or vendored
// dependencies' own.
func noSeLeeDeps(p string) bool {
	return strings.Contains("/"+p, "/node_modules/") || strings.Contains("/"+p, "/vendor/")
}

// gravedadOSV is OSV's severity (GitHub's words) as the review's.
func gravedadOSV(s string) Gravedad {
	switch strings.ToLower(s) {
	case "critical":
		return Critica
	case "high":
		return Alta
	case "low":
		return Baja
	}
	return Media // moderate, medium, or none given
}

// arreglo is the lowest version that fixes the advisory above the one in
// use (empty when OSV names none).
func arreglo(actual string, fixes []string) string {
	best := ""
	for _, f := range fixes {
		if paquetes.Comparar(f, actual) <= 0 {
			continue
		}
		if best == "" || paquetes.Comparar(f, best) < 0 {
			best = f
		}
	}
	return best
}
