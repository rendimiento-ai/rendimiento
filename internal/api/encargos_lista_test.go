package api

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// A delivered encargo's branch is the one its links name, else its run's,
// else the one the encargo gives; its pull request, the one its links name.
func TestRamaEntregada(t *testing.T) {
	run := int64(7)
	for _, c := range []struct {
		name   string
		e      store.Encargo
		branch string
		pull   int
	}{
		{"its link opens the pull request", store.Encargo{ID: 12, Title: "Arreglar el carrito", Links: []string{
			"https://github.com/ejemplos/tienda/pull/new/feature/encargo-12-arreglar-el-carrito"}}, "feature/encargo-12-arreglar-el-carrito", 0},
		{"a pull request and a branch", store.Encargo{ID: 12, Title: "Arreglar el carrito", Links: []string{
			"https://github.com/ejemplos/tienda/pull/31", "https://github.com/ejemplos/tienda/tree/otra-rama"}}, "otra-rama", 31},
		{"its run's branch", store.Encargo{ID: 12, Title: "Arreglar el carrito", RunID: &run, RunBranch: "fix/carrito"}, "fix/carrito", 0},
		{"no link", store.Encargo{ID: 12, Title: "Arreglar el carrito"}, "feature/encargo-12-arreglar-el-carrito", 0},
	} {
		branch, pull := ramaEntregada(c.e)
		if branch != c.branch || pull != c.pull {
			t.Errorf("%s: got %q and #%d, want %q and #%d", c.name, branch, pull, c.branch, c.pull)
		}
	}
}
