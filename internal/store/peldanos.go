package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// MarcarPeldano records the rung a run reached and the rung each of its
// steps runs from (decision 306), as the run starts.
func (s *Store) MarcarPeldano(ctx context.Context, runID int64, peldano int, desde map[string]int) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE runs SET peldano = $2 WHERE id = $1`, runID, peldano); err != nil {
			return err
		}
		for id, d := range desde {
			if _, err := tx.Exec(ctx, `UPDATE steps SET desde = $3 WHERE run_id = $1 AND step_id = $2 AND desde <> $3`, runID, id, d); err != nil {
				return err
			}
		}
		return nil
	})
}

// SubirRun puts a run that passed with steps waiting back in the queue at a
// higher rung: its waiting steps go back to pending, and what passed stays
// (execute keeps it, as for a retry). It reports whether the run went back;
// a run that failed, is still going, has nothing waiting or already stands
// at that rung is left as it is.
func (s *Store) SubirRun(ctx context.Context, runID int64, peldano int, message string) (bool, error) {
	subio := false
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE runs SET status = 'queued', peldano = $2, message = $3, started_at = NULL, finished_at = NULL
			WHERE id = $1 AND status = 'succeeded' AND peldano < $2
				AND EXISTS (SELECT 1 FROM steps WHERE run_id = $1 AND status = 'waiting' AND desde <= $2)`, runID, peldano, message)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		subio = true
		_, err = tx.Exec(ctx, `UPDATE steps SET status = 'pending', message = '', started_at = NULL, finished_at = NULL
			WHERE run_id = $1 AND status = 'waiting'`, runID)
		return err
	})
	return subio, err
}
