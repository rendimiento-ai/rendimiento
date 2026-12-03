package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// What «Sugerir» reads (encargo 128): each step that ran, with its node,
// and each run that started; what never started is left out.
func TestParaSugerir(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Test: &spec.Test{Image: "node:20", Command: "npm test"}}}}
	sp.Default()
	app := &App{Name: "sugerir", Repo: "p0dxD/sugerir", DefaultBranch: "main", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	steps := pipeline.Plan("sugerir", "reg", sp)
	run := &Run{AppID: app.ID, SHA: "a", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, steps); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateRun(ctx, &Run{AppID: app.ID, SHA: "b", Branch: "otra", Event: "push"}, steps); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimRun(ctx, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := s.UpdateStep(ctx, run.ID, steps[0].ID, pipeline.StepResult{Status: pipeline.StatusFailed, Message: "step failed: clone exited with code 128",
		Started: now.Add(-time.Minute), Finished: now, Lugares: []pipeline.Lugar{{Nodo: "macbook"}}}); err != nil {
		t.Fatal(err)
	}
	pasos, corridas, err := s.ParaSugerir(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(pasos) != 1 || pasos[0].Nodo != "macbook" || pasos[0].Status != "failed" || pasos[0].Run != run.ID {
		t.Fatalf("steps: %+v", pasos)
	}
	if len(corridas) != 1 || corridas[0].ID != run.ID || !corridas[0].Finished.IsZero() {
		t.Fatalf("runs: %+v", corridas)
	}
}
