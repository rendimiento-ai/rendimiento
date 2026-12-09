package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/paquetes"
)

// ---- Pins without a retention (encargo 143, Renovate 4) ----
//
// A branch's run keeps the versions it pins or lowers in the app's
// manifests and lockfiles when no retention says why: its page asks «Why
// is this version pinned?».

// GuardarFijadas keeps a run's pins without a retention (none: it keeps
// nothing, and forgets earlier ones).
func (s *Store) GuardarFijadas(ctx context.Context, runID int64, fijadas []paquetes.Cambio) error {
	if len(fijadas) == 0 {
		_, err := s.pool.Exec(ctx, `DELETE FROM run_fijadas WHERE run_id = $1`, runID)
		return err
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO run_fijadas (run_id, fijadas) VALUES ($1, $2)
		ON CONFLICT (run_id) DO UPDATE SET fijadas = EXCLUDED.fijadas, created_at = now()`, runID, fijadas)
	return err
}

// FijadasDe are a run's pins without a retention (none: an empty list).
func (s *Store) FijadasDe(ctx context.Context, runID int64) ([]paquetes.Cambio, error) {
	var out []paquetes.Cambio
	err := s.pool.QueryRow(ctx, `SELECT fijadas FROM run_fijadas WHERE run_id = $1`, runID).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return []paquetes.Cambio{}, nil
	}
	if out == nil {
		out = []paquetes.Cambio{}
	}
	return out, err
}
