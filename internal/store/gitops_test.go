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

// Git manda (encargo 159): an app in mode Git is listed for the loop that
// reads its repository, and each read keeps its commit, or why it failed
// with the commit before.
func TestAppGitManda(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "gitmanda-tienda", Repo: "o/gitmanda-tienda", InstallationID: 1, DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsGit, "o/config-manda", "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	listed := func() bool {
		all, err := s.AppsGitManda(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range all {
			if g.AppID == app.ID {
				return true
			}
		}
		return false
	}
	if !listed() {
		t.Fatal("an app in mode Git is not listed")
	}
	g, _ := s.AppGitOps(ctx, app.ID)
	if !g.On() || !g.Manda() {
		t.Fatalf("mode Git neither writes nor decides: %+v", g)
	}
	if err := s.RecordGitSync(ctx, app.ID, "c1", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordGitSync(ctx, app.ID, "", "ambientes/produccion/version.yaml: numero is missing"); err != nil {
		t.Fatal(err)
	}
	g, _ = s.AppGitOps(ctx, app.ID)
	if g.SyncCommit != "c1" || g.SyncError == "" || g.SyncAt == nil {
		t.Fatalf("after a failed read: %+v", g)
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsEspejo, "o/config-manda", "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if g, _ = s.AppGitOps(ctx, app.ID); g.Manda() || g.SyncCommit != "c1" || listed() {
		t.Fatalf("back to Espejo in the same place: %+v", g)
	}
}

// Other forms of the repository (encargo 160): carpetas until set; a form
// and its places are kept, and changing them forgets the last write and
// read, which were somewhere else.
func TestAppGitOpsForma(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "gitops-formas", Repo: "o/gitops-formas", InstallationID: 1, DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if g, err := s.AppGitOps(ctx, app.ID); err != nil || g.Forma != FormaCarpetas {
		t.Fatalf("before setting it: %+v %v", g, err)
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsGit, "o/config", "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.AppGitOps(ctx, app.ID); g.Forma != FormaCarpetas || len(g.Lugares) != 0 {
		t.Fatalf("a setting without a form: %+v", g)
	}
	if err := s.RecordGitOpsWrite(ctx, app.ID, 3, "abc1234", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordGitSync(ctx, app.ID, "abc1234", ""); err != nil {
		t.Fatal(err)
	}
	lugares := map[string]LugarGitOps{"pruebas": {Repo: "o/config-qa", Rama: "estable"}}
	if err := s.SetAppGitOpsForma(ctx, app.ID, FormaRepos, lugares); err != nil {
		t.Fatal(err)
	}
	g, err := s.AppGitOps(ctx, app.ID)
	if err != nil || g.Forma != FormaRepos || g.Lugares["pruebas"] != lugares["pruebas"] || g.LastCommit != "" || g.SyncCommit != "" || g.LastRelease != nil {
		t.Fatalf("after a new form: %+v %v", g, err)
	}
	// The same form and places again: nothing forgotten.
	if err := s.RecordGitOpsWrite(ctx, app.ID, 4, "def5678", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAppGitOpsForma(ctx, app.ID, FormaRepos, lugares); err != nil {
		t.Fatal(err)
	}
	if g, _ = s.AppGitOps(ctx, app.ID); g.LastCommit != "def5678" {
		t.Fatalf("the same form forgot the last write: %+v", g)
	}
	// Mode Git keeps listing it with its form.
	apps, err := s.AppsGitManda(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range apps {
		if a.AppID == app.ID && a.Forma != FormaRepos {
			t.Fatalf("listed without its form: %+v", a)
		}
	}
	if err := s.SetAppGitOpsForma(ctx, app.ID, "monorepo", nil); err == nil {
		t.Fatal("a form the database does not know")
	}
}

// Renovate in the configuration repository (encargo 161): off until set,
// kept, and listed only for apps in mode Git.
func TestAppGitOpsRenovate(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "gitops-renovate", Repo: "o/gitops-renovate", InstallationID: 1, DefaultBranch: "main", Spec: spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAppGitOpsRenovate(ctx, app.ID, true, "ana"); err != ErrNotFound {
		t.Fatalf("without a setting: %v", err)
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsEspejo, "o/gitops-renovate-config", "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.AppGitOps(ctx, app.ID); g.Renovate {
		t.Fatal("on before anyone switched it on")
	}
	if err := s.SetAppGitOpsRenovate(ctx, app.ID, true, "ana"); err != nil {
		t.Fatal(err)
	}
	if g, _ := s.AppGitOps(ctx, app.ID); !g.Renovate {
		t.Fatal("not kept")
	}
	listed := func() bool {
		gs, err := s.AppsGitOpsRenovate(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range gs {
			if g.AppID == app.ID {
				return true
			}
		}
		return false
	}
	if listed() {
		t.Fatal("listed in mode Espejo")
	}
	if err := s.SetAppGitOps(ctx, app.ID, GitOpsGit, "o/gitops-renovate-config", "main", "", "ana"); err != nil {
		t.Fatal(err)
	}
	if !listed() {
		t.Fatal("not listed in mode Git")
	}
}
