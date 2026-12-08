package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// The three states of a branch: protected, unprotected and half way
// (encargo 141), read from what GitHub answers for its rules.
func TestProteccion(t *testing.T) {
	cases := map[string]struct {
		reglas string
		want   forja.Proteccion
	}{
		"protegida": {`[{"type":"deletion"},{"type":"non_fast_forward"},{"type":"pull_request","parameters":{"required_approving_review_count":0}},
			{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"rendimiento: tienda","integration_id":123}]}}]`,
			forja.Proteccion{Pull: true, Check: true, NoForzar: true, NoBorrar: true}},
		"sin reglas": {`[]`, forja.Proteccion{}},
		// The check from any source (no integration_id) or from another App
		// is not rendimiento's: anything could report it.
		"a medias": {`[{"type":"pull_request","parameters":{}},{"type":"non_fast_forward"},
			{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"rendimiento: tienda"},{"context":"rendimiento: tienda","integration_id":9}]}}]`,
			forja.Proteccion{Pull: true, NoForzar: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var asked string
			a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/access_tokens"):
					_ = json.NewEncoder(w).Encode(map[string]any{"token": "t", "expires_at": time.Now().Add(time.Hour)})
				case strings.HasPrefix(r.URL.Path, "/repos/o/r/rules/branches/"):
					asked = r.URL.EscapedPath()
					_, _ = w.Write([]byte(c.reglas))
				default:
					http.NotFound(w, r)
				}
			}))
			h := &Holder{}
			h.app.Store(a)
			got, err := h.Proteccion(context.Background(), 7, "o/r", "release/1", "rendimiento: tienda")
			if err != nil || got != c.want {
				t.Fatalf("got %+v (%v), want %+v", got, err, c.want)
			}
			if asked != "/repos/o/r/rules/branches/release%2F1" {
				t.Fatalf("asked %s", asked)
			}
			if got.Completa() != (name == "protegida") {
				t.Fatalf("complete: %v", got.Completa())
			}
		})
	}
}

// The rule to import, read back as GitHub's rules, is complete, and asks
// for nothing the encargo left out.
func TestReglaJSONEsCompleta(t *testing.T) {
	b := ReglaJSON("tienda", "main", 123)
	var r struct {
		Target       string  `json:"target"`
		Enforcement  string  `json:"enforcement"`
		BypassActors []any   `json:"bypass_actors"`
		Rules        []regla `json:"rules"`
		Conditions   struct {
			RefName struct {
				Include []string `json:"include"`
			} `json:"ref_name"`
		} `json:"conditions"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if !proteccionDe(r.Rules, "rendimiento: tienda", 123).Completa() {
		t.Fatalf("not complete: %s", b)
	}
	if r.Target != "branch" || r.Enforcement != "active" || len(r.BypassActors) != 0 || len(r.Conditions.RefName.Include) != 1 || r.Conditions.RefName.Include[0] != "refs/heads/main" {
		t.Fatalf("the rule: %s", b)
	}
	for _, no := range []string{"required_linear_history", `"strict_required_status_checks_policy": true`, `"required_approving_review_count": 1`} {
		if strings.Contains(string(b), no) {
			t.Fatalf("it asks for %s: %s", no, b)
		}
	}
}

// A private repository on GitHub's free plan has no rules at all: GitHub
// answers 403 and the forja says so, rather than an error to show.
func TestProteccionSinReglas(t *testing.T) {
	a, _ := newApp(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/access_tokens"):
			_ = json.NewEncoder(w).Encode(map[string]any{"token": "t", "expires_at": time.Now().Add(time.Hour)})
		case strings.HasPrefix(r.URL.Path, "/repos/o/r/rules/branches/"):
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"Upgrade to GitHub Pro or make this repository public to enable this feature.","status":"403"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	h := &Holder{}
	h.app.Store(a)
	if _, err := h.Proteccion(context.Background(), 7, "o/r", "main", "rendimiento: tienda"); !errors.Is(err, forja.ErrSinReglas) {
		t.Fatalf("got %v, want ErrSinReglas", err)
	}
}
