package store

import (
	"context"
	"time"
)

// ---- the line for an app's live copies (Ruta 409) ----

// CopiaDormida records that pull request pull's copy sleeps from now: its
// pods stopped, its data kept. One the store had no row of gets one, with
// the run it runs.
func (s *Store) CopiaDormida(ctx context.Context, appID int64, pull int, runID int64, branch string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO copias (app_id, pull, run_id, branch, dormida_at) VALUES ($1, $2, $3, $4, now())
		ON CONFLICT (app_id, pull, seco_run) WHERE gone_at IS NULL DO UPDATE SET dormida_at = now()`, appID, pull, runID, branch)
	return err
}

// CopiaDespierta records that a sleeping copy is awake again.
func (s *Store) CopiaDespierta(ctx context.Context, appID int64, pull int) error {
	_, err := s.pool.Exec(ctx, `UPDATE copias SET dormida_at = NULL, despierta_at = now()
		WHERE app_id = $1 AND pull = $2 AND seco_run = 0 AND gone_at IS NULL`, appID, pull)
	return err
}

// CopiasDormidas are the copies that sleep, of every app (its name and the
// pull request), with since when.
func (s *Store) CopiasDormidas(ctx context.Context) (map[string]map[int]time.Time, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.name, c.pull, c.dormida_at FROM copias c JOIN apps a ON a.id = c.app_id
		WHERE c.gone_at IS NULL AND c.seco_run = 0 AND c.dormida_at IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[int]time.Time{}
	for rows.Next() {
		var app string
		var pull int
		var at time.Time
		if err := rows.Scan(&app, &pull, &at); err != nil {
			return nil, err
		}
		if out[app] == nil {
			out[app] = map[int]time.Time{}
		}
		out[app][pull] = at
	}
	return out, rows.Err()
}

// SeExplora says whether pull request pull's copy is being explored, or
// waits to be.
func (s *Store) SeExplora(ctx context.Context, appID int64, pull int) (bool, error) {
	var si bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM exploraciones
		WHERE app_id = $1 AND pull = $2 AND estado IN ('cola', 'explorando'))`, appID, pull).Scan(&si)
	return si, err
}
