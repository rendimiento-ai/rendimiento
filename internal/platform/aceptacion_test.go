package platform

import (
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Only the encargo's own branch speaks for it: after the merge its tests run
// in every other pull request's copy too.
func TestEsDeEncargo(t *testing.T) {
	e := store.Encargo{ID: 212, Title: "Pagar con tarjeta", App: "tienda"}
	own := store.RamaDeEncargo(e)
	con := func(rama string, links ...string) store.Encargo {
		x := e
		x.Links = links
		if rama != "" {
			x.Log = []store.EncargoLog{{What: "avance", Rama: rama}, {What: "waiting"}}
		}
		return x
	}
	for _, c := range []struct {
		name   string
		e      store.Encargo
		branch string
		pull   int
		want   bool
	}{
		{"the branch it gives", e, own, 7, true},
		{"another branch", e, "otra", 7, false},
		{"the branch an avance named", con("pagar"), "pagar", 7, true},
		{"the pull request it was handed over with", con("", "https://github.com/ejemplo/tienda/pull/7"), "pagar", 7, true},
		{"another pull request, once handed over", con("pagar", "https://github.com/ejemplo/tienda/pull/7"), "pagar", 8, false},
	} {
		if got := esDeEncargo(c.e, c.branch, c.pull); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
