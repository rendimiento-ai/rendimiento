package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/velocidad"
)

// A pull request's copy measured again replaces what its run said; the
// default branch's measurements add up, except the tries that made no copy.
func TestVelocidad(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "velocidad", Repo: "ejemplo/velocidad", DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	save := func(pull int, run int64, why string, m ...velocidad.Medida) {
		t.Helper()
		if err := s.SaveVelocidad(ctx, app.ID, pull, run, "abc", m, why); err != nil {
			t.Fatal(err)
		}
	}
	uno := velocidad.Medida{Path: "/b", P50: 90.5, P95: 120, Errors: 1, Samples: 30, Error: "HTTP 500"}
	dos := velocidad.Medida{Path: "/a", P50: 10, P95: 12, Samples: 30}
	save(7, 41, "it did not come up")
	save(7, 41, "", uno, dos)
	save(7, 42, "", dos)
	got, err := s.VelocidadDe(ctx, app.ID, 7, 41)
	if err != nil || len(got) != 2 || got[0].Medida != uno || got[1].Path != "/a" || got[0].SHA != "abc" || got[0].At.IsZero() {
		t.Fatalf("the pull request's: %+v %v", got, err)
	}
	save(0, 30, "", uno)
	save(0, 30, "", uno)
	save(0, 0, "no room")
	save(0, 0, "no room")
	principal, err := s.VelocidadPrincipal(ctx, app.ID, time.Now().Add(-time.Hour))
	if err != nil || len(principal) != 3 || principal[0].Path != "" || principal[0].Error != "no room" || principal[1].Path != "/b" {
		t.Fatalf("the default branch's: %+v %v", principal, err)
	}
}
