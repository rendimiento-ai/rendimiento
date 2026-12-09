package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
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
	return bindIntegrationCandidate(ctx, s.pool, id, base, candidate, runID)
}

func bindIntegrationCandidate(ctx context.Context, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, id int64, base, candidate string, runID int64) (bool, error) {
	tag, err := db.Exec(ctx, `
		UPDATE integration_queue q SET base_sha = $2, candidate_sha = $3, test_run_id = $4
		FROM runs r
		WHERE q.id = $1 AND q.test_run_id IS NULL AND q.closed_at IS NULL
		  AND r.id = $4 AND r.app_id = q.app_id AND r.sha = $3 AND r.event = $5 AND NOT r.deploy
		  AND r.created_at >= q.queued_at
		  AND NOT EXISTS (SELECT 1 FROM integration_queue other WHERE other.test_run_id = r.id)
		  AND NOT EXISTS (SELECT 1 FROM integration_retired WHERE run_id = r.id)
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
	sha, err := s.IntegrationCandidateSHA(ctx, id, currentBase, currentHead)
	return sha != "", err
}

// IntegrationCandidateSHA returns the exact SHA that passed the queue's checks.
func (s *Store) IntegrationCandidateSHA(ctx context.Context, id int64, currentBase, currentHead string) (string, error) {
	var sha string
	err := s.pool.QueryRow(ctx, `
		SELECT q.candidate_sha FROM integration_queue q JOIN runs r ON r.id = q.test_run_id
		WHERE q.id = $1 AND q.closed_at IS NULL AND q.base_sha = $2 AND q.head_sha = $3
		  AND r.app_id = q.app_id AND r.sha = q.candidate_sha AND r.event = $4 AND NOT r.deploy
		  AND r.status = 'succeeded' AND cardinality(r.untested) = 0 AND NOT r.dry_failed
		  AND EXISTS (SELECT 1 FROM steps step WHERE step.run_id = r.id AND step.status = 'succeeded')`,
		id, currentBase, currentHead, IntegrationCandidateEvent).Scan(&sha)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return sha, err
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

// IntegrationRequest is the pinned head of the current front of an app's queue.
type IntegrationRequest struct {
	ID     int64
	Pull   int
	Branch string
	Head   string
	Base   string
	RunID  int64
}

func (s *Store) NextIntegrationCandidate(ctx context.Context, appID int64) (IntegrationRequest, error) {
	var r IntegrationRequest
	err := s.pool.QueryRow(ctx, `
		SELECT id, pull_number, branch, head_sha, coalesce(base_sha, ''), coalesce(test_run_id, 0)
		FROM integration_queue WHERE app_id = $1 AND closed_at IS NULL ORDER BY id LIMIT 1`,
		appID).Scan(&r.ID, &r.Pull, &r.Branch, &r.Head, &r.Base, &r.RunID)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// RetireIntegrationCandidate compares the exact attempt read by the worker.
// An empty outcome keeps the request in place for another attempt on a new base.
func (s *Store) RetireIntegrationCandidate(ctx context.Context, request IntegrationRequest, outcome string) error {
	if outcome != "" && outcome != "failed" && outcome != "superseded" {
		return errors.New("invalid integration rejection")
	}
	_, err := s.pool.Exec(ctx, `
		WITH retired AS (
			UPDATE integration_queue SET base_sha = NULL, candidate_sha = NULL, test_run_id = NULL,
				closed_at = CASE WHEN $3 = '' THEN NULL ELSE now() END, outcome = nullif($3, '')
			WHERE id = $1 AND closed_at IS NULL AND test_run_id IS NOT DISTINCT FROM nullif($2::bigint, 0)
			RETURNING id
		)
		INSERT INTO integration_retired (run_id, base_sha)
		SELECT $2, $4 FROM retired WHERE $2 <> 0`, request.ID, request.RunID, outcome, request.Base)
	return err
}

type IntegrationScratch struct {
	RunID  int64
	Branch string
	SHA    string
}

// RetiredIntegrationBranches returns refs once CI has stopped using them.
func (s *Store) RetiredIntegrationBranches(ctx context.Context, appID int64) ([]IntegrationScratch, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.branch, r.sha FROM integration_retired retired
		JOIN runs r ON r.id = retired.run_id
		WHERE r.app_id = $1 AND r.status IN ('succeeded', 'failed', 'cancelled')
		ORDER BY r.id`, appID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[IntegrationScratch])
}

func (s *Store) ForgetIntegrationBranch(ctx context.Context, runID int64) error {
	_, err := s.pool.Exec(ctx, "DELETE FROM integration_retired WHERE run_id = $1", runID)
	return err
}

// QueueIntegrationCandidate attaches a run before any worker can observe it.
// If a competing preparation claimed the position, its unused run rolls back.
func (s *Store) QueueIntegrationCandidate(ctx context.Context, request int64, base string, run *Run, steps []pipeline.Step) error {
	if run.Event != IntegrationCandidateEvent || run.Deploy {
		return errors.New("invalid integration candidate run")
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := createRun(ctx, tx, run, steps); err != nil {
			return err
		}
		ok, err := bindIntegrationCandidate(ctx, tx, request, base, run.SHA, run.ID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrIntegrationQueueOpen
		}
		return nil
	})
}

// IntegrationBaseForRun pins coverage checks to the base the candidate used,
// which may no longer be the default branch head when its CI finishes.
func (s *Store) IntegrationBaseForRun(ctx context.Context, runID int64) (string, error) {
	var base string
	err := s.pool.QueryRow(ctx, `
		SELECT base_sha FROM integration_queue WHERE test_run_id = $1
		UNION ALL SELECT base_sha FROM integration_retired WHERE run_id = $1`, runID).Scan(&base)
	return base, err
}

// IntegrationStatus is the latest queue request for a tested branch commit,
// or an empty status when nobody has requested one for that commit.
type IntegrationStatus struct {
	ID          int64  `json:"id,omitempty"`
	State       string `json:"state,omitempty"`
	CandidateID int64  `json:"candidateId,omitempty"`
}

func (s *Store) IntegrationStatusForRun(ctx context.Context, runID int64) (IntegrationStatus, error) {
	var status IntegrationStatus
	err := s.pool.QueryRow(ctx, `
		SELECT q.id, coalesce(q.test_run_id, 0), CASE
			WHEN q.closed_at IS NOT NULL THEN q.outcome
			WHEN r.id IS NULL THEN 'queued'
			WHEN r.status = 'succeeded' AND cardinality(r.untested) = 0 AND NOT r.dry_failed
				AND EXISTS (SELECT 1 FROM steps WHERE run_id = r.id AND status = 'succeeded') THEN 'passed'
			WHEN r.status IN ('succeeded', 'failed', 'cancelled') THEN 'failed'
			ELSE 'testing'
		END
		FROM runs source
		JOIN integration_queue q ON q.app_id = source.app_id AND q.branch = source.branch AND q.head_sha = source.sha
		LEFT JOIN runs r ON r.id = q.test_run_id
		WHERE source.id = $1
		ORDER BY (q.closed_at IS NULL) DESC, q.id DESC LIMIT 1`, runID).
		Scan(&status.ID, &status.CandidateID, &status.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return status, nil
	}
	return status, err
}
