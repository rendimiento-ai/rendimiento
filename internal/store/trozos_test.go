package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// oldAppendLog is what AppendLog did before chunks: rewrite the whole log.
func oldAppendLog(ctx context.Context, s *Store, runID int64, stepID, chunk string) error {
	_, err := s.pool.Exec(ctx, `UPDATE steps SET log = right(log || $3, $4) WHERE run_id = $1 AND step_id = $2`, runID, stepID, chunk, maxLog)
	return err
}

// walSince is how many bytes of WAL the cluster wrote since lsn.
func walSince(ctx context.Context, t *testing.T, s *Store, lsn string) int64 {
	t.Helper()
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT pg_wal_lsn_diff(pg_current_wal_lsn(), $1::pg_lsn)::bigint`, lsn).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func walNow(ctx context.Context, t *testing.T, s *Store) string {
	t.Helper()
	var lsn string
	if err := s.pool.QueryRow(ctx, `SELECT pg_current_wal_lsn()::text`).Scan(&lsn); err != nil {
		t.Fatal(err)
	}
	return lsn
}

// More than a MiB of output in the recorder's 16 KiB flushes: the log read
// is the same tail the column kept, the cap counted in bytes, the chunks
// stay few, and the WAL written is a fraction of rewriting the log.
func TestLogChunks(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "trozos", Repo: "o/trozos", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	_ = s.CreateApp(ctx, app)
	run := &Run{AppID: app.ID, SHA: "a", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, []pipeline.Step{
		{ID: "nuevo", Service: "web", Kind: pipeline.KindBuild},
		{ID: "viejo", Service: "web", Kind: pipeline.KindBuild},
		{ID: "acentos", Service: "web", Kind: pipeline.KindBuild},
	}); err != nil {
		t.Fatal(err)
	}

	// Random hex lines: Postgres cannot compress them, as it cannot most
	// real build output, so the old way's TOAST rewrite is measured whole.
	var all strings.Builder
	var chunks []string
	// The WAL is the whole server's: other packages' tests write to it at
	// the same time and land in either measure. So up to three rounds are
	// measured and the least of each kept, which is what this test wrote.
	const measured, rounds = 8, 3
	for all.Len() < maxLog+rounds*measured<<14 {
		var c strings.Builder
		for c.Len() < 16<<10 {
			b := make([]byte, 40)
			_, _ = rand.Read(b)
			c.WriteString(hex.EncodeToString(b) + "\n")
		}
		chunks = append(chunks, c.String())
		all.WriteString(c.String())
	}

	// Both logs are first filled to the cap, the old way in one UPDATE
	// (rewriting it once per flush made this test two minutes long on
	// CI's Postgres); then the last flushes are measured, each one as a
	// step with a full log pays it.
	full := len(chunks) - rounds*measured
	if _, err := s.pool.Exec(ctx, `UPDATE steps SET log = right($3, $4) WHERE run_id = $1 AND step_id = $2`,
		run.ID, "viejo", strings.Join(chunks[:full], ""), maxLog); err != nil {
		t.Fatal(err)
	}
	var sent strings.Builder // what both logs were given
	for _, c := range chunks[:full] {
		if err := s.AppendLog(ctx, run.ID, "nuevo", c); err != nil {
			t.Fatal(err)
		}
		sent.WriteString(c)
	}
	var oldWAL, newWAL int64
	for r := 0; r < rounds; r++ {
		these := chunks[full+r*measured : full+(r+1)*measured]
		before := walNow(ctx, t, s)
		for _, c := range these {
			if err := oldAppendLog(ctx, s, run.ID, "viejo", c); err != nil {
				t.Fatal(err)
			}
		}
		o := walSince(ctx, t, s, before)
		before = walNow(ctx, t, s)
		for _, c := range these {
			if err := s.AppendLog(ctx, run.ID, "nuevo", c); err != nil {
				t.Fatal(err)
			}
			sent.WriteString(c)
		}
		n := walSince(ctx, t, s, before)
		if r == 0 || o < oldWAL {
			oldWAL = o
		}
		if r == 0 || n < newWAL {
			newWAL = n
		}
		if newWAL*4 <= oldWAL {
			break
		}
	}
	t.Logf("WAL for %d flushes of 16 KiB to a full log, the least of up to %d rounds: %d bytes rewriting steps.log, %d bytes in chunks (%.1f×)",
		measured, rounds, oldWAL, newWAL, float64(oldWAL)/float64(newWAL))
	if newWAL*4 > oldWAL {
		t.Errorf("chunks wrote %d bytes of WAL, rewriting %d: expected far less", newWAL, oldWAL)
	}

	got, _, err := s.StepLog(ctx, run.ID, "nuevo")
	if err != nil {
		t.Fatal(err)
	}
	var old string
	_ = s.pool.QueryRow(ctx, `SELECT log FROM steps WHERE run_id = $1 AND step_id = 'viejo'`, run.ID).Scan(&old)
	if len(got) != maxLog || got != old || !strings.HasSuffix(sent.String(), got) {
		t.Fatalf("log in chunks: %d bytes, same as the column's %v", len(got), got == old)
	}
	var n, stored int
	_ = s.pool.QueryRow(ctx, `SELECT count(*), sum(octet_length(chunk)) FROM step_log_chunks WHERE run_id = $1 AND step_id = 'nuevo'`, run.ID).Scan(&n, &stored)
	if stored < maxLog || stored > maxLog+16<<10+100 || n > maxLog/(16<<10)+2 {
		t.Fatalf("%d chunks kept, %d bytes: the oldest are not dropped", n, stored)
	}

	// Multi-byte output: the cap counts bytes (right() counted characters,
	// keeping up to 4 MiB), and the log starts at a whole character.
	line := strings.Repeat("compilación ✓ ñandú 🚀 ", 40) + "\n"
	var acc strings.Builder
	for acc.Len() < maxLog+maxLog/2 {
		var c strings.Builder
		for c.Len() < 16<<10 {
			c.WriteString(line)
		}
		// Cut a character in two, as the recorder's 16 KiB cut can.
		cs := c.String() + "🚀"
		cut := len(cs) - 2
		for _, part := range []string{cs[:cut], cs[cut:]} {
			if err := s.AppendLog(ctx, run.ID, "acentos", part); err != nil {
				t.Fatal(err)
			}
		}
		acc.WriteString(cs)
	}
	got, _, _ = s.StepLog(ctx, run.ID, "acentos")
	if len(got) > maxLog || len(got) < maxLog-utf8.UTFMax || !utf8.ValidString(got) || !strings.HasSuffix(acc.String(), got) {
		t.Fatalf("multi-byte log: %d bytes, valid %v, a tail %v", len(got), utf8.ValidString(got), strings.HasSuffix(acc.String(), got))
	}

	// A step that does not exist is left alone.
	if err := s.AppendLog(ctx, run.ID, "nadie", "x"); err != nil {
		t.Fatalf("append to a missing step: %v", err)
	}
}

// Running again what failed keeps the earlier attempt's log under a line
// saying so, in chunks too; a restart and sleep start the log over.
func TestLogChunksRetryAndRequeue(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	app := &App{Name: "trozos-otra-vez", Repo: "o/trozos-otra-vez", Spec: spec.Spec{Services: []spec.Service{{Name: "web"}}}}
	_ = s.CreateApp(ctx, app)
	run := &Run{AppID: app.ID, SHA: "a", Branch: "main", Event: "push"}
	if err := s.CreateRun(ctx, run, []pipeline.Step{{ID: "web:build", Service: "web", Kind: pipeline.KindBuild}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimRun(ctx, nil); err != nil {
		t.Fatal(err)
	}
	_ = s.UpdateStep(ctx, run.ID, "web:build", pipeline.StepResult{Status: pipeline.StatusFailed})
	_ = s.AppendLog(ctx, run.ID, "web:build", "first try\n")
	_ = s.FinishRun(ctx, run.ID, RunFailed, "")
	if _, err := s.RetryRun(ctx, run.ID, 3); err != nil {
		t.Fatal(err)
	}
	_ = s.AppendLog(ctx, run.ID, "web:build", "second try\n")
	if log, _, _ := s.StepLog(ctx, run.ID, "web:build"); !strings.HasPrefix(log, "first try\n\n=== retry 1") || !strings.HasSuffix(log, "===\nsecond try\n") {
		t.Fatalf("after a retry: %q", log)
	}
	if err := s.RepetirAlDespertar(ctx, run.ID, "slept"); err != nil {
		t.Fatal(err)
	}
	if log, _, _ := s.StepLog(ctx, run.ID, "web:build"); log != "" {
		t.Fatalf("after sleep the log starts over: %q", log)
	}
}
