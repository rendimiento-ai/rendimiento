package store

import (
	"context"
	"errors"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// Numbers are shared between production and the environments before it,
// and promoting keeps the number: #2 in pruebas is #2 in ensayo and in
// production. Promoting where it, or something newer, already ran is
// refused (encargo 158).
func TestEnvironmentVersions(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}, Environments: []spec.Environment{{Name: "pruebas"}, {Name: "ensayo"}}}
	app := &App{Name: "amb-tienda", Repo: "o/amb-tienda", InstallationID: 1, DefaultBranch: "main", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	rel := &Release{AppID: app.ID, SHA: "aaa", Images: map[string]string{"web": "r/web@sha256:1"}, Spec: sp}
	if err := s.CreateRelease(ctx, rel); err != nil || rel.Number != 1 {
		t.Fatalf("first release: %d %v", rel.Number, err)
	}
	v := &EnvironmentVersion{AppID: app.ID, Ambiente: "pruebas", SHA: "bbb", Images: map[string]string{"web": "r/web@sha256:2"}, Spec: sp}
	if err := s.CreateEnvironmentVersion(ctx, v); err != nil || v.Number != 2 {
		t.Fatalf("pruebas takes the next number after production's: %d %v", v.Number, err)
	}
	e, err := s.PromoteEnvironmentVersion(ctx, v, "ensayo", "ana")
	if err != nil || e.Number != 2 || e.PromovidaDe != "pruebas" || e.CreatedBy != "ana" || e.Images["web"] != "r/web@sha256:2" {
		t.Fatalf("promoted to ensayo: %+v %v", e, err)
	}
	if _, err := s.PromoteEnvironmentVersion(ctx, v, "ensayo", "ana"); !errors.Is(err, ErrAlreadyNewer) {
		t.Fatalf("promoting twice: %v", err)
	}
	p, err := s.PromoteToProduction(ctx, e)
	if err != nil || p.Number != 2 || p.PromovidaDe != "ensayo" || p.SHA != "bbb" {
		t.Fatalf("promoted to production: %+v %v", p, err)
	}
	got, err := s.LatestRelease(ctx, app.ID)
	if err != nil || got.Number != 2 || got.PromovidaDe != "ensayo" || got.Images["web"] != "r/web@sha256:2" || len(got.Spec.Environments) != 2 {
		t.Fatalf("production's latest: %+v %v", got, err)
	}
	if _, err := s.PromoteToProduction(ctx, e); !errors.Is(err, ErrAlreadyNewer) {
		t.Fatalf("promoting to production twice: %v", err)
	}
	// A rollback in production takes the next shared number, so an older
	// version waiting in ensayo can no longer go up: it is behind.
	rb := &Release{AppID: app.ID, SHA: "aaa", Spec: sp, RollbackOf: &rel.ID}
	if err := s.CreateRelease(ctx, rb); err != nil || rb.Number != 3 {
		t.Fatalf("rollback number: %d %v", rb.Number, err)
	}
	v2 := &EnvironmentVersion{AppID: app.ID, Ambiente: "pruebas", SHA: "ccc", Spec: sp}
	if err := s.CreateEnvironmentVersion(ctx, v2); err != nil || v2.Number != 4 {
		t.Fatalf("after the rollback: %d %v", v2.Number, err)
	}
	latest, err := s.LatestEnvironmentVersions(ctx, app.ID)
	if err != nil || len(latest) != 2 || latest["pruebas"].Number != 4 || latest["ensayo"].Number != 2 {
		t.Fatalf("latest by environment: %+v %v", latest, err)
	}
	list, err := s.ListEnvironmentVersions(ctx, app.ID, "pruebas", 10)
	if err != nil || len(list) != 2 || list[0].Number != 4 {
		t.Fatalf("pruebas' versions: %v %v", list, err)
	}
	if _, err := s.GetEnvironmentVersion(ctx, app.ID, "ensayo", 4); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a version ensayo never got: %v", err)
	}
}
