package platform

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/pgprueba"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func TestPublishLocalIntegrationFromQueue(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	db, err := store.Open(ctx, pgprueba.Base(t, migrarStore))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)

	repo := t.TempDir()
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", repo, "-c", "user.name=Integration test", "-c", "user.email=ci@example.com"}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "--bare", "--initial-branch=main")
	specBlob := git("tasks:\n  - name: check\n    image: alpine:3\n    command: echo checked\n", "hash-object", "-w", "--stdin")
	tree := func(content string) string {
		blob := git(content, "hash-object", "-w", "--stdin")
		return git("100644 blob "+blob+"\tcheck.txt\n100644 blob "+specBlob+"\trendimiento.yaml\n", "mktree")
	}
	base := git("", "commit-tree", git("", "mktree"), "-m", "base")
	testedTree := tree("tested\n")
	head := git("", "commit-tree", testedTree, "-p", base, "-m", "proposal")
	candidate := git("", "commit-tree", testedTree, "-p", base, "-p", head, "-m", "candidate")
	newBase := git("", "commit-tree", tree("new main\n"), "-p", base, "-m", "new main")
	newHead := git("", "commit-tree", tree("new proposal\n"), "-p", head, "-m", "new proposal")

	app := &store.App{Name: "local-integration", Repo: "example/internal", DefaultBranch: "main"}
	if err := db.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	id, err := db.QueueIntegration(ctx, app.ID, 1, "proposal", head, "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	run := &store.Run{AppID: app.ID, SHA: candidate, Branch: "rendimiento-integracion/1-1234567890abcdef", Event: store.IntegrationCandidateEvent}
	if err := db.QueueIntegrationCandidate(ctx, id, base, run, []pipeline.Step{{ID: "check", Kind: pipeline.KindTest}}); err != nil {
		t.Fatal(err)
	}
	if sha, err := db.IntegrationCandidateSHA(ctx, id, base, head); err != nil || sha != "" {
		t.Fatalf("incomplete CI returned evidence: %q, %v", sha, err)
	}
	if got := git("", "show", candidate+":check.txt"); got != "tested" {
		t.Fatalf("candidate test failed: %q", got)
	}
	if err := db.UpdateStep(ctx, run.ID, "check", pipeline.StepResult{Status: pipeline.StatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	if err := db.FinishRun(ctx, run.ID, store.RunSucceeded, ""); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, currentBase, currentHead, want string
	}{
		{"unchanged", base, head, candidate},
		{"main advanced", newBase, head, newBase},
		{"proposal advanced", base, newHead, base},
	} {
		t.Run(tc.name, func(t *testing.T) {
			git("", "update-ref", "refs/heads/main", base)
			git("", "update-ref", "refs/heads/proposal", head)
			approved, err := db.IntegrationCandidateSHA(ctx, id, base, head)
			if err != nil || approved != candidate {
				t.Fatalf("queue evidence: %q, %v", approved, err)
			}
			// Move the refs after reading the evidence and before publication.
			git("", "update-ref", "refs/heads/main", tc.currentBase, base)
			git("", "update-ref", "refs/heads/proposal", tc.currentHead, head)
			err = publishLocalIntegration(ctx, repo, "main", "proposal", base, head, approved, "")
			if (err == nil) != (tc.want == candidate) {
				t.Fatalf("unexpected publication result: %v", err)
			}
			if got := git("", "rev-parse", "refs/heads/main"); got != tc.want {
				t.Fatalf("main = %s, want %s", got, tc.want)
			}
			if got := git("", "rev-parse", "refs/heads/proposal"); got != tc.currentHead {
				t.Fatalf("proposal = %s, want %s", got, tc.currentHead)
			}
		})
	}

	t.Run("approved publication recovers queued deployment", func(t *testing.T) {
		git("", "update-ref", "refs/heads/main", base)
		git("", "update-ref", "refs/heads/proposal", head)
		p := &Platform{Store: db, Hub: events.NewHub(), Config: Config{
			InternalGitOrigins:      map[int64]string{app.ID: "https://git.example.lan/demo.git"},
			InternalGitRepositories: map[int64]string{app.ID: repo},
		}}
		source := &store.Run{AppID: app.ID, Branch: "proposal", SHA: head}
		if _, err := p.ApproveInternalPublication(ctx, app, source, run.ID+1, "reviewer"); err == nil {
			t.Fatal("approval for a different candidate was accepted")
		}
		approval := localPublicationApproval{RequestID: id, CandidateID: run.ID, Base: base, Head: head, Candidate: candidate}
		if _, err := p.publishLocalRelease(ctx, app, repo, approval); err == nil {
			t.Fatal("publication without a person was accepted")
		}
		approval.By = "reviewer"
		// Simulate Git committing just before the database transaction is lost.
		receipt := fmt.Sprintf("refs/rendimiento/publicaciones/%d", id)
		if err := publishLocalIntegration(ctx, repo, "main", "proposal", base, head, candidate, receipt); err != nil {
			t.Fatal(err)
		}
		deploy, err := p.ApproveInternalPublication(ctx, app, source, run.ID, approval.By)
		if err != nil || !deploy.Deploy || deploy.SHA != candidate || deploy.Branch != "main" {
			t.Fatalf("deploy = %+v, %v", deploy, err)
		}
		if _, err := p.publishLocalRelease(ctx, app, repo, approval); err == nil {
			t.Fatal("publication queued a second deploy")
		}
		stored, err := db.GetRun(ctx, deploy.ID)
		if err != nil || stored.SHA != candidate || stored.ApprovedBy != "reviewer" || !stored.Deploy || len(stored.Steps) != 1 {
			t.Fatalf("stored deploy = %+v, %v", stored, err)
		}
		if err := db.UpdateAppSpec(ctx, app.ID, spec.Spec{}); err != nil {
			t.Fatal(err)
		}
		pinned, err := db.IntegrationPublicationSpec(ctx, deploy.ID)
		if err != nil || len(pinned.Tasks) != 1 || pinned.Tasks[0].Name != "check" {
			t.Fatalf("pinned spec = %+v, %v", pinned, err)
		}
	})

}
