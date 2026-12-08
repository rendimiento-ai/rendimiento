package gitlab

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// Protected, unprotected and half way, as GitLab answers them (encargo 141).
func TestProteccion(t *testing.T) {
	cases := map[string]struct {
		rama, proyecto string
		want           forja.Proteccion
	}{
		"protegida": {`{"name":"main","push_access_levels":[{"access_level":0}],"allow_force_push":false}`, `{"only_allow_merge_if_pipeline_succeeds":true}`,
			forja.Proteccion{Pull: true, Check: true, NoForzar: true, NoBorrar: true}},
		"sin protección": {"", `{}`,
			forja.Proteccion{}},
		"a medias": {`{"name":"main","push_access_levels":[{"access_level":40}],"allow_force_push":true}`, `{"only_allow_merge_if_pipeline_succeeds":false}`,
			forja.Proteccion{NoBorrar: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.EscapedPath() {
				case "/api/v4/projects/a%2Fb/protected_branches/main":
					if c.rama == "" {
						w.WriteHeader(http.StatusNotFound)
						_, _ = io.WriteString(w, `{"message":"404 Not found"}`)
						return
					}
					_, _ = io.WriteString(w, c.rama)
				case "/api/v4/projects/a%2Fb":
					_, _ = io.WriteString(w, c.proyecto)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			f, _ := nueva(srv.URL)
			got, err := f.Proteccion(context.Background(), 1, RepoOf(&Connection{BaseURL: srv.URL}, "a/b"), "main", "rendimiento: b")
			if err != nil || got != c.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, c.want)
			}
		})
	}
}
