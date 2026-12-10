// Package paquetes reads the versions of an app's dependencies from its
// manifests and lockfiles, and what an update changed in them (encargo
// 143, Renovate 4): the lockfile's difference in a dependency update's
// report, and the pins a branch adds to the default branch.
//
// It reads, without running anything: package-lock.json and package.json
// (npm), requirements*.txt, poetry.lock, uv.lock and Pipfile.lock (PyPI),
// go.mod (Go) and Cargo.lock (crates.io). Anything else is not read.
package paquetes

import (
	"bufio"
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The ecosystems, as OSV names them.
const (
	Npm   = "npm"
	PyPI  = "PyPI"
	Go    = "Go"
	Cargo = "crates.io"
)

// Cambio is one dependency whose version changed: Antes empty when it was
// added, Despues empty when it was taken out.
type Cambio struct {
	Paquete    string `json:"paquete"`
	Ecosistema string `json:"ecosistema"`
	Antes      string `json:"antes,omitempty"`
	Despues    string `json:"despues,omitempty"`
	Archivo    string `json:"archivo"`
	// Directa: the app names it itself (in its manifest), not only a
	// dependency of a dependency.
	Directa bool `json:"directa,omitempty"`
}

// Baja reports whether the version went down.
func (c Cambio) Baja() bool {
	return c.Antes != "" && c.Despues != "" && Comparar(c.Despues, c.Antes) < 0
}

// Lee says whether the file is one paquetes reads.
func Lee(file string) bool {
	_, ok := lector(file)
	return ok
}

// Manifiesto says whether the file is a manifest (what the app asks for),
// not a lockfile (what was resolved).
func Manifiesto(file string) bool {
	b := path.Base(file)
	return b == "package.json" || b == "go.mod" || requirements(b)
}

func requirements(base string) bool {
	return strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt")
}

// lectorDe is how a file is read: its ecosystem, and its versions.
type lectorDe struct {
	eco string
	fn  func([]byte) map[string]string
}

func lector(file string) (lectorDe, bool) {
	switch b := path.Base(file); {
	case b == "package-lock.json":
		return lectorDe{Npm, npmLock}, true
	case b == "package.json":
		return lectorDe{Npm, npmManifest}, true
	case requirements(b):
		return lectorDe{PyPI, requirementsTxt}, true
	case b == "poetry.lock" || b == "uv.lock":
		return lectorDe{PyPI, tomlLockPy}, true
	case b == "Pipfile.lock":
		return lectorDe{PyPI, pipfileLock}, true
	case b == "go.mod":
		return lectorDe{Go, goMod}, true
	case b == "Cargo.lock":
		return lectorDe{Cargo, tomlLock}, true
	}
	return lectorDe{}, false
}

// Versiones are the versions a file names, by package (lowercase for
// PyPI, whose names do not care about case), and its ecosystem; false when
// paquetes does not read it.
func Versiones(file string, raw []byte) (string, map[string]string, bool) {
	l, ok := lector(file)
	if !ok {
		return "", nil, false
	}
	m := l.fn(raw)
	if m == nil {
		m = map[string]string{}
	}
	return l.eco, m, true
}

// Diferencia is what changed in a file between two of its versions (nil
// or empty: it did not exist), by package name.
func Diferencia(file string, antes, despues []byte) []Cambio {
	eco, a, ok := Versiones(file, antes)
	if !ok {
		return nil
	}
	_, d, _ := Versiones(file, despues)
	directa := Manifiesto(file)
	var out []Cambio
	for name, v := range d {
		if a[name] != v {
			out = append(out, Cambio{Paquete: name, Ecosistema: eco, Antes: a[name], Despues: v, Archivo: file, Directa: directa})
		}
	}
	for name, v := range a {
		if _, ok := d[name]; !ok {
			out = append(out, Cambio{Paquete: name, Ecosistema: eco, Antes: v, Archivo: file, Directa: directa})
		}
	}
	slices.SortFunc(out, func(x, y Cambio) int { return strings.Compare(x.Paquete, y.Paquete) })
	return out
}

// npmLock reads package-lock.json v2 and v3 ("packages"), and v1
// ("dependencies"): the top level's packages only, by name.
func npmLock(raw []byte) map[string]string {
	var l struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if json.Unmarshal(raw, &l) != nil {
		return nil
	}
	out := map[string]string{}
	for k, p := range l.Packages {
		name, ok := strings.CutPrefix(k, "node_modules/")
		if !ok || strings.Contains(name, "/node_modules/") || p.Version == "" {
			continue
		}
		out[name] = p.Version
	}
	if len(out) == 0 {
		for name, p := range l.Dependencies {
			if p.Version != "" {
				out[name] = p.Version
			}
		}
	}
	return out
}

// npmManifest reads package.json's dependencies as written (^1.2.3).
func npmManifest(raw []byte) map[string]string {
	var m struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	out := map[string]string{}
	for _, d := range []map[string]string{m.PeerDependencies, m.OptionalDependencies, m.DevDependencies, m.Dependencies} {
		for k, v := range d {
			out[k] = v
		}
	}
	return out
}

var reqLine = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)(\[[^\]]*\])?\s*((?:[=<>!~]=?|===)\s*[^;#\s]+(?:\s*,\s*[=<>!~]=?\s*[^;#\s,]+)*)?`)

// requirementsTxt reads each requirement's specifier as written
// (==2.2.3, >=2,<3); a name alone is "*".
func requirementsTxt(raw []byte) map[string]string {
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		m := reqLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		spec := strings.ReplaceAll(m[3], " ", "")
		if spec == "" {
			spec = "*"
		}
		out[normPy(m[1])] = spec
	}
	return out
}

var pySep = regexp.MustCompile(`[-_.]+`)

// normPy is a PyPI name as PEP 503 compares it.
func normPy(name string) string { return pySep.ReplaceAllString(strings.ToLower(name), "-") }

// tomlLock reads the [[package]] tables of poetry.lock, uv.lock and
// Cargo.lock: each one's name and version.
func tomlLock(raw []byte) map[string]string {
	out := map[string]string{}
	name, version, in := "", "", false
	flush := func() {
		if in && name != "" && version != "" {
			out[name] = version
		}
		name, version = "", ""
	}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			if line == "[[package]]" {
				flush()
				in = true
				continue
			}
			if !strings.HasPrefix(line, "[package.") {
				flush()
				in = false
			}
			continue
		}
		if !in {
			continue
		}
		if v, ok := tomlString(line, "name"); ok && name == "" {
			name = v
		} else if v, ok := tomlString(line, "version"); ok && version == "" {
			version = v
		}
	}
	flush()
	return out
}

// tomlLockPy is tomlLock with PyPI's names.
func tomlLockPy(raw []byte) map[string]string {
	out := map[string]string{}
	for k, v := range tomlLock(raw) {
		out[normPy(k)] = v
	}
	return out
}

func tomlString(line, key string) (string, bool) {
	rest, ok := strings.CutPrefix(line, key)
	if !ok {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	rest, ok = strings.CutPrefix(rest, "=")
	if !ok {
		return "", false
	}
	v, err := strconv.Unquote(strings.TrimSpace(rest))
	return v, err == nil
}

// pipfileLock reads Pipfile.lock's default and develop packages.
func pipfileLock(raw []byte) map[string]string {
	type pkg struct {
		Version string `json:"version"`
	}
	var l struct {
		Default map[string]pkg `json:"default"`
		Develop map[string]pkg `json:"develop"`
	}
	if json.Unmarshal(raw, &l) != nil {
		return nil
	}
	out := map[string]string{}
	for _, m := range []map[string]pkg{l.Develop, l.Default} {
		for name, p := range m {
			if p.Version != "" {
				out[normPy(name)] = strings.TrimPrefix(p.Version, "==")
			}
		}
	}
	return out
}

// goMod reads go.mod's require lines, one by one or in a block.
func goMod(raw []byte) map[string]string {
	out := map[string]string{}
	block := false
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		switch {
		case line == "require (":
			block = true
			continue
		case block && line == ")":
			block = false
			continue
		case strings.HasPrefix(line, "require "):
			line = strings.TrimSpace(strings.TrimPrefix(line, "require "))
		case !block:
			continue
		}
		if f := strings.Fields(line); len(f) >= 2 {
			out[f[0]] = f[1]
		}
	}
	return out
}

var numeros = regexp.MustCompile(`\d+`)

// Comparar compares two versions by their numbers in order (v1.10.0 is
// after v1.9.2; 3.0.0rc1 is before 3.0.0): -1, 0 or 1. A specifier
// (^1.2.3, ==2.2.3, >=2,<3) is compared by its first version.
func Comparar(a, b string) int {
	ra, pa := partes(a)
	rb, pb := partes(b)
	na, nb := numeros.FindAllString(ra, -1), numeros.FindAllString(rb, -1)
	for i := 0; i < len(na) || i < len(nb); i++ {
		x, y := 0, 0
		if i < len(na) {
			x, _ = strconv.Atoi(na[i])
		}
		if i < len(nb) {
			y, _ = strconv.Atoi(nb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	// The same numbers: a pre-release (3.0.0rc1, 3.0.0-beta) is before the release.
	switch {
	case pa && !pb:
		return -1
	case pb && !pa:
		return 1
	}
	return 0
}

// partes is a version's release numbers (3.0.0 of 3.0.0rc1) and whether
// it is a pre-release; build metadata (+build) counts for neither.
func partes(v string) (string, bool) {
	v = primera(v)
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i]
	}
	i := strings.IndexFunc(v, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if i < 0 {
		return v, false
	}
	return v[:i], true
}

// primera is a specifier's first version: ">=2,<3" → "2".
func primera(v string) string {
	v = strings.TrimSpace(v)
	if i := strings.IndexAny(v, ",|"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimLeft(v, "^~=<>!v ")
}

// Exacta reports whether a specifier pins one version (==2.2.3, 2.2.3 in
// package.json): what a pin looks like.
func Exacta(spec string) bool {
	s := strings.TrimSpace(spec)
	switch {
	case strings.HasPrefix(s, "==") && !strings.Contains(s, ","):
		return !strings.Contains(s, "*")
	case s == "" || s == "*" || strings.ContainsAny(s, "^~<>=|xX* "):
		return false
	}
	return numeros.MatchString(s)
}

// The jumps from one version to another (Salto).
const (
	SaltoParche = "patch"
	SaltoMenor  = "minor"
	SaltoMayor  = "major"
)

// Salto is how far a version goes from antes to despues: major, minor or
// patch, as semver reads them. Below 1.0.0 a minor jump may break, so it
// counts as major, and so does moving to a pre-release. "" when it is not
// a jump forward between two known versions.
func Salto(antes, despues string) string {
	ra, _ := partes(antes)
	rb, pre := partes(despues)
	na, nb := numeros.FindAllString(ra, -1), numeros.FindAllString(rb, -1)
	if len(na) == 0 || len(nb) == 0 || Comparar(antes, despues) >= 0 {
		return ""
	}
	n := func(xs []string, i int) int {
		if i >= len(xs) {
			return 0
		}
		v, _ := strconv.Atoi(xs[i])
		return v
	}
	switch {
	case pre || n(na, 0) != n(nb, 0):
		return SaltoMayor
	case n(na, 1) != n(nb, 1):
		if n(nb, 0) == 0 {
			return SaltoMayor
		}
		return SaltoMenor
	}
	return SaltoParche
}

// SaltoDe is the largest jump of an update's changes: of the app's own
// dependencies when it moves any, else of all. "" when one of them is not
// a known jump forward (a dependency added, removed or lowered).
func SaltoDe(cambios []Cambio) string {
	propios := cambios[:0:0]
	for _, c := range cambios {
		if c.Directa {
			propios = append(propios, c)
		}
	}
	if len(propios) == 0 {
		propios = cambios
	}
	rango := map[string]int{SaltoParche: 1, SaltoMenor: 2, SaltoMayor: 3}
	out := ""
	for _, c := range propios {
		s := Salto(c.Antes, c.Despues)
		if s == "" {
			return ""
		}
		if rango[s] > rango[out] {
			out = s
		}
	}
	return out
}
