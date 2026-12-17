package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Pasos a pedido (encargo 173): a waiting step that someone asks for runs
// now, in the same run, on the same commit; and a branch can be climbed to
// «Lista para integrar» by a person who can merge it, or an agent with
// permission, without an approval.

var (
	// ErrPedidoCorriendo: the run is still queued or going.
	ErrPedidoCorriendo = errors.New("the run is still going")
	// ErrPedidoNoPaso: the run failed or was cancelled.
	ErrPedidoNoPaso = errors.New("the run did not pass")
	// ErrPedidoPrincipal: a run of the default branch, which deploys.
	ErrPedidoPrincipal = errors.New("a run of the default branch")
	// ErrPasoNoEspera: one of the steps is not waiting.
	ErrPasoNoEspera = errors.New("the step is not waiting")
)

// PedirPasos puts a run that passed back in the queue to run ids now:
// waiting steps (for a rung, or on request) that go back to pending with
// who asked (por). What passed stays, and the other waiting steps keep
// waiting. Only a branch's run that passed: one still going, one that
// failed (retry it) and one of the default branch (it deploys) are left
// as they are.
func (s *Store) PedirPasos(ctx context.Context, runID int64, ids []string, por, message string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var status string
		var deploy bool
		err := tx.QueryRow(ctx, `SELECT status, deploy FROM runs WHERE id = $1 FOR UPDATE`, runID).Scan(&status, &deploy)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case deploy:
			return ErrPedidoPrincipal
		case status == RunQueued || status == RunRunning:
			return ErrPedidoCorriendo
		case status != RunSucceeded:
			return ErrPedidoNoPaso
		}
		for _, id := range ids {
			tag, err := tx.Exec(ctx, `UPDATE steps SET status = 'pending', pedido_por = $3, message = '', started_at = NULL, finished_at = NULL
				WHERE run_id = $1 AND step_id = $2 AND status = 'waiting'`, runID, id, por)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrPasoNoEspera
			}
		}
		_, err = tx.Exec(ctx, `UPDATE runs SET status = 'queued', message = $2, started_at = NULL, finished_at = NULL WHERE id = $1`, runID, message)
		return err
	})
}

// ListaRun marks a branch's run as climbed to «Lista para integrar» by por
// (encargo 173): it then stands on rung 3 without an approval. It reports
// whether it changed; a run of the default branch, or one already marked,
// is left as it is.
func (s *Store) ListaRun(ctx context.Context, runID int64, por string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE runs SET lista_por = $2 WHERE id = $1 AND NOT deploy AND lista_por = ''`, runID, por)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
