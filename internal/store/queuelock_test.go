package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

func TestLockQueueHasOneOwner(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	first, err := s.LockQueue(ctx, 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	// A second process waits while the first owns the queue.
	wait, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	if _, err := s.LockQueue(wait, 50*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second owner: err = %v, want to wait until the deadline", err)
	}
	// It gets the queue once the first lets go, with the next token; the
	// first one's work context ends, and it was released, not lost.
	first.Release()
	if first.Ctx.Err() == nil {
		t.Fatal("the released lease's context goes on")
	}
	select {
	case <-first.Lost:
		t.Fatal("a released lease counts as lost")
	default:
	}
	got := make(chan *Lease, 1)
	go func() {
		l, err := s.LockQueue(ctx, 50*time.Millisecond)
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	select {
	case l := <-got:
		if l == nil {
			return
		}
		defer l.Release()
		if l.Token != first.Token+1 {
			t.Fatalf("token %d after %d", l.Token, first.Token)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the queue was not handed over after release")
	}
}

// The owner whose connection is cut (as when it drops during an update)
// learns within a heartbeat: its work context ends and it counts as lost.
// Another process takes the lock with a newer token, and the old owner's
// writes to runs and steps change nothing (encargo 70).
func TestLockQueueLostAndFenced(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Test: &spec.Test{Image: "node:20", Command: "npm test"}}}}
	sp.Default()
	app := &App{Name: "candado", Repo: "p0dxD/candado", DefaultBranch: "main", Spec: sp}
	if err := s.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	steps := pipeline.Plan("candado", "reg", sp)
	run := &Run{AppID: app.ID, SHA: "abc", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, steps); err != nil {
		t.Fatal(err)
	}
	otra := &Run{AppID: app.ID, SHA: "def", Branch: "otra", Event: "push"}
	if err := s.CreateRun(ctx, otra, steps); err != nil {
		t.Fatal(err)
	}

	const latido = 200 * time.Millisecond
	viejo, err := s.lock(ctx, queueLock, 50*time.Millisecond, latido, true)
	if err != nil {
		t.Fatal(err)
	}
	defer viejo.Release()
	claimed, err := s.ClaimRun(viejo.Ctx, nil)
	if err != nil || claimed.ID != run.ID {
		t.Fatalf("claimed %v %v", claimed, err)
	}
	step := steps[0].ID

	// Its connection is cut.
	var pid int
	if err := s.pool.QueryRow(ctx, `SELECT pid FROM pg_locks WHERE locktype = 'advisory' AND objid::bigint = $1 AND granted
		AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, int64(queueLock)).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `SELECT pg_terminate_backend($1)`, pid); err != nil {
		t.Fatal(err)
	}
	select {
	case <-viejo.Lost:
	case <-time.After(2 * latido):
		t.Fatal("the owner did not learn it lost its lock")
	}
	if viejo.Ctx.Err() == nil {
		t.Fatal("the lost lease's context goes on")
	}
	if viejo.Why == nil {
		t.Fatal("a lost lease says why")
	}

	// Another process takes it, with a newer token.
	nuevo, err := s.lock(ctx, queueLock, 50*time.Millisecond, latido, true)
	if err != nil {
		t.Fatal(err)
	}
	defer nuevo.Release()
	if nuevo.Token <= viejo.Token {
		t.Fatalf("token %d after %d", nuevo.Token, viejo.Token)
	}

	// The old owner's writes, even made past its context's end (as the
	// platform's last word on a run is), change nothing.
	tarde := context.WithoutCancel(viejo.Ctx)
	if err := s.UpdateStep(tarde, run.ID, step, pipeline.StepResult{Status: pipeline.StatusSucceeded}); !errors.Is(err, ErrFenced) {
		t.Fatalf("old owner's step update: %v", err)
	}
	if err := s.AppendLog(tarde, run.ID, step, "del viejo"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishRun(tarde, run.ID, RunSucceeded, ""); !errors.Is(err, ErrFenced) {
		t.Fatalf("old owner's finish: %v", err)
	}
	if _, err := s.ClaimRun(tarde, []int64{}); !errors.Is(err, ErrFenced) {
		t.Fatalf("old owner's claim: %v", err)
	}
	if _, _, err := s.RequeueOrphans(tarde); !errors.Is(err, ErrFenced) {
		t.Fatalf("old owner's requeue: %v", err)
	}
	got, err := s.GetRun(ctx, run.ID)
	if err != nil || got.Status != RunRunning {
		t.Fatalf("run after the old owner's writes: %+v %v", got, err)
	}
	if log, _, err := s.StepLog(ctx, run.ID, step); err != nil || log != "" {
		t.Fatalf("log after the old owner's write: %q %v", log, err)
	}
	var otraStatus string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM runs WHERE id = $1`, otra.ID).Scan(&otraStatus); err != nil || otraStatus != RunQueued {
		t.Fatalf("the other run: %s %v", otraStatus, err)
	}

	// The new owner's go through; and writes with no token (a person's
	// cancel, the API) are never fenced.
	if requeued, _, err := s.RequeueOrphans(nuevo.Ctx); err != nil || requeued != 1 {
		t.Fatalf("new owner's requeue: %d %v", requeued, err)
	}
	c, err := s.ClaimRun(nuevo.Ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateStep(nuevo.Ctx, c.ID, step, pipeline.StepResult{Status: pipeline.StatusRunning}); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishRun(ctx, c.ID, RunCancelled, "cancelled"); err != nil {
		t.Fatal(err)
	}
}

// A database slow for longer than a heartbeat does not cost the owner its
// lock: the heartbeat waits for its answer (2026-12-03, a heartbeat that
// ran out of time closed its connection, and the worker lost the queue and
// the runs it was doing).
func TestLockQueueSlowHeartbeat(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	const latido = 100 * time.Millisecond
	l, err := s.lock(ctx, queueLock, 50*time.Millisecond, latido, true)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Release()

	// The heartbeat's table is held for five heartbeats.
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `LOCK TABLE lock_tokens IN ACCESS EXCLUSIVE MODE`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * latido)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * latido)
	select {
	case <-l.Lost:
		t.Fatalf("lost the lock to a slow heartbeat: %v", l.Why)
	default:
	}
	if l.Ctx.Err() != nil {
		t.Fatal("the lease's context ended")
	}
}

// An owner that stops without letting its lock go (a deleted pod: its
// connection is never closed) loses it within abandono heartbeats, and
// another process takes it; while it lived, its heartbeat kept it
// (2026-12-03: the agents waited 75 minutes on a dead pod's lock).
func TestLockAbandoned(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	const latido = 100 * time.Millisecond
	viejo, err := s.lock(ctx, agentsLock, 50*time.Millisecond, latido, false)
	if err != nil {
		t.Fatal(err)
	}
	// Alive for longer than abandono heartbeats: still its.
	time.Sleep(2 * abandono * latido)
	select {
	case <-viejo.Lost:
		t.Fatalf("a live owner lost its lock: %v", viejo.Why)
	default:
	}
	close(viejo.freeze) // it freezes: no more heartbeats, nothing released
	wctx, cancel := context.WithTimeout(ctx, 5*abandono*latido)
	defer cancel()
	start := time.Now()
	nuevo, err := s.lock(wctx, agentsLock, 50*time.Millisecond, latido, false)
	if err != nil {
		t.Fatalf("the abandoned lock was not freed: %v", err)
	}
	defer nuevo.Release()
	if took := time.Since(start); took > 3*abandono*latido {
		t.Fatalf("took %s", took)
	}
	viejo.Release() // its connection is gone already: releasing does not hang
}
