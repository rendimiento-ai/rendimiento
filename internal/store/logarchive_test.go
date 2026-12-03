package store

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestLogArchiveBookkeeping(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "shop", Repo: "o/shop", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	_ = s.CreateApp(ctx, app)
	run := &Run{AppID: app.ID, SHA: "a", Branch: "main", Event: "push", Deploy: true}
	if err := s.CreateRun(ctx, run, []pipeline.Step{{ID: "web:build", Service: "web", Kind: pipeline.KindBuild}}); err != nil {
		t.Fatal(err)
	}
	logText := "building… ✓ done 🚀\n" // multi-byte characters: bytes ≠ characters
	// Cut inside the "✓" (3 bytes), as the recorder's 16 KiB cut can.
	cut := strings.Index(logText, "✓") + 1
	_ = s.AppendLog(ctx, run.ID, "web:build", logText[:cut])
	_ = s.AppendLog(ctx, run.ID, "web:build", logText[cut:])
	if steps, _ := s.UnarchivedSteps(ctx, time.Now(), 10); len(steps) != 0 {
		t.Fatal("a running run's logs must not be archived")
	}
	_, _ = s.ClaimRun(ctx, nil)
	_ = s.FinishRun(ctx, run.ID, RunSucceeded, "")
	steps, err := s.UnarchivedSteps(ctx, time.Now().Add(time.Second), 10)
	if err != nil || len(steps) != 1 || steps[0].App != "shop" || steps[0].Log != logText || steps[0].Through == 0 {
		t.Fatalf("unarchived = %+v, %v", steps, err)
	}
	if _, _, pending, _ := s.ArchiveStats(ctx); pending != 1 {
		t.Fatalf("a log in chunks waits to be archived: pending %d", pending)
	}
	// Output that arrived after the read: the log is not marked, and the
	// chunks read are not lost.
	_ = s.AppendLog(ctx, run.ID, "web:build", "late line\n")
	if ok, err := s.MarkArchived(ctx, steps[0], "runs/shop/1/web_build.log.gz"); ok || err != nil {
		t.Fatalf("a log that grew must not be marked: %v %v", ok, err)
	}
	if log, _, _ := s.StepLog(ctx, run.ID, "web:build"); log != logText+"late line\n" {
		t.Fatalf("after a refused mark: %q", log)
	}
	steps, _ = s.UnarchivedSteps(ctx, time.Now().Add(time.Second), 10)
	if len(steps) != 1 || steps[0].Log != logText+"late line\n" {
		t.Fatalf("unarchived again = %+v", steps)
	}
	if ok, err := s.MarkArchived(ctx, steps[0], "runs/shop/1/web_build.log.gz"); !ok || err != nil {
		t.Fatalf("mark archived: %v %v", ok, err)
	}
	var chunks int
	_ = s.pool.QueryRow(ctx, `SELECT count(*) FROM step_log_chunks WHERE run_id = $1`, run.ID).Scan(&chunks)
	if chunks != 0 {
		t.Fatalf("%d chunks left after archiving", chunks)
	}
	log, ref, err := s.StepLog(ctx, run.ID, "web:build")
	if err != nil || log != "" || ref != "runs/shop/1/web_build.log.gz" {
		t.Fatalf("after archiving: log %q ref %q %v", log, ref, err)
	}
	n, bytes, pending, err := s.ArchiveStats(ctx)
	if err != nil || n != 1 || bytes != int64(len(logText+"late line\n")) || pending != 0 {
		t.Fatalf("stats: %d %d %d %v", n, bytes, pending, err)
	}
}

// A step whose log the previous version wrote in steps.log is read and
// archived from the column, as before.
func TestLogArchiveFromTheColumn(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "shop-columna", Repo: "o/shop-columna", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	_ = s.CreateApp(ctx, app)
	run := &Run{AppID: app.ID, SHA: "a", Branch: "main", Event: "push", Deploy: true}
	if err := s.CreateRun(ctx, run, []pipeline.Step{{ID: "web:build", Service: "web", Kind: pipeline.KindBuild}}); err != nil {
		t.Fatal(err)
	}
	logText := "building… ✓ done 🚀\n"
	// What the previous version's AppendLog does.
	if _, err := s.pool.Exec(ctx, `UPDATE steps SET log = right(log || $3, $4) WHERE run_id = $1 AND step_id = $2`, run.ID, "web:build", logText, maxLog); err != nil {
		t.Fatal(err)
	}
	if log, _, _ := s.StepLog(ctx, run.ID, "web:build"); log != logText {
		t.Fatalf("log from the column = %q", log)
	}
	_, _ = s.ClaimRun(ctx, nil)
	_ = s.FinishRun(ctx, run.ID, RunSucceeded, "")
	steps, err := s.UnarchivedSteps(ctx, time.Now().Add(time.Second), 10)
	if err != nil || len(steps) != 1 || steps[0].Log != logText || steps[0].Through != 0 {
		t.Fatalf("unarchived = %+v, %v", steps, err)
	}
	stale := steps[0]
	stale.Log = logText[1:]
	if ok, err := s.MarkArchived(ctx, stale, "runs/shop-columna/1/web_build.log.gz"); ok || err != nil {
		t.Fatalf("a log of a different size must not be marked: %v %v", ok, err)
	}
	if ok, err := s.MarkArchived(ctx, steps[0], "runs/shop-columna/1/web_build.log.gz"); !ok || err != nil {
		t.Fatalf("mark archived (len counts bytes): %v %v", ok, err)
	}
	if log, ref, _ := s.StepLog(ctx, run.ID, "web:build"); log != "" || ref == "" {
		t.Fatalf("after archiving: %q %q", log, ref)
	}
}

// A failed run whose logs were archived, retried: the step's earlier
// attempt moves to its previous logs, the new attempt starts with the
// retry's line and is read (not the archived one), and once the retry
// ends it is archived again, as attempt two (pendiente 275).
func TestLogArchiveRetried(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "shop-reintento", Repo: "o/shop-reintento", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	_ = s.CreateApp(ctx, app)
	run := &Run{AppID: app.ID, SHA: "a", Branch: "rama", Event: "push"}
	if err := s.CreateRun(ctx, run, []pipeline.Step{
		{ID: "web:build", Service: "web", Kind: pipeline.KindBuild},
		{ID: "web:test", Service: "web", Kind: pipeline.KindTest},
	}); err != nil {
		t.Fatal(err)
	}
	_, _ = s.ClaimRun(ctx, nil)
	_ = s.AppendLog(ctx, run.ID, "web:build", "built\n")
	_ = s.UpdateStep(ctx, run.ID, "web:build", pipeline.StepResult{Status: pipeline.StatusSucceeded})
	_ = s.AppendLog(ctx, run.ID, "web:test", "first try failed\n")
	_ = s.UpdateStep(ctx, run.ID, "web:test", pipeline.StepResult{Status: pipeline.StatusFailed})
	_ = s.FinishRun(ctx, run.ID, RunFailed, "")
	steps, err := s.UnarchivedSteps(ctx, time.Now().Add(time.Second), 10)
	if err != nil || len(steps) != 2 {
		t.Fatalf("unarchived = %+v, %v", steps, err)
	}
	for _, st := range steps {
		if st.Intento != 0 {
			t.Fatalf("a first attempt is attempt 0: %+v", st)
		}
		if ok, err := s.MarkArchived(ctx, st, "runs/shop-reintento/1/"+st.StepID); !ok || err != nil {
			t.Fatalf("mark %s: %v %v", st.StepID, ok, err)
		}
	}

	if _, err := s.RetryRun(ctx, run.ID, 3); err != nil {
		t.Fatal(err)
	}
	p, err := s.StepLogPartes(ctx, run.ID, "web:test")
	if err != nil || p.Ref != "" || len(p.Previos) != 1 || p.Previos[0] != "runs/shop-reintento/1/web:test" || !strings.Contains(p.Log, "=== retry 1") {
		t.Fatalf("after the retry: %+v %v", p, err)
	}
	// The step that passed keeps its archived log alone.
	if b, _ := s.StepLogPartes(ctx, run.ID, "web:build"); b.Ref == "" || len(b.Previos) != 0 || b.Log != "" {
		t.Fatalf("the passed step: %+v", b)
	}
	_, _ = s.ClaimRun(ctx, nil)
	_ = s.AppendLog(ctx, run.ID, "web:test", "second try passed\n")
	_ = s.UpdateStep(ctx, run.ID, "web:test", pipeline.StepResult{Status: pipeline.StatusSucceeded})
	if p, _ = s.StepLogPartes(ctx, run.ID, "web:test"); !strings.HasSuffix(p.Log, "===\nsecond try passed\n") {
		t.Fatalf("the new attempt is read: %q", p.Log)
	}
	_ = s.FinishRun(ctx, run.ID, RunSucceeded, "")
	steps, err = s.UnarchivedSteps(ctx, time.Now().Add(time.Second), 10)
	if err != nil || len(steps) != 1 || steps[0].StepID != "web:test" || steps[0].Intento != 1 || !strings.HasSuffix(steps[0].Log, "second try passed\n") {
		t.Fatalf("the retry is archived again: %+v, %v", steps, err)
	}
	if ok, err := s.MarkArchived(ctx, steps[0], "runs/shop-reintento/1/web:test.2"); !ok || err != nil {
		t.Fatalf("mark the retry: %v %v", ok, err)
	}
	if p, _ = s.StepLogPartes(ctx, run.ID, "web:test"); p.Ref != "runs/shop-reintento/1/web:test.2" || len(p.Previos) != 1 || p.Log != "" {
		t.Fatalf("both attempts archived: %+v", p)
	}

	// A restart that starts the run over forgets the archived attempts.
	if err := s.RepetirAlDespertar(ctx, run.ID, "slept"); err != nil {
		t.Fatal(err)
	}
	if p, _ = s.StepLogPartes(ctx, run.ID, "web:test"); p.Ref != "" || len(p.Previos) != 0 || p.Log != "" {
		t.Fatalf("after starting over: %+v", p)
	}
}
