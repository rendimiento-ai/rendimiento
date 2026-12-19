package revision

import (
	"encoding/json"
	"path"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- What each app runs (encargo 170, Seguridad 5) ----
//
// The security agent crosses each new advisory with what every app runs:
// the versions its lockfiles name and the runtimes of its images (java 10,
// python 3.9). Inventario is that list, read from the same files as the
// review, on the default branch's runs.

// Runtime is the ecosystem of a runtime in an inventory: Paquete is the
// runtime (java, python, node, golang, ruby, php, postgres) and Version its
// major (or major.minor) version.
const Runtime = "runtime"

// Dep is one thing an app runs: a package's version, or a runtime's.
type Dep struct {
	Ecosistema string `json:"ecosistema"`
	Paquete    string `json:"paquete"`
	Version    string `json:"version"`
	Archivo    string `json:"archivo"`
}

// Inventario is what the app runs: its dependencies' versions and its
// runtimes, each once.
func Inventario(files map[string][]byte, sp spec.Spec) []Dep {
	out := []Dep{}
	for _, d := range depsDe(files) {
		out = append(out, Dep{Ecosistema: d.q.Ecosistema, Paquete: d.q.Paquete, Version: strings.TrimLeft(d.q.Version, "=^~v"), Archivo: d.archivo})
	}
	seen := map[string]bool{}
	add := func(rt, v, archivo string) {
		m := versionMayor.FindString(strings.TrimSpace(v))
		if rt == "" || m == "" {
			return
		}
		m = strings.TrimPrefix(m, "v")
		if seen[rt+" "+m] {
			return
		}
		seen[rt+" "+m] = true
		out = append(out, Dep{Ecosistema: Runtime, Paquete: rt, Version: m, Archivo: archivo})
	}
	for _, p := range ordenados(files) {
		if !dockerfile(p) || noSeLee(p) {
			continue
		}
		for _, line := range strings.Split(string(files[p]), "\n") {
			if m := desde.FindStringSubmatch(line); m != nil {
				name, tag, _ := partirImagen(m[1])
				add(runtimeDe(path.Base(name)), tag, p)
			}
		}
	}
	for _, s := range sp.Services {
		if s.Image != "" {
			name, tag, _ := partirImagen(s.Image)
			add(runtimeDe(path.Base(name)), tag, spec.FileName)
		}
	}
	for _, p := range ordenados(files) {
		if noSeLee(p) {
			continue
		}
		switch path.Base(p) {
		case "go.mod":
			if m := goDirectiva.FindSubmatch(files[p]); m != nil {
				add("golang", string(m[1]), p)
			}
		case ".python-version":
			add("python", string(files[p]), p)
		case ".nvmrc", ".node-version":
			add("node", string(files[p]), p)
		case "package.json":
			var pj struct {
				Engines map[string]string `json:"engines"`
			}
			if json.Unmarshal(files[p], &pj) == nil && motorExacto.MatchString(strings.TrimSpace(pj.Engines["node"])) {
				add("node", pj.Engines["node"], p)
			}
		}
	}
	return out
}

// Afecta says whether a version falls in what an advisory or a suggestion
// says is affected: empty is every version; "10" or "3.9" is that version
// and its patches; "<2.17.1", "<=2.0", ">=1.4,<1.4.9" are ranges (every
// part must hold); several ranges joined by "||" are any of them.
func Afecta(rango, version string) bool {
	rango = strings.TrimSpace(rango)
	if rango == "" || rango == "*" {
		return true
	}
	version = strings.TrimLeft(strings.TrimSpace(version), "=^~v")
	if version == "" {
		return false
	}
	for _, alt := range strings.Split(rango, "||") {
		if afectaTodo(alt, version) {
			return true
		}
	}
	return false
}

// afectaTodo says whether every part of a range (comma or space separated)
// holds for version.
func afectaTodo(rango, version string) bool {
	partes := strings.FieldsFunc(rango, func(r rune) bool { return r == ',' || r == ' ' })
	if len(partes) == 0 {
		return false
	}
	for _, p := range partes {
		op := strings.TrimRight(p[:len(p)-len(strings.TrimLeft(p, "<>=!"))], " ")
		v := strings.TrimLeft(strings.TrimPrefix(p, op), "v")
		if v == "" {
			return false
		}
		c := paquetes.Comparar(version, v)
		ok := false
		switch op {
		case "<":
			ok = c < 0
		case "<=":
			ok = c <= 0
		case ">":
			ok = c > 0
		case ">=":
			ok = c >= 0
		case "!=":
			ok = c != 0
		case "=", "==":
			ok = c == 0
		case "":
			// A bare version: it and its patches (10 is 10.0.2, never 100).
			ok = version == v || strings.HasPrefix(version, v+".") || strings.HasPrefix(version, v+"-")
		default:
			return false
		}
		if !ok {
			return false
		}
	}
	return true
}

// GravedadOSV is an OSV severity (GitHub's words: critical, high,
// moderate, low) as the review's; none given is medium.
func GravedadOSV(s string) Gravedad { return gravedadOSV(s) }

// Arreglo is the lowest of fixes above the version in use (empty when none
// is).
func Arreglo(actual string, fixes []string) string { return arreglo(actual, fixes) }
