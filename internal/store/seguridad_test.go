package store

import (
	"context"
	"errors"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/revision"
)

// A run keeps its review; the bell sees the apps whose default branch's
// newest review stops the deploy; a pass is kept with its reason, one live
// per finding, and lifting it keeps it, with who.
func TestRevisionSeguridad(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "segura", Repo: "o/segura", DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "abc", Branch: "main", Event: "push", Deploy: true}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RevisionDe(ctx, run.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no review yet: %v", err)
	}
	stop := revision.Hallazgo{Huella: "h1", Clase: revision.Secreto, OWASP: revision.A07, Gravedad: revision.Critica, Title: "a secret", Detiene: true}
	r := revision.Revision{Hallazgos: []revision.Hallazgo{stop}, Revisado: []string{"secrets"}, Detenida: true}
	if err := s.GuardarRevision(ctx, run.ID, app.ID, r); err != nil {
		t.Fatal(err)
	}
	got, err := s.RevisionDe(ctx, run.ID)
	if err != nil || !got.Detenida || len(got.Hallazgos) != 1 || got.Hallazgos[0].Huella != "h1" {
		t.Fatalf("kept %+v, %v", got, err)
	}
	if _, id, err := s.RevisionReciente(ctx, app.ID, "main"); err != nil || id != run.ID {
		t.Fatalf("newest %d, %v", id, err)
	}
	det, err := s.AppsDetenidas(ctx, DefaultOrg)
	if err != nil || len(det) != 1 || det[0].App != "segura" || det[0].Detienen != 1 {
		t.Fatalf("stopped %+v, %v", det, err)
	}

	p, err := s.DejarPasar(ctx, app.ID, &run.ID, "h1", "a secret", "  es de pruebas  ", "p0dxD")
	if err != nil || p.ID == 0 || p.Reason != "es de pruebas" || p.Por != "p0dxD" {
		t.Fatalf("pass %+v, %v", p, err)
	}
	if _, err := s.DejarPasar(ctx, app.ID, nil, "h1", "x", "y", "z"); !errors.Is(err, ErrPaseVivo) {
		t.Fatalf("second live pass: %v", err)
	}
	live, err := s.PasesVivos(ctx, app.ID)
	if err != nil || len(live) != 1 || live[0].Huella != "h1" {
		t.Fatalf("live %+v, %v", live, err)
	}
	if err := s.LevantarPase(ctx, app.ID+1, p.ID, "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another app's pass: %v", err)
	}
	if err := s.LevantarPase(ctx, app.ID, p.ID, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if err := s.LevantarPase(ctx, app.ID, p.ID, "p0dxD"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("lifting twice: %v", err)
	}
	all, err := s.PasesDe(ctx, app.ID, true)
	if err != nil || len(all) != 1 || all[0].LevantadoPor != "p0dxD" || all[0].Levantado == nil {
		t.Fatalf("with lifted %+v, %v", all, err)
	}
	if live, _ := s.PasesVivos(ctx, app.ID); len(live) != 0 {
		t.Fatalf("still live %+v", live)
	}
	if _, err := s.DejarPasar(ctx, app.ID, nil, "h1", "a secret", "otra vez", "p0dxD"); err != nil {
		t.Fatalf("a pass again after lifting: %v", err)
	}

	// A newer clean review takes the app off the bell.
	run2 := &Run{AppID: app.ID, SHA: "def", Branch: "main", Event: "push", Deploy: true}
	if err := s.CreateRun(ctx, run2, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarRevision(ctx, run2.ID, app.ID, revision.Revision{}); err != nil {
		t.Fatal(err)
	}
	if det, _ := s.AppsDetenidas(ctx, DefaultOrg); len(det) != 0 {
		t.Fatalf("still stopped %+v", det)
	}
}
