package store

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/velocidad"
)

// velocidadDias is how long the measurements are kept.
const velocidadDias = 90

// Medicion is one path's time in a copy: pull request Pull's, or the default
// branch's (0). With no Path the measurement could not be made, and Error
// says why.
type Medicion struct {
	velocidad.Medida
	Pull  int
	RunID int64
	SHA   string
	At    time.Time
}

// SaveVelocidad keeps what was measured of run's copy, or, with none, why it
// could not be. A pull request's copy measured again for the same run
// replaces what it said; the default branch's add up, since how they differ
// is what is asked of them (but not the tries that made no copy, run 0).
func (s *Store) SaveVelocidad(ctx context.Context, appID int64, pull int, runID int64, sha string, medidas []velocidad.Medida, why string) error {
	if len(medidas) == 0 {
		medidas = []velocidad.Medida{{Error: why}}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once committed
	if _, err := tx.Exec(ctx, `DELETE FROM velocidad WHERE app_id = $1 AND (at < now() - make_interval(days => $4) OR (pull = $2 AND run_id = $3 AND ($2 <> 0 OR $3 = 0)))`,
		appID, pull, runID, velocidadDias); err != nil {
		return err
	}
	for _, m := range medidas {
		if _, err := tx.Exec(ctx, `INSERT INTO velocidad (app_id, pull, run_id, sha, path, p50, p95, errors, samples, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, appID, pull, runID, sha, m.Path, m.P50, m.P95, m.Errors, m.Samples, m.Error); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

const velocidadCols = `path, p50, p95, errors, samples, note, pull, run_id, sha, at`

func (s *Store) mediciones(ctx context.Context, query string, args ...any) ([]Medicion, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Medicion
	for rows.Next() {
		var m Medicion
		if err := rows.Scan(&m.Path, &m.P50, &m.P95, &m.Errors, &m.Samples, &m.Error, &m.Pull, &m.RunID, &m.SHA, &m.At); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// VelocidadDe is what was measured of pull request pull's copy when it ran
// run, in the order of the app's paths.
func (s *Store) VelocidadDe(ctx context.Context, appID int64, pull int, runID int64) ([]Medicion, error) {
	return s.mediciones(ctx, `SELECT `+velocidadCols+` FROM velocidad WHERE app_id = $1 AND pull = $2 AND run_id = $3 ORDER BY id`, appID, pull, runID)
}

// VelocidadPrincipal are the default branch's measurements since a time, the
// newest first.
func (s *Store) VelocidadPrincipal(ctx context.Context, appID int64, since time.Time) ([]Medicion, error) {
	return s.mediciones(ctx, `SELECT `+velocidadCols+` FROM velocidad WHERE app_id = $1 AND pull = 0 AND at >= $2 ORDER BY id DESC LIMIT 1000`, appID, since)
}
