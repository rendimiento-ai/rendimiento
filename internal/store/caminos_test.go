package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestRunHistory(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "caminos", Repo: "o/caminos", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	steps := func() []pipeline.Step {
		return []pipeline.Step{{ID: "web:test", Service: "web", Kind: pipeline.KindTest}, {ID: "web:build", Service: "web", Kind: pipeline.KindBuild}}
	}
	// main: built and released
	main := &Run{AppID: app.ID, SHA: "aaa", Branch: "main", Event: "push", Deploy: true}
	if err := s.CreateRun(ctx, main, steps()); err != nil {
		t.Fatal(err)
	}
	_ = s.FinishRun(ctx, main.ID, RunSucceeded, "released #1")
	if err := s.CreateRelease(ctx, &Release{AppID: app.ID, RunID: &main.ID, SHA: "aaa", Images: map[string]string{"web": "r/w@sha256:1"}}); err != nil {
		t.Fatal(err)
	}
	// a branch whose tests failed
	br := &Run{AppID: app.ID, SHA: "bbb", Branch: "arreglo", Event: "push"}
	if err := s.CreateRun(ctx, br, steps()); err != nil {
		t.Fatal(err)
	}
	_ = s.UpdateStep(ctx, br.ID, "web:test", pipeline.StepResult{Status: pipeline.StatusFailed, Message: "2 tests failed", Finished: time.Now()})
	_ = s.FinishRun(ctx, br.ID, RunFailed, "web:test failed")

	h, err := s.RunHistory(ctx, app.ID, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 2 || h[0].ID != main.ID || h[1].ID != br.ID {
		t.Fatalf("history = %+v", h)
	}
	if h[0].Release != 1 || len(h[0].Failed) != 0 || h[0].Message != "released #1" {
		t.Fatalf("main run = %+v", h[0])
	}
	if h[1].Release != 0 || len(h[1].Failed) != 1 || h[1].Failed[0] != "web:test" || h[1].Status != RunFailed {
		t.Fatalf("branch run = %+v", h[1])
	}
	if old, _ := s.RunHistory(ctx, app.ID, time.Now().Add(time.Hour)); len(old) != 0 {
		t.Fatalf("runs before since were listed: %+v", old)
	}
}

// Each branch's last run, however old, with the steps that failed in it.
func TestLastRunByBranch(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	var appID int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO apps (name, repo, installation_id, spec) VALUES ('abiertas-ultimas', 'x/abiertas-ultimas', 1, '{}') RETURNING id`).Scan(&appID); err != nil {
		t.Fatal(err)
	}
	run := func(branch, status string, age time.Duration) int64 {
		var id int64
		if err := s.pool.QueryRow(ctx, `INSERT INTO runs (app_id, sha, branch, event, deploy, status, created_at) VALUES ($1, 'abc', $2, 'push', false, $3, $4) RETURNING id`,
			appID, branch, status, time.Now().Add(-age)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	run("vieja", "failed", 60*24*time.Hour)
	ultima := run("vieja", "failed", 40*24*time.Hour)
	if _, err := s.pool.Exec(ctx, `INSERT INTO steps (run_id, step_id, service, kind, status) VALUES ($1, 'web:test', 'web', 'test', 'failed'), ($1, 'web:build', 'web', 'build', 'succeeded')`, ultima); err != nil {
		t.Fatal(err)
	}
	nueva := run("nueva", "succeeded", time.Hour)
	got, err := s.LastRunByBranch(ctx, appID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["vieja"].ID != ultima || got["nueva"].ID != nueva {
		t.Fatalf("got %+v", got)
	}
	if f := got["vieja"].Failed; len(f) != 1 || f[0] != "web:test" {
		t.Errorf("failed steps %v", f)
	}
}
