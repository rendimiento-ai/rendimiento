package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRestoreDrillQueue(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "restore-queue", Repo: "example/restore-queue", DefaultBranch: "main"}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	first, err := s.QueueRestoreDrill(ctx, nil, "operator")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.QueueRestoreDrill(ctx, nil, "another-operator"); !errors.Is(err, ErrRestoreDrillActive) {
		t.Fatalf("duplicate: %v", err)
	}
	second, err := s.QueueRestoreDrill(ctx, &app.ID, "operator")
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.ClaimRestoreDrill(ctx, time.Minute)
	if err != nil || r.ID != first || r.AppID != nil || r.Generation != 1 {
		t.Fatalf("first claim: %+v, %v", r, err)
	}
	next, err := s.ClaimRestoreDrill(ctx, time.Minute)
	if err != nil || next.ID != second || next.AppID == nil || *next.AppID != app.ID {
		t.Fatalf("second claim: %+v, %v", next, err)
	}
	if _, err := s.ClaimRestoreDrill(ctx, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("worker found a second copy of a leased request: %v", err)
	}
	if _, err := s.pool.Exec(ctx, "UPDATE backup_restore_requests SET lease_until = now() - interval '1 second' WHERE id = $1", first); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := s.ClaimRestoreDrill(ctx, time.Minute)
	if err != nil || reclaimed.ID != first || reclaimed.Generation != 2 {
		t.Fatalf("reclaimed request: %+v, %v", reclaimed, err)
	}
	if err := s.FinishRestoreDrill(ctx, r, "backup", "verified"); !errors.Is(err, ErrRestoreDrillLeaseLost) {
		t.Fatalf("stale worker completed the request: %v", err)
	}
	if err := s.FinishRestoreDrill(ctx, reclaimed, "", "backup_unavailable"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.QueueRestoreDrill(ctx, nil, "operator"); err != nil {
		t.Fatalf("queue after completion: %v", err)
	}
	rows, err := s.RestoreDrillStatuses(ctx)
	if err != nil || len(rows) != 1 || rows[0].LastAttempt.Result != "backup_unavailable" {
		t.Fatalf("history: %+v, %v", rows, err)
	}
}
