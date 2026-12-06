package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

const IntegrationCandidateEvent = "integration-candidate"

var ErrIntegrationQueueOpen = errors.New("pull request already has an open integration entry")

// QueueIntegration pins the approved pull request head. A new commit requires
// a new approval after the current entry has been marked superseded.
func (s *Store) QueueIntegration(ctx context.Context, appID, pull int64, branch, head, who string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO integration_queue (app_id, pull_number, branch, head_sha, requested_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (app_id, pull_number) WHERE closed_at IS NULL DO NOTHING
		RETURNING id`, appID, pull, branch, head, who).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrIntegrationQueueOpen
	}
	return id, err
}

// BindIntegrationCandidate gives only the first open entry of an app a
// candidate. Its CI run must belong to that app and be a non-deploy run
// explicitly created for the candidate.
func (s *Store) BindIntegrationCandidate(ctx context.Context, id int64, base, candidate string, runID int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE integration_queue q SET base_sha = $2, candidate_sha = $3, test_run_id = $4
		FROM runs r
		WHERE q.id = $1 AND q.test_run_id IS NULL AND q.closed_at IS NULL
		  AND r.id = $4 AND r.app_id = q.app_id AND r.sha = $3 AND r.event = $5 AND NOT r.deploy
		  AND r.created_at >= q.queued_at
		  AND NOT EXISTS (SELECT 1 FROM integration_queue other WHERE other.test_run_id = r.id)
		  AND NOT EXISTS (
			SELECT 1 FROM integration_queue older
			WHERE older.app_id = q.app_id AND older.id < q.id AND older.closed_at IS NULL
		  )`, id, base, candidate, runID, IntegrationCandidateEvent)
	return tag.RowsAffected() != 0, err
}

// IntegrationCandidateReady evaluates evidence for the current refs as last
// seen by the caller. Before moving the default branch, the forge must still
// enforce the expected refs atomically; this read is not a branch lock.
func (s *Store) IntegrationCandidateReady(ctx context.Context, id int64, currentBase, currentHead string) (bool, error) {
	var ready bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM integration_queue q JOIN runs r ON r.id = q.test_run_id
			WHERE q.id = $1 AND q.closed_at IS NULL AND q.base_sha = $2 AND q.head_sha = $3
			  AND r.app_id = q.app_id AND r.sha = q.candidate_sha AND r.event = $4 AND NOT r.deploy
			  AND r.status = 'succeeded' AND cardinality(r.untested) = 0 AND NOT r.dry_failed
			  AND EXISTS (SELECT 1 FROM steps step WHERE step.run_id = r.id AND step.status = 'succeeded')
		)`, id, currentBase, currentHead, IntegrationCandidateEvent).Scan(&ready)
	return ready, err
}

// CloseIntegration records a terminal rejection or a head superseded by
// another commit. Closed entries cannot hold up the next request.
func (s *Store) CloseIntegration(ctx context.Context, id int64, outcome string) (bool, error) {
	if outcome != "failed" && outcome != "superseded" {
		return false, errors.New("invalid integration rejection")
	}
	tag, err := s.pool.Exec(ctx, `
		UPDATE integration_queue SET closed_at = now(), outcome = $2
		WHERE id = $1 AND closed_at IS NULL`, id, outcome)
	return tag.RowsAffected() != 0, err
}
