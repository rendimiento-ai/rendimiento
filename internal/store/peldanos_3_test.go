package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestPeldanos3(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web"}}}
	sp.Default()
	a := &App{Name: "peldanos-tres", Repo: "a/peldanos-tres", Spec: sp}
	if err := s.CreateApp(ctx, a); err != nil {
		t.Fatal(err)
	}
	// Settings: the olfato is on until turned off; a from is kept and removed.
	pa, err := s.LeerPeldanosApp(ctx, a.ID)
	if err != nil || !pa.Olfato || len(pa.Ajustes) != 0 {
		t.Fatalf("sin ajustes = %+v %v", pa, err)
	}
	if err := s.PonerOlfato(ctx, a.ID, false, "ana"); err != nil {
		t.Fatal(err)
	}
	if err := s.AjustarPeldano(ctx, a.ID, "web:test", spec.FromReady, "ana"); err != nil {
		t.Fatal(err)
	}
	if err := s.AjustarPeldano(ctx, a.ID, "web:build", spec.FromReview, "ana"); err != nil {
		t.Fatal(err)
	}
	if err := s.AjustarPeldano(ctx, a.ID, "web:build", "", "ana"); err != nil {
		t.Fatal(err)
	}
	pa, err = s.LeerPeldanosApp(ctx, a.ID)
	if err != nil || pa.Olfato || len(pa.Ajustes) != 1 || pa.Ajustes["web:test"] != spec.FromReady || pa.Por != "ana" {
		t.Fatalf("ajustes = %+v %v", pa, err)
	}

	steps := []pipeline.Step{{ID: "web:build", Service: "web", Kind: pipeline.KindBuild}, {ID: "web:test", Service: "web", Kind: pipeline.KindTest}}
	t0 := time.Now().Add(-time.Hour).UTC()
	main := &Run{AppID: a.ID, SHA: "base", Branch: "main", Event: "push", Deploy: true}
	if err := s.CreateRun(ctx, main, steps); err != nil {
		t.Fatal(err)
	}
	r := &Run{AppID: a.ID, SHA: "cabeza", Branch: "arreglo", Event: "push"}
	if err := s.CreateRun(ctx, r, steps); err != nil {
		t.Fatal(err)
	}
	for _, run := range []*Run{main, r} {
		if err := s.UpdateStep(ctx, run.ID, "web:build", pipeline.StepResult{Status: pipeline.StatusSucceeded, Started: t0, Finished: t0.Add(100 * time.Second)}); err != nil {
			t.Fatal(err)
		}
		if err := s.UpdateStep(ctx, run.ID, "web:test", pipeline.StepResult{Status: pipeline.StatusFailed, Started: t0, Finished: t0.Add(30 * time.Second)}); err != nil {
			t.Fatal(err)
		}
		if err := s.FinishRun(ctx, run.ID, RunFailed, ""); err != nil {
			t.Fatal(err)
		}
	}
	// The branch run's files are not known yet: it is to be read.
	sin, err := s.RunsSinArchivos(ctx, a.ID, t0.Add(-time.Hour), 10)
	if err != nil || len(sin) != 1 || sin[0].ID != r.ID {
		t.Fatalf("sin archivos = %+v %v", sin, err)
	}
	if sha, err := s.ShaPrincipalAntes(ctx, a.ID, time.Now().Add(time.Minute)); err != nil || sha != "base" {
		t.Errorf("principal antes = %q %v", sha, err)
	}
	if err := s.GuardarArchivos(ctx, r.ID, []string{"web/src/i18n/es.ts"}, true); err != nil {
		t.Fatal(err)
	}
	if sin, _ := s.RunsSinArchivos(ctx, a.ID, t0.Add(-time.Hour), 10); len(sin) != 0 {
		t.Errorf("still to be read: %+v", sin)
	}
	h, err := s.HistorialPasos(ctx, a.ID, t0.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 4 {
		t.Fatalf("historial = %+v", h)
	}
	for _, p := range h {
		if p.RunID == r.ID && (!p.ConArchivos || !p.Leido || len(p.Archivos) != 1 || p.Branch != "arreglo") {
			t.Errorf("rama = %+v", p)
		}
		if p.Paso == "web:test" && (!p.Fallo || p.Seg != 30) {
			t.Errorf("web:test = %+v", p)
		}
	}
	// What the olfato did, and the run's machine time, come with the run.
	ol := []OlfatoPaso{{Paso: "web:test", Desde: 3, Rutas: []RutaOlfato{{Ruta: "web/src/i18n/", Fallas: 3, Corridas: 4}}}}
	if err := s.GuardarOlfato(ctx, r.ID, ol); err != nil {
		t.Fatal(err)
	}
	if err := s.GuardarAhorro(ctx, r.ID, Ahorro{Corridos: 130, Todo: 900}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRun(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ahorro == nil || got.Ahorro.Corridos != 130 || got.Ahorro.Todo != 900 {
		t.Errorf("ahorro = %+v", got.Ahorro)
	}
	if len(got.Olfato) != 1 || got.Olfato[0].Paso != "web:test" || got.Olfato[0].Rutas[0].Ruta != "web/src/i18n/" {
		t.Errorf("olfato = %+v", got.Olfato)
	}
	if got, _ := s.GetRun(ctx, main.ID); got.Ahorro != nil || got.Olfato != nil {
		t.Errorf("principal = %+v %+v", got.Ahorro, got.Olfato)
	}
}
