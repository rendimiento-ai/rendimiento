package store

import (
	"context"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// An app's GitOps setting: Apagado until set; a write keeps its commit, a
// failed one keeps the commit before with why, and a new repository
// forgets the last write (encargo 157).
func TestAppGitOps(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "gitops-tienda", Repo: "o/gitops-tienda", InstallationID: 1, DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	g, err := s.AppGitOps(ctx, app.ID)
	if err != nil || g.Mode != GitOpsApagado || g.Branch != "main" || g.On() {
		t.Fatalf("before setting it: %+v %v", g, err)
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsEspejo, "o/config", "main", "tienda", "ana"); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordGitOpsWrite(ctx, app.ID, 7, "abc1234", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordGitOpsWrite(ctx, app.ID, 8, "", "403 forbidden"); err != nil {
		t.Fatal(err)
	}
	g, err = s.AppGitOps(ctx, app.ID)
	if err != nil || !g.On() || g.Folder != "tienda" || g.UpdatedBy != "ana" || g.LastRelease == nil || *g.LastRelease != 7 || g.LastCommit != "abc1234" || g.LastError != "403 forbidden" || g.LastAt == nil {
		t.Fatalf("after a failed write: %+v %v", g, err)
	}
	// The same version again changes no file: no new commit, the last stays.
	if err := s.RecordGitOpsWrite(ctx, app.ID, 8, "", ""); err != nil {
		t.Fatal(err)
	}
	g, _ = s.AppGitOps(ctx, app.ID)
	if *g.LastRelease != 8 || g.LastCommit != "abc1234" || g.LastError != "" {
		t.Fatalf("a write with nothing to change: %+v", g)
	}
	// Same place: the last write stays. Another repository: it is forgotten.
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsApagado, "o/config", "main", "tienda", "ana"); err != nil {
		t.Fatal(err)
	}
	if g, _ = s.AppGitOps(ctx, app.ID); g.LastCommit != "abc1234" || g.On() {
		t.Fatalf("turned off in the same place: %+v", g)
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsEspejo, "o/otro", "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if g, _ = s.AppGitOps(ctx, app.ID); g.LastCommit != "" || g.LastRelease != nil || g.LastAt != nil {
		t.Fatalf("a new repository keeps the old write: %+v", g)
	}
}
