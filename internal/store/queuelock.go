package store

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// queueLock is the advisory lock key of the run queue's owner (any number
// no other code uses; "rend" in ASCII).
const queueLock = 0x72656e64

// agentsLock is the advisory lock key of the agents' owner ("agen").
const agentsLock = 0x6167656e

// Latido is how often an owner checks that it still holds its lock.
const Latido = 5 * time.Second

// fallosSeguidos is how many heartbeats in a row may fail with an error
// that leaves the connection up before an owner gives its lock up as lost.
// A connection that is gone is lost at once.
const fallosSeguidos = 3

// paciencia is how many heartbeats long one heartbeat may take (a minute
// at Latido) before the lock is given up. A query that runs out of time
// closes its connection (pgx cancels it that way), and with it goes the
// lock: a heartbeat that waited only one Latido made a database slow for
// five seconds cost the owner its lock, and every run it was doing
// (2026-12-03, runs 2381 and 2403).
const paciencia = 12

// abandono is how many heartbeats long the lock's connection may sit idle
// before Postgres ends it (idle_session_timeout), and with it the lock:
// thirty seconds at Latido. A deleted pod's connection is never closed
// (its network goes away with it), and without this Postgres kept a dead
// owner's session, and its lock, for good: the agents of the next pod
// waited for it and no encargo was estimated (2026-12-03, encargo 132).
// A live owner's heartbeat keeps it from ever being idle that long.
const abandono = 6

// ErrFenced is returned by a write of the queue's owner whose fencing token
// is no longer the current one: another process took the lock since.
var ErrFenced = errors.New("this process no longer owns the run queue: another took its lock")

// Lease is an advisory lock held by this process (encargo 70). Ctx is the
// one to do the owner's work with: it ends when the lock is lost (its
// connection dropped, or a heartbeat found it gone) or released, so the
// work stops; and the queue's writes made with it carry Token, which apply
// only while no other process has taken the lock since (fencing,
// Kleppmann 2016).
type Lease struct {
	Ctx   context.Context
	Token int64
	// Lost is closed with Ctx when the lock was lost rather than released.
	Lost <-chan struct{}
	// Why says how it was lost, once Lost is closed.
	Why error

	cancel context.CancelFunc
	once   sync.Once
	stop   func()
	freeze chan struct{} // closed: the heartbeat stops, as in a frozen or dead process (tests)
}

// Release lets the lock go and ends Ctx.
func (l *Lease) Release() {
	l.once.Do(func() {
		l.cancel()
		l.stop()
	})
}

// LockQueue waits until this process owns the run queue: a Postgres
// advisory lock, held on a connection of its own until it is released or
// lost. Only the owner recovers interrupted runs and works the queue, so a
// second copy of the platform (an overlapping pod, a binary started by
// hand) cannot put back in the queue runs the owner is still doing. Its
// lease's context carries the fencing token: ClaimRunFor, UpdateStep,
// AppendLog, FinishRun and RequeueOrphans made with it change nothing once
// another process holds the lock (ErrFenced). It returns ctx's error if
// ctx ends first.
func (s *Store) LockQueue(ctx context.Context, every time.Duration) (*Lease, error) {
	return s.lock(ctx, queueLock, every, Latido, true)
}

// LockAgents waits until this process is the one running the platform's
// agents (see LockQueue): during an update, the new pod's agents start once
// the old one's stop, so nothing is diagnosed twice. Its lease ends when the
// lock is lost, and the agents with it.
func (s *Store) LockAgents(ctx context.Context, every time.Duration) (*Lease, error) {
	return s.lock(ctx, agentsLock, every, Latido, false)
}

// dueno is the fencing token a context carries: its lock's key and token.
type dueno struct{ key, token int64 }

type duenoKey struct{}

// fenceOf is the lock key and token ctx carries (0, 0 without one: the
// write is not the queue owner's, and is not fenced).
func fenceOf(ctx context.Context) (key, token int64) {
	if d, ok := ctx.Value(duenoKey{}).(dueno); ok {
		return d.key, d.token
	}
	return 0, 0
}

// vigente is a SQL condition true while the fencing token given ($k, $t)
// is the lock's current one, or when there is none (k = 0). Each query adds
// its own placeholders' numbers.
func vigente(k, t string) string {
	return `(` + k + `::bigint = 0 OR COALESCE((SELECT lt.token FROM lock_tokens lt WHERE lt.lock_key = ` + k + `::bigint), 0) = ` + t + `::bigint)`
}

// fenced reports whether ctx's token is no longer the current one.
func (s *Store) fenced(ctx context.Context) bool {
	k, t := fenceOf(ctx)
	if k == 0 {
		return false
	}
	var ok bool
	if err := s.pool.QueryRow(context.WithoutCancel(ctx), `SELECT `+vigente("$1", "$2"), k, t).Scan(&ok); err != nil {
		return false // the write's own error says what happened
	}
	return !ok
}

// lock waits for an advisory lock on a connection of its own (see
// LockQueue), takes its next fencing token, and keeps a heartbeat on it.
func (s *Store) lock(ctx context.Context, key int64, every, latido time.Duration, fence bool) (*Lease, error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	// The connection carries settings of its own: it never goes back to
	// the pool, it is closed.
	soltar := func() {
		_ = conn.Conn().Close(context.Background())
		conn.Release()
	}
	// A dead owner's session ends by itself: idle too long, or its peer
	// gone (TCP keepalives, for one stuck in a query).
	if _, err := conn.Exec(ctx, fmt.Sprintf(`SET idle_session_timeout = %d; SET tcp_keepalives_idle = 10; SET tcp_keepalives_interval = 5; SET tcp_keepalives_count = 3`,
		(abandono*max(latido, every)).Milliseconds())); err != nil {
		soltar()
		return nil, err
	}
	for {
		var ok bool
		if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, key).Scan(&ok); err != nil {
			soltar()
			return nil, err
		}
		if ok {
			break
		}
		select {
		case <-ctx.Done():
			soltar()
			return nil, ctx.Err()
		case <-time.After(every):
		}
	}
	var token int64
	if err := conn.QueryRow(ctx, `INSERT INTO lock_tokens (lock_key, token) VALUES ($1, 1)
		ON CONFLICT (lock_key) DO UPDATE SET token = lock_tokens.token + 1, taken_at = now() RETURNING token`, key).Scan(&token); err != nil {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
		soltar()
		return nil, err
	}
	base := ctx
	if fence {
		base = context.WithValue(ctx, duenoKey{}, dueno{key: key, token: token})
	}
	lctx, cancel := context.WithCancel(base)
	lost := make(chan struct{})
	done := make(chan struct{})
	beat := make(chan struct{})
	l := &Lease{Ctx: lctx, Token: token, Lost: lost, cancel: cancel, freeze: make(chan struct{})}
	var lostOnce sync.Once
	perder := func(why error) {
		// Ctx ends before Lost is closed: whoever wakes on Lost finds the
		// work context already done (it was the other way round, and a
		// reader between the two saw a lost lease whose context went on:
		// TestLockQueueLostAndFenced, run 2746).
		lostOnce.Do(func() { l.Why = why; cancel(); close(lost) })
	}
	go func() { // the heartbeat, on the lock's own connection
		defer close(beat)
		fallos := 0
		t := time.NewTicker(latido)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-l.freeze:
				<-done // a frozen owner (tests): no more heartbeats, nothing released
				return
			case <-t.C:
			}
			empezo := time.Now()
			held, err := heldBy(ctx, conn, key, token, paciencia*latido)
			switch {
			case err == nil && held:
				fallos = 0
			case err == nil:
				perder(errors.New("another process took the lock: its fencing token is newer"))
				return
			case conn.Conn().IsClosed():
				// gone: another may have it already
				perder(fmt.Errorf("its connection closed (the heartbeat took %s): %w", time.Since(empezo).Round(time.Millisecond), err))
				return
			default:
				if fallos++; fallos >= fallosSeguidos {
					perder(fmt.Errorf("%d heartbeats in a row failed: %w", fallos, err))
					return
				}
			}
		}
	}()
	l.stop = func() {
		close(done)
		<-beat
		if !conn.Conn().IsClosed() {
			_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
		}
		soltar()
	}
	return l, nil
}

// heldBy reports whether conn still holds the advisory lock key and token
// is still its current fencing token. A session's advisory lock lasts as
// long as its connection, and nothing else unlocks it on this one, so a
// query that answers on it says the lock is still held; the token says no
// other process took it since. It is a lookup by primary key, with no
// scan of pg_locks to wait on when the database is busy.
func heldBy(ctx context.Context, conn *pgxpool.Conn, key, token int64, within time.Duration) (bool, error) {
	qctx, cancel := context.WithTimeout(ctx, within)
	defer cancel()
	var held bool
	err := conn.QueryRow(qctx, `SELECT COALESCE((SELECT token FROM lock_tokens WHERE lock_key = $1), 0) = $2`, key, token).Scan(&held)
	return held, err
}

// LockToken waits until this process may refresh a forja connection's
// OAuth token (forja "gitlab", "bitbucket" or "forgejo", connection id): a Postgres
// advisory lock on a connection of its own, so two processes never refresh
// the same token at once (the forja replaces the refresh token on each
// use, and the second refresh would fail with the old one). Whoever gets
// it next reads the kept token again before refreshing. release lets it
// go; it returns ctx's error if ctx ends first.
func (s *Store) LockToken(ctx context.Context, forja string, id int64) (release func(), err error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('forja-token:' || $1), $2::int)`, forja, id); err != nil {
		conn.Release()
		return nil, err
	}
	return func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(hashtext('forja-token:' || $1), $2::int)`, forja, id)
		conn.Release()
	}, nil
}
