package restoredrill

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

type Runner struct {
	Store   *store.Store
	Restore *Restorer
	Targets []Target
	Log     *slog.Logger
	Notify  func(ctx context.Context, request store.RestoreDrillRequest, target Target, outcome string)
}

func (r *Runner) targetID(ctx context.Context, t Target) (*int64, error) {
	if t.App == "" {
		return nil, nil
	}
	a, err := r.Store.GetApp(ctx, t.App)
	if err != nil {
		return nil, err
	}
	return &a.ID, nil
}

func (r *Runner) Queue(ctx context.Context, name, login string) (int64, error) {
	for _, t := range r.Targets {
		if t.App == name {
			id, err := r.targetID(ctx, t)
			if err != nil {
				return 0, err
			}
			return r.Store.QueueRestoreDrill(ctx, id, login)
		}
	}
	return 0, store.ErrNotFound
}

// Run is called by the elected control process. The per-attempt deadline and
// cleanup together are shorter than the lease.
func (r *Runner) Run(ctx context.Context) {
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	month := ""
	for ctx.Err() == nil {
		now := time.Now().UTC().Format("2006-01")
		if month != now && r.schedule(ctx, now) {
			month = now
		}
		if err := r.work(ctx); err != nil && !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			r.Log.Warn("restore drill request", "err", err)
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

func (r *Runner) schedule(ctx context.Context, month string) bool {
	all := true
	for _, t := range r.Targets {
		if !t.Monthly {
			continue
		}
		id, err := r.targetID(ctx, t)
		if err == nil {
			err = r.Store.QueueMonthlyRestoreDrill(ctx, id, month)
		}
		if err != nil {
			all = false
			r.Log.Warn("queue monthly restore verification", "app", t.App, "err", err)
		}
	}
	return all
}

func (r *Runner) work(ctx context.Context) error {
	req, err := r.Store.ClaimRestoreDrill(ctx, 20*time.Minute)
	if err != nil {
		return err
	}
	name := ""
	if req.AppID != nil {
		app, err := r.Store.GetAppByID(ctx, *req.AppID)
		if err != nil {
			return err
		}
		name = app.Name
	}
	var t Target
	found := false
	for _, target := range r.Targets {
		if target.App == name {
			t, found = target, true
			break
		}
	}
	backup, result := "", "backup_unavailable"
	if found {
		backup, result = r.Restore.Run(ctx, "rendimiento-restore-"+strconv.FormatInt(req.ID, 10), t)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := r.Store.FinishRestoreDrill(ctx, req, backup, result); err != nil {
		return fmt.Errorf("finish restore drill %d: %w", req.ID, err)
	}
	if result != "verified" && r.Notify != nil {
		r.Notify(ctx, req, t, result)
	}
	return nil
}
