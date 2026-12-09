package platform

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type integrationForge struct {
	fakeGitHub
	refs map[string]string
}

func (f *integrationForge) BranchSHA(_ context.Context, _ int64, _, branch string) (string, error) {
	sha, ok := f.refs[branch]
	if !ok {
		return "", forja.ErrNotFound
	}
	return sha, nil
}

func (f *integrationForge) CreateIntegrationCandidate(_ context.Context, _ int64, _, branch, base, head string) (string, error) {
	if !forja.ReservedIntegrationBranch(branch) || base != f.refs["main"] || head != f.pulls[0].Head.SHA {
		return "", errors.New("unexpected integration refs")
	}
	sha := strings.Repeat("a", 20) + base[:20]
	f.refs[branch] = sha
	f.files[sha] = f.files["main"]
	return sha, nil
}

func (f *integrationForge) DeleteBranch(ctx context.Context, installation int64, repo, branch string) error {
	delete(f.refs, branch)
	return f.fakeGitHub.DeleteBranch(ctx, installation, repo, branch)
}

func TestIntegrationWorkerReplacesStaleCandidates(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	app := &store.App{Name: "integration-worker", Repo: "example/integration", DefaultBranch: "main"}
	if err := db.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	head, base, newBase := strings.Repeat("b", 40), strings.Repeat("c", 40), strings.Repeat("d", 40)
	pr := forja.Change{Number: 1, State: "open"}
	pr.Base.Ref = "main"
	pr.Head.Ref, pr.Head.SHA, pr.Head.Repo.FullName = "proposal", head, app.Repo
	forge := &integrationForge{refs: map[string]string{"main": base}}
	forge.pulls = []forja.Change{pr}
	forge.files = map[string]fstest.MapFS{"main": {
		spec.FileName: {Data: []byte("tasks:\n  - name: check\n    image: alpine:3\n    command: echo checked\n")},
	}}
	p := &Platform{Store: db, Forja: forge, Hub: events.NewHub()}
	source := &store.Run{AppID: app.ID, Branch: pr.Head.Ref, SHA: head, Event: "branch"}
	if err := db.CreateRun(ctx, source, nil); err != nil {
		t.Fatal(err)
	}
	var reject *NotApprovable
	if _, err := p.RequestIntegrationTest(ctx, source.ID, "reviewer"); !errors.As(err, &reject) {
		t.Fatalf("accepted a run that had not passed: %v", err)
	}
	if err := db.FinishRun(ctx, source.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	forge.pulls[0].Head.SHA = base
	if _, err := p.RequestIntegrationTest(ctx, source.ID, "reviewer"); !errors.As(err, &reject) {
		t.Fatalf("accepted a different pull request commit: %v", err)
	}
	forge.pulls[0].Head.SHA = head
	queued, err := p.RequestIntegrationTest(ctx, source.ID, "reviewer")
	if err != nil || queued.ID == 0 || queued.State != "queued" {
		t.Fatalf("request = %+v, %v", queued, err)
	}
	if duplicate, err := p.RequestIntegrationTest(ctx, source.ID, "reviewer"); err != nil || duplicate.ID != queued.ID {
		t.Fatalf("same commit produced another queue entry: %+v, %v", duplicate, err)
	}
	id := queued.ID
	tick := func() {
		t.Helper()
		if err := p.advanceIntegrationQueue(ctx, app); err != nil {
			t.Fatal(err)
		}
	}
	front := func() store.IntegrationRequest {
		t.Helper()
		item, err := db.NextIntegrationCandidate(ctx, app.ID)
		if err != nil || item.ID != id {
			t.Fatalf("front = %+v, %v", item, err)
		}
		return item
	}
	getRun := func(item store.IntegrationRequest) *store.Run {
		t.Helper()
		r, err := db.GetRun(ctx, item.RunID)
		if err != nil {
			t.Fatal(err)
		}
		if r.Event != store.IntegrationCandidateEvent || r.Deploy || !forja.ReservedIntegrationBranch(r.Branch) {
			t.Fatalf("candidate run has unexpected scope: %+v", r)
		}
		return r
	}
	tick()
	first := getRun(front())
	if status, err := db.IntegrationStatusForRun(ctx, source.ID); err != nil || status.State != "testing" || status.CandidateID != first.ID {
		t.Fatalf("status while in CI = %+v, %v", status, err)
	}
	forge.refs["main"] = newBase
	tick()
	if item := front(); item.RunID != 0 || item.Head != head {
		t.Fatalf("stale base kept CI evidence or lost approval: %+v", item)
	}
	if _, ok := forge.refs[first.Branch]; !ok {
		t.Fatal("scratch ref was deleted before its run finished")
	}
	if err := db.UpdateStep(ctx, first.ID, "check:task", pipeline.StepResult{Status: pipeline.StatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishRun(ctx, first.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	tick()
	if item := front(); item.Base != newBase || item.RunID == first.ID {
		t.Fatalf("replacement candidate = %+v", item)
	}
	second := getRun(front())
	if _, ok := forge.refs[first.Branch]; ok {
		t.Fatal("finished stale ref was not cleaned up")
	}
	if ready, err := db.IntegrationCandidateReady(ctx, id, newBase, head); err != nil || ready {
		t.Fatalf("old successful CI was reused: %v, %v", ready, err)
	}
	forge.pulls[0].Head.SHA = strings.Repeat("e", 40)
	tick()
	if _, err := db.NextIntegrationCandidate(ctx, app.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("the new PR commit should require approval: %v", err)
	}
	if status, err := db.IntegrationStatusForRun(ctx, source.ID); err != nil || status.State != "superseded" {
		t.Fatalf("status after the PR changed = %+v, %v", status, err)
	}
	if err := db.FinishRun(ctx, second.ID, store.RunFailed, "test"); err != nil {
		t.Fatal(err)
	}
	tick()
	if _, ok := forge.refs[second.Branch]; ok {
		t.Fatal("retired candidate branch was not removed")
	}
	if len(forge.merged) != 0 || forge.refs["main"] != newBase {
		t.Fatal("queue worker modified the published branch")
	}
}
