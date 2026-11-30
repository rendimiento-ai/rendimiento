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
