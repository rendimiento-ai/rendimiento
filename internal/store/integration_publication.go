package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

const IntegrationPublicationEvent = "integration-publication"

var ErrIntegrationNotPublishable = errors.New("integration candidate is not approved and current")

// PublishIntegration locks the queue entry and writes its deploy and outcome
// together. publish must check both refs atomically and tolerate a retry
// when Git committed but the database did not.
func (s *Store) PublishIntegration(ctx context.Context, id, candidateID int64, run *Run, base, branch, head string, sp spec.Spec, steps []pipeline.Step, publish func() error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var ready bool
		err := tx.QueryRow(ctx, `
			SELECT q.closed_at IS NULL AND r.status = 'succeeded'
			  AND cardinality(r.untested) = 0 AND NOT r.dry_failed
			  AND EXISTS (SELECT 1 FROM steps WHERE run_id = r.id AND status = 'succeeded')
			FROM integration_queue q JOIN runs r ON r.id = q.test_run_id
			JOIN apps a ON a.id = q.app_id
			WHERE q.id = $1 AND q.app_id = $2 AND q.base_sha = $3 AND q.head_sha = $4
			  AND q.branch = $5 AND q.candidate_sha = $6 AND r.sha = q.candidate_sha
			  AND r.app_id = q.app_id AND r.event = $7 AND NOT r.deploy AND a.default_branch = $8 AND r.id = $9
			FOR UPDATE OF q, a, r`, id, run.AppID, base, head, branch, run.SHA,
			IntegrationCandidateEvent, run.Branch, candidateID).Scan(&ready)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !ready) || !run.Deploy || run.ApprovedBy == "" {
			return ErrIntegrationNotPublishable
		}
		if err != nil {
			return err
		}
		raw, err := json.Marshal(sp)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE apps SET spec = $2 WHERE id = $1", run.AppID, raw); err != nil {
			return err
		}
		if err := createRun(ctx, tx, run, steps); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE runs SET integration_spec = $2, approved_by = $3 WHERE id = $1", run.ID, raw, run.ApprovedBy); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE integration_queue SET closed_at = now(), outcome = 'merged' WHERE id = $1", id); err != nil {
			return err
		}
		return publish()
	})
}

// IntegrationPublicationSpec reads the configuration pinned when this deploy was queued.
func (s *Store) IntegrationPublicationSpec(ctx context.Context, runID int64) (spec.Spec, error) {
	var raw []byte
	var sp spec.Spec
	err := s.pool.QueryRow(ctx, `SELECT integration_spec FROM runs WHERE id = $1 AND event = $2 AND deploy AND integration_spec IS NOT NULL`,
		runID, IntegrationPublicationEvent).Scan(&raw)
	if err != nil {
		return sp, err
	}
	err = json.Unmarshal(raw, &sp)
	return sp, err
}
