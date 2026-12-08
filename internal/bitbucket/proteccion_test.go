package bitbucket

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// Protected, unprotected and half way, as Bitbucket answers them (encargo
// 141). A restriction on other branches, or one that lets someone push,
// does not count.
func TestProteccion(t *testing.T) {
	cases := map[string]struct {
		lista string
		want  forja.Proteccion
	}{
		"protegida": {`[{"kind":"push","branch_match_kind":"glob","pattern":"main","users":[],"groups":[]},{"kind":"force","branch_match_kind":"glob","pattern":"main"},
			{"kind":"delete","branch_match_kind":"glob","pattern":"ma*"},{"kind":"require_passing_builds_to_merge","branch_match_kind":"glob","pattern":"main","value":1}]`,
			forja.Proteccion{Pull: true, Check: true, NoForzar: true, NoBorrar: true}},
		"sin protección": {`[]`, forja.Proteccion{}},
		"a medias": {`[{"kind":"push","branch_match_kind":"glob","pattern":"main","users":[{"nickname":"ana"}]},{"kind":"force","branch_match_kind":"glob","pattern":"main"},
			{"kind":"delete","branch_match_kind":"glob","pattern":"release/*"},{"kind":"require_passing_builds_to_merge","branch_match_kind":"branching_model","branch_type":"production"}]`,
			forja.Proteccion{NoForzar: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.EscapedPath() != "/2.0/repositories/tienda/a/branch-restrictions" {
					http.NotFound(w, r)
					return
				}
				_, _ = io.WriteString(w, `{"values":`+c.lista+`}`)
			}))
			defer srv.Close()
			f, _ := nueva(srv.URL)
			got, err := f.Proteccion(context.Background(), 1, RepoOf("tienda/a"), "main", "rendimiento: a")
			if err != nil || got != c.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, c.want)
			}
		})
	}
}
