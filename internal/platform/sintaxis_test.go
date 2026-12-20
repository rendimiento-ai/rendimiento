package platform

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

const mapaBase = `package i18n

var es = map[string]string{
	"a run":  "una ejecución",
	"queued": "en cola",
	"zeta":   "zeta",
}
`

// con adds a key to mapaBase after "queued", aligned as gofmt does when it
// is the longest one.
func conClave(clave, valor string) string {
	al := func(k string) string { return `	"` + k + `":` + strings.Repeat(" ", len(clave)-len(k)+1) }
	return "package i18n\n\nvar es = map[string]string{\n" +
		al("a run") + "\"una ejecución\",\n" + al("queued") + "\"en cola\",\n" +
		al(clave) + `"` + valor + "\",\n" + al("zeta") + "\"zeta\",\n}\n"
}

// What a syntax merge may give back: nothing but the lines of its sides.
func TestRevisarSintaxis(t *testing.T) {
	ours, theirs := conClave("the branch", "la rama"), conClave("the integration queue", "la cola")
	// As Mergiraf writes it: both keys, not aligned.
	crudo := "package i18n\n\nvar es = map[string]string{\n\t\"a run\": \"una ejecución\",\n\t\"queued\": \"en cola\",\n\t\"the branch\": \"la rama\",\n\t\"the integration queue\": \"la cola\",\n\t\"zeta\": \"zeta\",\n}\n"
	got, ok := revisarSintaxis(".go", []byte(mapaBase), []byte(ours), []byte(theirs), []byte(crudo))
	if !ok || !conGofmt(got) || !strings.Contains(string(got), `"the branch":            "la rama",`) {
		t.Fatalf("a map with both keys: %v\n%s", ok, got)
	}
	for name, c := range map[string]struct{ ext, base, ours, theirs, merged string }{
		"a line nobody wrote":    {".ts", "import { a, b } from \"x\";\n", "import { a } from \"x\";\n", "import { b } from \"x\";\n", "import { } from \"x\";\n"},
		"a value repeated":       {".go", "package a\n\nvar v = []int{1}\n", "package a\n\nvar v = []int{1, 2}\n", "package a\n\nvar v = []int{1, 2}\n", "package a\n\nvar v = []int{1, 2, 2}\n"},
		"a line too many times":  {".md", "a\n", "a\nb\n", "a\nc\n", "a\nb\nb\nc\n"},
		"a line both have, gone": {".md", "a\nz\n", "a\nb\nz\n", "a\nc\nz\n", "a\nb\nc\n"},
		"Go that does not parse": {".go", "package a\n", "package a\n\nvar b int\n", "package a\n\nvar c int\n", "package a\n\nvar b int\n\nvar c int\n}\n"},
		"JSON that does not":     {".json", "{}\n", "{\n\"a\": 1\n}\n", "{\n\"b\": 1\n}\n", "{\n\"a\": 1\n\"b\": 1\n}\n"},
	} {
		if _, ok := revisarSintaxis(c.ext, []byte(c.base), []byte(c.ours), []byte(c.theirs), []byte(c.merged)); ok {
			t.Errorf("took %s", name)
		}
	}
	if !soloDeLosLados([]byte("{\n  a: 1\n}\n"), []byte("{\n  a: 1,\n  b: 1\n}\n"), []byte("{\n  a: 1,\n  c: 1\n}\n"), []byte("{\n  a: 1,\n  c: 1,\n  b: 1\n}\n")) {
		t.Error("refused a comma at the end of a line")
	}
}

// The program the image carries, where it is installed (hack/ci-test.sh
// downloads it for this package's step).
func TestMergiraf(t *testing.T) {
	bin, err := exec.LookPath("mergiraf")
	if err != nil {
		t.Skip("mergiraf is not installed (hack/mergiraf.sh)")
	}
	mezcla := ConMergiraf(bin)
	ctx := context.Background()
	got, ok := mezcla(ctx, "internal/i18n/es.go", []byte(mapaBase), []byte(conClave("the branch", "la rama")), []byte(conClave("the integration queue", "la cola")))
	if !ok || !conGofmt(got) || !strings.Contains(string(got), "the branch") || !strings.Contains(string(got), "the integration queue") {
		t.Errorf("two keys in a Go map: %v\n%s", ok, got)
	}
	for name, c := range map[string]struct {
		path, base, ours, theirs string
		ok                       bool
	}{
		"a TypeScript object, its last entry without a comma": {"es.ts", "export const es = {\n  a: \"a\"\n};\n", "export const es = {\n  a: \"a\",\n  b: \"b\"\n};\n", "export const es = {\n  a: \"a\",\n  c: \"c\"\n};\n", true},
		"the same line changed by both":                       {"precio.go", "package a\n\nvar precio = 1\n", "package a\n\nvar precio = 2\n", "package a\n\nvar precio = 3\n", false},
		"a list on one line":                                  {"pasos.go", "package a\n\nvar p = []int{1}\n", "package a\n\nvar p = []int{1, 2}\n", "package a\n\nvar p = []int{1, 3}\n", false},
		"a kind of file it was not tried with":                {"datos.csv", "a\n", "b\n", "a\n", false},
	} {
		if got, ok := mezcla(ctx, c.path, []byte(c.base), []byte(c.ours), []byte(c.theirs)); ok != c.ok {
			t.Errorf("%s: %v\n%s", name, ok, got)
		}
	}
}
