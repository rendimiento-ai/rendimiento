package forgejo_test

import (
	"context"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// Protected, unprotected and half way, as Forgejo answers them (encargo
// 141). A rule for other branches does not count.
func TestProteccion(t *testing.T) {
	cases := map[string]struct {
		reglas []map[string]any
		want   forja.Proteccion
	}{
		"protegida": {[]map[string]any{{"rule_name": "release/*"}, {"rule_name": "main", "enable_push": false, "enable_status_check": true, "status_check_contexts": []string{"rendimiento: *"}}},
			forja.Proteccion{Pull: true, Check: true, NoForzar: true, NoBorrar: true}},
		"sin protección": {nil,
			forja.Proteccion{}},
		"a medias": {[]map[string]any{{"branch_name": "main", "enable_push": true, "enable_force_push": true, "enable_status_check": true, "status_check_contexts": []string{"ci"}}},
			forja.Proteccion{NoBorrar: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f, fj, _, repo := nueva(t)
			fj.Repo("ana/tienda").Protections = c.reglas
			got, err := f.Proteccion(context.Background(), 1, repo, "main", "rendimiento: tienda")
			if err != nil || got != c.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, c.want)
			}
		})
	}
}
