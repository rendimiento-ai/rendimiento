package platform

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/events"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// WakeTopic carries «a run was queued» to the other processes: the API's
// process queues a push, the worker's takes it at once.
const WakeTopic = "despertar"

// respaldo is how long an idle worker waits without being woken before it
// looks at the queue anyway: a wake lost (Postgres restarted between the
// NOTIFY and the LISTEN, an older version that does not send it) waits at
// most this.
const respaldo = 30 * time.Second

// timbreCh is the bell the idle workers of this process wait on. It holds
// one ring: a ring while nobody waits is kept, so a run queued between a
// worker's claim and its wait is not missed.
func (p *Platform) timbreCh() chan struct{} {
	p.timbreOnce.Do(func() { p.timbre = make(chan struct{}, 1) })
	return p.timbre
}

// tocar wakes one idle worker of this process (it wakes the next when it
// takes a run, so a queue of several is taken by as many).
func (p *Platform) tocar() {
	select {
	case p.timbreCh() <- struct{}{}:
	default: // already rung
	}
}

// despertar says a run was queued: to this process's workers, and through
// the hub's bridge (Postgres NOTIFY) to the other processes'.
func (p *Platform) despertar() {
	p.tocar()
	if p.Hub != nil {
		p.Hub.Relay(WakeTopic, events.Event{Type: "wake"})
	}
}

// escucharTimbre rings this process's bell when another process queues a
// run, until the returned stop is called.
func (p *Platform) escucharTimbre() (stop func()) {
	wakes, stop := p.Hub.Subscribe(WakeTopic)
	go func() {
		for range wakes {
			p.tocar()
		}
	}()
	return stop
}

// esperarTimbre waits for a ring, the backup poll, or ctx to end.
func (p *Platform) esperarTimbre(ctx context.Context) {
	t := time.NewTimer(respaldo)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-p.timbreCh():
	case <-t.C:
	}
}

// claimRun takes the next run the busy ones allow (reclamar, in tests: a
// fake that counts the queries).
func (p *Platform) claimRun(ctx context.Context, b store.Busy) (*store.Run, error) {
	if p.reclamar != nil {
		return p.reclamar(ctx, b)
	}
	return p.Store.ClaimRunFor(ctx, b)
}
