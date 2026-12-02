package ruta

import (
	"context"
	"log/slog"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Cerrador closes the cargos nobody handed over (Ruta 267): an agent that
// went away without cargo_entregar held its to-dos for good, and «Lo
// tiene» said so of work nobody did. After store.CargoActivo without a
// call, the cargo closes with store.CerradoSolo as its handover; the agent,
// if it comes back, takes another.
type Cerrador struct {
	Store interface {
		CerrarCargosQuietos(ctx context.Context, idle time.Duration) ([]store.Cargo, error)
	}
	// Every is how often it looks (15 minutes when zero).
	Every time.Duration
	Log   *slog.Logger
}

// Run looks now and every Every until ctx ends.
func (c *Cerrador) Run(ctx context.Context) {
	every := c.Every
	if every <= 0 {
		every = 15 * time.Minute
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		c.Mirar(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Mirar closes the quiet cargos once.
func (c *Cerrador) Mirar(ctx context.Context) {
	closed, err := c.Store.CerrarCargosQuietos(ctx, store.CargoActivo)
	if c.Log == nil {
		return
	}
	if err != nil {
		c.Log.Warn("closing the quiet cargos", "err", err)
		return
	}
	for _, x := range closed {
		c.Log.Info("closed a cargo nobody handed over", "cargo", x.ID, "key", x.KeyName, "purpose", x.Purpose)
	}
}
