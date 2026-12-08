package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestDuracionesDePasos(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web"}}}
	sp.Default()
	a := &App{Name: "duraciones", Repo: "a/duraciones", Spec: sp}
	if err := s.CreateApp(ctx, a); err != nil {
		t.Fatal(err)
	}
	if d, m, err := s.DuracionesDePasos(ctx, a.Name); err != nil || len(d) != 0 || m != 0 {
		t.Fatalf("without runs: %v %s %v", d, m, err)
	}
	steps := []pipeline.Step{{ID: "web:build", Service: "web", Kind: pipeline.KindBuild}, {ID: "web:test", Service: "web", Kind: pipeline.KindTest}, {ID: "web:lint", Service: "web", Kind: pipeline.KindTest}}
	t0 := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	// Two runs: the build took 100 s, then 200 s; the test 10 s and 30 s;
	// the lint failed (it does not count).
	for i, dur := range []map[string]int{{"web:build": 100, "web:test": 10}, {"web:build": 200, "web:test": 30}} {
		r := &Run{AppID: a.ID, SHA: "s", Branch: "main", Event: "push", Deploy: i == 0}
		if err := s.CreateRun(ctx, r, steps); err != nil {
			t.Fatal(err)
		}
		for id, seg := range dur {
			if err := s.UpdateStep(ctx, r.ID, id, pipeline.StepResult{Status: pipeline.StatusSucceeded, Started: t0, Finished: t0.Add(time.Duration(seg) * time.Second)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.UpdateStep(ctx, r.ID, "web:lint", pipeline.StepResult{Status: pipeline.StatusFailed, Started: t0, Finished: t0.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	d, m, err := s.DuracionesDePasos(ctx, a.Name)
	if err != nil {
		t.Fatal(err)
	}
	// The newest counts 0.3: 0.3·200 + 0.7·100 = 130 s; 0.3·30 + 0.7·10 = 16 s.
	if got := d["web:build"]; got != 130*time.Second {
		t.Errorf("web:build = %s, want 2m10s", got)
	}
	if got := d["web:test"]; got != 16*time.Second {
		t.Errorf("web:test = %s, want 16s", got)
	}
	if _, ok := d["web:lint"]; ok {
		t.Errorf("a failed step counted: %v", d)
	}
	// 10, 30, 100, 200: the median is 65 s.
	if m != 65*time.Second {
		t.Errorf("median = %s, want 1m5s", m)
	}
}
