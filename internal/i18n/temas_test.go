package i18n

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Each format has its Spanish in one theme only, and each es_<theme>.go adds
// itself under its own name. A file whose name Go reads as a platform
// (es_linux.go) would not build everywhere: it is missing here.
func TestTemas(t *testing.T) {
	for _, r := range repetidas {
		t.Errorf("%q is in both es_%s.go and es_%s.go: keep it in one (es_general.go when several themes say it)", r.formato, r.primero, r.segundo)
	}
	files, err := filepath.Glob("es_*.go")
	if err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, f := range files {
		want = append(want, strings.TrimSuffix(strings.TrimPrefix(f, "es_"), ".go"))
	}
	for _, m := range temas {
		got = append(got, m.nombre)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the themes added with textos are %v, the files es_<theme>.go are %v", got, want)
	}
}

// A repeated format is noted with both themes and keeps the first text.
func TestTextosRepetidos(t *testing.T) {
	c, m, r := catalog, temas, repetidas
	defer func() { catalog, temas, repetidas = c, m, r }()
	catalog, temas, repetidas = map[string]string{}, nil, nil

	textos("uno", map[string]string{"Nodes": "Nodos", "Run": "Ejecución"})
	textos("dos", map[string]string{"Nodes": "Otros nodos", "Commit": "Commit"})
	if want := []repetida{{"Nodes", "uno", "dos"}}; !slices.Equal(repetidas, want) {
		t.Errorf("repetidas = %v, want %v", repetidas, want)
	}
	if len(catalog) != 3 || catalog["Nodes"] != "Nodos" {
		t.Errorf("catalog = %v, want 3 texts and the first Nodes", catalog)
	}
}
