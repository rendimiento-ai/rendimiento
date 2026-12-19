package revision

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// What an app runs: its lockfiles' versions and its images' runtimes, each
// once (encargo 170).
func TestInventario(t *testing.T) {
	files := map[string][]byte{
		"Dockerfile":        []byte("FROM eclipse-temurin:10-jdk AS build\nFROM eclipse-temurin:10-jre\n"),
		"go.mod":            []byte("module example.com/x\n\ngo 1.22\n"),
		".python-version":   []byte("3.9.18\n"),
		"package.json":      []byte(`{"engines":{"node":"20"}}`),
		"package-lock.json": []byte(`{"lockfileVersion":3,"packages":{"":{},"node_modules/lodash":{"version":"4.17.20"}}}`),
	}
	sp := spec.Spec{Services: []spec.Service{{Name: "db", Image: "postgres:12-alpine"}}}
	got := map[string]Dep{}
	for _, d := range Inventario(files, sp) {
		if _, dup := got[d.Ecosistema+" "+d.Paquete+" "+d.Version]; dup {
			t.Fatalf("twice: %+v", d)
		}
		got[d.Ecosistema+" "+d.Paquete+" "+d.Version] = d
	}
	for _, want := range []string{"npm lodash 4.17.20", "runtime java 10", "runtime golang 1.22", "runtime python 3.9", "runtime node 20", "runtime postgres 12"} {
		if _, ok := got[want]; !ok {
			t.Errorf("missing %q in %v", want, got)
		}
	}
}

func TestAfecta(t *testing.T) {
	for _, c := range []struct {
		rango, version string
		want           bool
	}{
		{"", "1.0.0", true},
		{"10", "10", true},
		{"10", "10.0.2", true},
		{"10", "100", false},
		{"3.9", "3.10", false},
		{"<4.17.21", "4.17.20", true},
		{"<4.17.21", "4.17.21", false},
		{">=1.4,<1.4.9", "1.4.3", true},
		{">=1.4, <1.4.9", "1.5.0", false},
		{"<1.0 || >=2.0,<2.3", "2.1", true},
		{"<1.0 || >=2.0,<2.3", "1.5", false},
		{"<=2.0", "", false},
	} {
		if got := Afecta(c.rango, c.version); got != c.want {
			t.Errorf("Afecta(%q, %q) = %v, want %v", c.rango, c.version, got, c.want)
		}
	}
}
