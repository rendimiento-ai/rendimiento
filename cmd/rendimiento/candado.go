package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// conCandado does work while this process holds a lock (the run queue's,
// the agents'), with the lock's context (encargo 70). If the lock is lost
// (its connection dropped, a heartbeat found it gone), the work's context
// ends; once the work returns, it waits for the lock again, unless ctx
// ended.
func conCandado(ctx context.Context, log *slog.Logger, what string, lock func(context.Context, time.Duration) (*store.Lease, error), work func(context.Context)) {
	for {
		lease, err := lock(ctx, 5*time.Second)
		if err != nil {
			if ctx.Err() == nil {
				log.Error("could not take the lock", "of", what, "err", err)
				select {
				case <-ctx.Done():
				case <-time.After(5 * time.Second):
					continue
				}
			}
			return // ctx ended while waiting
		}
		log.Info("holding the lock", "of", what, "token", lease.Token)
		work(lease.Ctx)
		lost := false
		select {
		case <-lease.Lost:
			lost = true
		default:
		}
		lease.Release()
		if ctx.Err() != nil {
			return
		}
		if lost {
			log.Error("lost the lock: its work stopped, and this process waits for it again", "of", what, "why", lease.Why)
		}
	}
}
