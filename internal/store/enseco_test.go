package store

import (
	"context"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/revision"
)

// A run keeps what it checked en seco: the release, each check and its
// log, and whether one failed; the published release skips one a
// pre-deploy task blocked.
func TestRunDry(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "en-seco", Repo: "o/en-seco"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PublishedRelease(ctx, app.ID); err != ErrNotFound {
		t.Fatalf("published release of an app without one: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := s.CreateRelease(ctx, &Release{AppID: app.ID, SHA: "a", Images: map[string]string{}}); err != nil {
			t.Fatal(err)
		}
	}
	second, _ := s.GetRelease(ctx, app.ID, 2)
	if err := s.SetVerification(ctx, second.ID, VerifyBlocked, "not deployed"); err != nil {
		t.Fatal(err)
	}
	if rel, err := s.PublishedRelease(ctx, app.ID); err != nil || rel.Number != 1 {
		t.Fatalf("published release %+v, %v; want #1", rel, err)
	}

	run := &Run{AppID: app.ID, SHA: "b", Branch: "humo-con-clima", Event: "branch"}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRun(ctx, run.ID); got.Dry != nil || got.DryFailed() {
		t.Fatalf("a run with nothing en seco: %+v", got.Dry)
	}
	now := time.Now()
	if err := s.SaveRunDryTask(ctx, run.ID, ReleaseTask{Name: "humo", Status: TaskFailed, Message: "exit 1", Log: "falta el clima\n", StartedAt: &now, FinishedAt: &now}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRunDry(ctx, run.ID, DryRun{Release: 1, Failed: true}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRun(ctx, run.ID)
	if err != nil || got.Dry == nil || got.Dry.Release != 1 || !got.DryFailed() || len(got.Dry.Tasks) != 1 || got.Dry.Tasks[0].Status != TaskFailed {
		t.Fatalf("run %+v, %v", got.Dry, err)
	}
	if log, err := s.RunDryTaskLog(ctx, run.ID, "humo"); err != nil || log != "falta el clima\n" {
		t.Fatalf("log %q, %v", log, err)
	}
	if last, _ := s.LastRunOf(ctx, app.ID, "humo-con-clima"); !last.DryFailed() {
		t.Fatal("a run read without its steps forgets that its dry run failed")
	}

	none := &Run{AppID: app.ID, SHA: "c", Branch: "sin-version", Event: "branch"}
	if err := s.CreateRun(ctx, none, nil); err != nil {
		t.Fatal(err)
	}
	_ = s.SetRunDry(ctx, none.ID, DryRun{Note: "no release is published yet"})
	if got, _ := s.GetRun(ctx, none.ID); got.Dry == nil || got.Dry.Note == "" || got.Dry.Release != 0 || got.DryFailed() {
		t.Fatalf("a run with a note: %+v", got.Dry)
	}
}

// A run keeps what it checked en seco against a copy of the branch: which
// copy, its address until it is deleted, each check and its log; a check
// that failed there keeps the run from being merged by itself, also when
// nothing ran against the published release.
func TestRunDryCopy(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "en-seco-copia", Repo: "o/en-seco-copia"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "e", Branch: "renovate/react-19.x", Event: "branch"}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	dc := DryCopy{Kind: DryCopyPull, Pull: 31, URL: "https://reservas-pr-31.example.com"}
	if err := s.SetRunDryCopy(ctx, run.ID, dc, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRun(ctx, run.ID); got.Dry == nil || got.Dry.Copy == nil || got.Dry.Copy.Pull != 31 || got.Dry.Release != 0 || got.DryFailed() {
		t.Fatalf("a run checked against its pull request's copy: %+v", got.Dry)
	}
	now := time.Now()
	if err := s.SaveRunDryCopyTask(ctx, run.ID, ReleaseTask{Name: "pruebas", Status: TaskFailed, Message: "1 of 3 tests failed", Log: "reserva una cita\n", StartedAt: &now, FinishedAt: &now}); err != nil {
		t.Fatal(err)
	}
	dc.Failed = true
	if err := s.SetRunDryCopy(ctx, run.ID, dc, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRun(ctx, run.ID)
	if err != nil || !got.DryFailed() || !got.Dry.Copy.Failed || len(got.Dry.Copy.Tasks) != 1 || got.Dry.Copy.Tasks[0].Stage != dryStage || len(got.Dry.Tasks) != 0 {
		t.Fatalf("run %+v %+v, %v", got.Dry, got.Dry.Copy, err)
	}
	if log, err := s.RunDryCopyTaskLog(ctx, run.ID, "pruebas"); err != nil || log != "reserva una cita\n" {
		t.Fatalf("log %q, %v", log, err)
	}
	if _, err := s.RunDryCopyTaskLog(ctx, run.ID, "humo"); err != ErrNotFound {
		t.Fatalf("the log of a check that did not run: %v", err)
	}
	if last, _ := s.LastRunOf(ctx, app.ID, "renovate/react-19.x"); !last.DryFailed() {
		t.Fatal("a run read without its steps forgets that a check failed against the copy")
	}
	// The pull request closed: its copy is gone, and the page stops linking to it.
	if err := s.DryCopyGone(ctx, app.ID, 31); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRun(ctx, run.ID); !got.Dry.Copy.Gone {
		t.Fatalf("the copy after its pull request closed: %+v", got.Dry.Copy)
	}
}

// A dependency update's short copy keeps how it went step by step (it came
// up or not, its checks), which checks only warned, and what its pods
// showed when it failed.
func TestRunDryCopyDependencias(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "en-seco-deps", Repo: "o/en-seco-deps"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	run := &Run{AppID: app.ID, SHA: "d", Branch: "renovate/fastapi-0.x", Event: "branch"}
	if err := s.CreateRun(ctx, run, nil); err != nil {
		t.Fatal(err)
	}
	dc := DryCopy{Kind: DryCopyShort, Deps: true, Started: DryFailed, Failed: true, Advisory: []string{"humo"},
		Evidence: &ReleaseEvidence{Where: "kubernetes", Services: []ServiceEvidence{{Name: "api"}}}}
	if err := s.SetRunDryCopy(ctx, run.ID, dc, true); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := got.Dry.Copy
	if !got.DryFailed() || !c.Deps || c.Started != DryFailed || c.Health != "" || len(c.Advisory) != 1 || c.Advisory[0] != "humo" ||
		c.Evidence == nil || c.Evidence.Where != "kubernetes" || len(c.Evidence.Services) != 1 {
		t.Fatalf("a dependency update's copy that did not come up: %+v", c)
	}
	// One that came up and passed its checks keeps no evidence.
	dc = DryCopy{Kind: DryCopyShort, Deps: true, Started: DryOK, Health: DryOK}
	if err := s.SetRunDryCopy(ctx, run.ID, dc, false); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetRun(ctx, run.ID)
	if c := got.Dry.Copy; got.DryFailed() || c.Started != DryOK || c.Health != DryOK || c.Evidence != nil || c.Advisory != nil {
		t.Fatalf("a dependency update's copy that passed: %+v", c)
	}
	// The security review of the running copy (encargo 168) is kept with it.
	dc.Failed, dc.PorSeguridad = true, true
	dc.Seguridad = &revision.Revision{Detenida: true, Hallazgos: []revision.Hallazgo{{Huella: "h", Clase: revision.Corriendo, Gravedad: revision.Critica, Detiene: true,
		Title: "The .env file answers to anyone", Evidencia: revision.Evidencia{Peticion: "GET /.env", Respuesta: "200 OK, 2 variables: NAME=…"}}}}
	if err := s.SetRunDryCopy(ctx, run.ID, dc, true); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetRun(ctx, run.ID)
	if c := got.Dry.Copy; !got.DryFailed() || !c.PorSeguridad || c.Seguridad == nil || len(c.Seguridad.Detienen()) != 1 ||
		c.Seguridad.Hallazgos[0].Evidencia.Peticion != "GET /.env" {
		t.Fatalf("the copy's security review: %+v", c)
	}
}
