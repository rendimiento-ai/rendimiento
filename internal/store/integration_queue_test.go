package store

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
)

func TestIntegrationQueuePinsTheTestedMerge(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "integration", Repo: "example/integration"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	head, secondHead, base, candidate := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
	first, err := s.QueueIntegration(ctx, app.ID, 1, "first", head, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.QueueIntegration(ctx, app.ID, 1, "first", head, "reviewer"); !errors.Is(err, ErrIntegrationQueueOpen) {
		t.Fatalf("duplicate open request: %v", err)
	}
	second, err := s.QueueIntegration(ctx, app.ID, 2, "second", secondHead, "reviewer")
	if err != nil {
		t.Fatal(err)
	}

	runFor := func(sha, event string, deploy bool) *Run {
		t.Helper()
		r := &Run{AppID: app.ID, SHA: sha, Branch: "scratch", Event: event, Deploy: deploy}
		if err := s.CreateRun(ctx, r, []pipeline.Step{{ID: "check", Kind: pipeline.KindTest}}); err != nil {
			t.Fatal(err)
		}
		return r
	}
	branchRun := runFor(head, "branch", false)
	deployRun := runFor(candidate, IntegrationCandidateEvent, true)
	mixRun := runFor(candidate, IntegrationCandidateEvent, false)
	for _, tc := range []struct{ id, run int64 }{
		{first, branchRun.ID}, {first, deployRun.ID}, {second, mixRun.ID},
	} {
		if ok, err := s.BindIntegrationCandidate(ctx, tc.id, base, candidate, tc.run); err != nil || ok {
			t.Fatalf("bound invalid or out-of-order run %d: %v, %v", tc.run, ok, err)
		}
	}
	if ok, err := s.BindIntegrationCandidate(ctx, first, base, candidate, mixRun.ID); err != nil || !ok {
		t.Fatalf("bind candidate: %v, %v", ok, err)
	}
	check := func(base, head string, want bool) {
		t.Helper()
		if got, err := s.IntegrationCandidateReady(ctx, first, base, head); err != nil || got != want {
			t.Fatalf("readiness: %v, %v; wanted %v", got, err, want)
		}
	}
	check(base, head, false)
	if _, err := s.pool.Exec(ctx, "UPDATE steps SET status = 'succeeded' WHERE run_id = $1", mixRun.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishRun(ctx, mixRun.ID, RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	check(base, head, true)
	check(strings.Repeat("e", 40), head, false)
	check(base, secondHead, false)
	if ok, err := s.CloseIntegration(ctx, first, "superseded"); err != nil || !ok {
		t.Fatalf("release the first slot: %v, %v", ok, err)
	}
	check(base, head, false)
	if ok, err := s.BindIntegrationCandidate(ctx, second, base, candidate, mixRun.ID); err != nil || ok {
		t.Fatalf("reused another entry's evidence: %v, %v", ok, err)
	}
	secondCandidate := strings.Repeat("f", 40)
	secondRun := runFor(secondCandidate, IntegrationCandidateEvent, false)
	if ok, err := s.BindIntegrationCandidate(ctx, second, base, secondCandidate, secondRun.ID); err != nil || !ok {
		t.Fatalf("bind the second entry: %v, %v", ok, err)
	}
	if err := s.FinishRun(ctx, secondRun.ID, RunFailed, "failed on the combined tree"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.IntegrationCandidateReady(ctx, second, base, secondHead); err != nil || ok {
		t.Fatalf("failed candidate was ready: %v, %v", ok, err)
	}
}
