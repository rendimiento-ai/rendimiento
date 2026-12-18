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
// at once. A critical advisory stops the deploy; the rest warn. In the
// mode «nothing external» the mirror of OSV at home answers (encargo 169);
// an ecosystem it has no dump of, or OSV off, is said not looked at, never
// clean.

// maxVersiones bounds the versions one review looks up.
const maxVersiones = 4000

// revisionDeps is what the dependencies' review found: the advisories, how
// many versions were looked up, why some were not (one note each), and,
// against the mirror of OSV at home, which dumps it answered with.
type revisionDeps struct {
	hallazgos []Hallazgo
	n         int
	notas     []string
	espejo    string // "npm of 2026-12-01, Go of 2026-12-03"; empty: osv.dev or a mirror of its own
}

// ConsultorFuente is a Consultor that also says what answered (osv.Client):
// the mirror at home answers with the date of each dump and the ecosystems
// it has no dump of (encargo 169).
type ConsultorFuente interface {
	LoteFuente(ctx context.Context, qs []osv.Consulta) ([][]osv.AvisoLote, osv.Fuente, error)
}

// dep is one version of a package the app uses, and the file that says so.
type dep struct {
	q       osv.Consulta
	archivo string
}

// depsDe are the versions the app's lockfiles (and exact manifests with no
// lockfile beside them) name, at most maxVersiones.
func depsDe(files map[string][]byte) []dep {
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
	return deps
}

// dependencias are the advisories on the app's dependencies.
func dependencias(ctx context.Context, files map[string][]byte, c Consultor) revisionDeps {
	deps := depsDe(files)
	if len(deps) == 0 {
		return revisionDeps{}
	}
	if c == nil {
		return revisionDeps{notas: []string{M("dependencies: the security advisories were not looked at, because OSV is off (OSV_URL=off)")}}
	}
	qs := make([]osv.Consulta, len(deps))
	for i, d := range deps {
		qs[i] = d.q
	}
	var (
		res    [][]osv.AvisoLote
		fuente osv.Fuente
		err    error
	)
	if cf, ok := c.(ConsultorFuente); ok {
		res, fuente, err = cf.LoteFuente(ctx, qs)
	} else {
		res, err = c.Lote(ctx, qs)
	}
	if err != nil {
		return revisionDeps{notas: []string{M("dependencies: the security advisories could not be looked at: %s", err.Error())}}
	}
	// The mirror at home says which ecosystems it has no dump of: their
	// dependencies were not looked at, never clean (encargo 169).
	var r revisionDeps
	faltan := map[string]bool{}
	for _, e := range fuente.Faltan {
		faltan[e] = true
	}
	usados := map[string]bool{}
	for _, d := range deps {
		e := d.q.Ecosistema
		if faltan[e] {
			if !usados[e] {
				r.notas = append(r.notas, M("dependencies of %s: the security advisories were not looked at, because the mirror of OSV at home has no dump of %s yet (upload one on the Environment page)", e, e))
			}
		} else {
			r.n++
		}
		usados[e] = true
	}
	if fuente.Espejo {
		var fechas []string
		for _, e := range ordenadosMapa(usados) {
			if f := fuente.Fecha(e); f != "" {
				fechas = append(fechas, M("%s of %s", e, f))
			}
		}
		r.espejo = strings.Join(fechas, ", ")
	}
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
			espejo := ""
			if fuente.Espejo {
				espejo = fuente.Fecha(d.q.Ecosistema)
				reason += " " + M("Checked against the mirror of %s.", espejo)
			}
			r.hallazgos = append(r.hallazgos, Hallazgo{
				Huella: huella("dep", d.q.Ecosistema, d.q.Paquete, d.q.Version, a.ID), Clase: Dependencia, OWASP: A06, Gravedad: g,
				Detiene: g == Critica,
				Title:   M("%s %s has a known vulnerability", d.q.Paquete, strings.TrimLeft(d.q.Version, "=^~")),
				Reason:  reason, Fix: fix,
				Evidencia: Evidencia{Archivo: d.archivo, Paquete: d.q.Paquete, Version: d.q.Version, Aviso: a.ID, Espejo: espejo},
			})
		}
	}
	return r
}

// ordenadosMapa are a set's keys, sorted.
func ordenadosMapa(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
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
