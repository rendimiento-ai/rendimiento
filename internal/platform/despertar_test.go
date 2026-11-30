package platform

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// colaFalsa is a queue that counts its claims and never hands a run out:
// a queued run is seen (the claim that would take it) and then taken by
// «another process», so nothing is executed.
type colaFalsa struct {
	mu      sync.Mutex
	claims  int
	queued  bool
	queueAt time.Time
	seen    chan time.Duration
}

func (c *colaFalsa) claim(ctx context.Context, b store.Busy) (*store.Run, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.claims++
	if c.queued {
		c.queued = false
		c.seen <- time.Since(c.queueAt)
	}
	return nil, store.ErrNotFound
}

func (c *colaFalsa) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.claims
}

func (c *colaFalsa) queue() {
	c.mu.Lock()
	c.queued, c.queueAt = true, time.Now()
	c.mu.Unlock()
}

// Idle workers do not ask the queue every 2 seconds: they wait for a ring
// (a run queued here, or in another process through the hub's bridge),
// and the run is looked for at once.
func TestWorkersWaitForTheBell(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cola := &colaFalsa{seen: make(chan time.Duration, 1)}
	p := &Platform{Hub: events.NewHub(), Workers: MaxWorkers, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	p.reclamar = cola.claim
	var relayed []string
	var relayMu sync.Mutex
	p.Hub.SetRelay(func(topic string, e events.Event) {
		relayMu.Lock()
		relayed = append(relayed, topic)
		relayMu.Unlock()
	})
	defer p.escucharTimbre()()
	for range MaxWorkers {
		go p.work(ctx)
	}

	// Idle: each worker looks once when it starts, then waits. Polling every
	// 2 s, 8 workers would have asked 16 times more by now.
	time.Sleep(2500 * time.Millisecond)
	idle := cola.count()
	if idle > MaxWorkers {
		t.Fatalf("idle workers asked the queue %d times in 2.5 s", idle)
	}

	took := func(what string) {
		t.Helper()
		select {
		case d := <-cola.seen:
			if d > time.Second {
				t.Fatalf("%s: the run was looked for after %s", what, d)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: nobody looked for the run", what)
		}
	}
	// A run queued in this process: its workers look at once, and the other
	// processes are told.
	cola.queue()
	p.despertar()
	took("queued here")
	relayMu.Lock()
	if len(relayed) != 1 || relayed[0] != WakeTopic {
		t.Fatalf("told the other processes %v", relayed)
	}
	relayMu.Unlock()

	// A run queued by another process: its ring arrives through the bridge.
	cola.queue()
	p.Hub.Deliver(WakeTopic, events.Event{Type: "wake"})
	took("queued elsewhere")

	// A ring wakes one worker, not all eight.
	time.Sleep(200 * time.Millisecond)
	if n := cola.count() - idle; n > 4 {
		t.Fatalf("two rings made %d claims", n)
	}
}
