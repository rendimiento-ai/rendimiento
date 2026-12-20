package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
)

const IntegrationCandidateEvent = "integration-candidate"

var ErrIntegrationQueueOpen = errors.New("pull request already has an open integration entry")

// QueueIntegration pins the approved pull request head. A new commit requires
// a new approval after the current entry has been marked superseded.
func (s *Store) QueueIntegration(ctx context.Context, appID, pull int64, branch, head, who string) (int64, error) {
	return s.queueIntegration(ctx, appID, pull, branch, head, who, false)
}

// QueueIntegrationToMerge is QueueIntegration for an app that merges by
// itself: once the candidate passes on top of the default branch, the
// worker merges the pull request at that head (encargo 118).
func (s *Store) QueueIntegrationToMerge(ctx context.Context, appID, pull int64, branch, head, who string) (int64, error) {
	return s.queueIntegration(ctx, appID, pull, branch, head, who, true)
}

func (s *Store) queueIntegration(ctx context.Context, appID, pull int64, branch, head, who string, publish bool) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO integration_queue (app_id, pull_number, branch, head_sha, requested_by, publish)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (app_id, pull_number) WHERE closed_at IS NULL DO NOTHING
		RETURNING id`, appID, pull, branch, head, who, publish).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrIntegrationQueueOpen
	}
	return id, err
}

// BindIntegrationCandidate gives a candidate to the first open entry of an
// app, or to one whose candidate was made on top of the candidate of an
// open entry ahead of it (encargo 184). Its CI run must belong to that app
// and be a non-deploy run explicitly created for the candidate.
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
		  AND (NOT EXISTS (
			SELECT 1 FROM integration_queue older
			WHERE older.app_id = q.app_id AND older.id < q.id AND older.closed_at IS NULL
		  ) OR EXISTS (
			SELECT 1 FROM integration_queue ahead
			WHERE ahead.app_id = q.app_id AND ahead.id < q.id AND ahead.closed_at IS NULL AND ahead.candidate_sha = $2
		  ))`, id, base, candidate, runID, IntegrationCandidateEvent)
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
	// Candidate is the commit RunID tests: Base merged with Head.
	Candidate string
	// Publish: rendimiento merges the pull request once the candidate
	// passes (an app that merges by itself, encargo 118).
	Publish bool
	// By is who asked: the person who approved it, or the app's rule.
	By string
}

const openIntegrations = `
		SELECT id, pull_number, branch, head_sha, coalesce(base_sha, ''), coalesce(test_run_id, 0), coalesce(candidate_sha, ''), publish, requested_by
		FROM integration_queue WHERE app_id = $1 AND closed_at IS NULL ORDER BY id`

// NextIntegrationCandidate is the first open entry of an app's queue.
func (s *Store) NextIntegrationCandidate(ctx context.Context, appID int64) (IntegrationRequest, error) {
	var r IntegrationRequest
	err := s.pool.QueryRow(ctx, openIntegrations+" LIMIT 1", appID).
		Scan(&r.ID, &r.Pull, &r.Branch, &r.Head, &r.Base, &r.RunID, &r.Candidate, &r.Publish, &r.By)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// OpenIntegrations are the open entries of an app's queue, in order.
func (s *Store) OpenIntegrations(ctx context.Context, appID int64) ([]IntegrationRequest, error) {
	rows, err := s.pool.Query(ctx, openIntegrations, appID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (r IntegrationRequest, err error) {
		err = row.Scan(&r.ID, &r.Pull, &r.Branch, &r.Head, &r.Base, &r.RunID, &r.Candidate, &r.Publish, &r.By)
		return r, err
	})
}

// RetireIntegrationCandidate compares the exact attempt read by the worker.
// An empty outcome keeps the request in place for another attempt on a new base.
// A closed entry keeps the candidate run it was closed with (last_run_id):
// the run that failed, or the one whose commit was merged.
func (s *Store) RetireIntegrationCandidate(ctx context.Context, request IntegrationRequest, outcome string) error {
	if outcome != "" && outcome != "failed" && outcome != "superseded" && outcome != "merged" {
		return errors.New("invalid integration outcome")
	}
	_, err := s.pool.Exec(ctx, `
		WITH retired AS (
			UPDATE integration_queue SET base_sha = NULL, candidate_sha = NULL, test_run_id = NULL,
				last_run_id = CASE WHEN $3 = '' THEN last_run_id ELSE coalesce(test_run_id, last_run_id) END,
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
	// Turn is its place among the app's open requests (1: the one tested
	// now); 0 once it is closed.
	Turn int `json:"turn,omitempty"`
	// Merges: rendimiento merges it once it passes (encargo 118).
	Merges bool `json:"merges,omitempty"`
	// Ahead are the pull requests its candidate has under it, in order
	// (encargo 184).
	Ahead []int `json:"ahead,omitempty"`
}

func (s *Store) IntegrationStatusForRun(ctx context.Context, runID int64) (IntegrationStatus, error) {
	var status IntegrationStatus
	var appID int64
	err := s.pool.QueryRow(ctx, `
		SELECT q.app_id, q.id, coalesce(q.test_run_id, q.last_run_id, 0), q.publish, CASE
			WHEN q.closed_at IS NOT NULL THEN 0
			ELSE (SELECT count(*) FROM integration_queue o WHERE o.app_id = q.app_id AND o.closed_at IS NULL AND o.id <= q.id)
		END, CASE
			WHEN q.closed_at IS NOT NULL THEN q.outcome
			WHEN r.id IS NULL THEN 'queued'
			WHEN r.status = 'succeeded' AND cardinality(r.untested) = 0 AND NOT r.dry_failed
				AND EXISTS (SELECT 1 FROM steps WHERE run_id = r.id AND status = 'succeeded') THEN 'passed'
			WHEN r.status IN ('succeeded', 'failed', 'cancelled') THEN CASE
				WHEN EXISTS (SELECT 1 FROM integration_queue o WHERE o.app_id = q.app_id AND o.closed_at IS NULL AND o.id < q.id) THEN 'unsure'
				ELSE 'failed' END
			ELSE 'testing'
		END
		FROM runs source
		JOIN integration_queue q ON q.app_id = source.app_id AND q.branch = source.branch AND q.head_sha = source.sha
		LEFT JOIN runs r ON r.id = q.test_run_id
		WHERE source.id = $1
		ORDER BY (q.closed_at IS NULL) DESC, q.id DESC LIMIT 1`, runID).
		Scan(&appID, &status.ID, &status.CandidateID, &status.Merges, &status.Turn, &status.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return status, nil
	}
	if err == nil && status.Turn > 1 && status.CandidateID != 0 {
		var open []IntegrationRequest
		if open, err = s.OpenIntegrations(ctx, appID); err == nil {
			status.Ahead = delante(open)[status.ID]
		}
	}
	return status, err
}

// delante says, for each open entry with a candidate, the pull requests it
// was made on top of, in order: its base is the candidate of one ahead,
// whose base is another's, down to the default branch. One ahead that is
// not under it (it failed, or does not merge with the others) is not there.
func delante(open []IntegrationRequest) map[int64][]int {
	out := map[int64][]int{}
	de := map[string]IntegrationRequest{} // candidate → its entry
	for _, r := range open {
		if r.Candidate == "" {
			continue
		}
		if a, ok := de[r.Base]; ok {
			out[r.ID] = append(append([]int(nil), out[a.ID]...), a.Pull)
		}
		de[r.Candidate] = r
	}
	return out
}

// IntegrationTurn is where a pull request stands in its app's integration
// queue: waiting its turn, tested now on top of the default branch, or
// taken out because that test failed (encargo 118).
type IntegrationTurn struct {
	ID     int64  `json:"id"`
	Pull   int    `json:"pull"`
	Branch string `json:"branch"`
	Head   string `json:"head"`
	// State: queued (waiting its turn), testing (its candidate is in CI),
	// failed (its candidate did not pass: it left the queue), and, for one
	// tested on top of others still open (encargo 184), passed (it waits for
	// them to go in) or unsure (it did not pass with them under it: what
	// happens to them decides).
	State string `json:"state"`
	// Turn is its place in the queue, 1 for the first (0 when it failed).
	Turn int `json:"turn,omitempty"`
	// Ahead are the pull requests its candidate has under it, in order.
	Ahead []int `json:"ahead,omitempty"`
	// Run is its candidate's run: the one in CI, or the one that failed.
	Run    int64     `json:"run,omitempty"`
	Failed []string  `json:"failed,omitempty"` // the candidate's failed steps
	At     time.Time `json:"at"`
}

// integrationFailedFor is how long a candidate that failed is shown beside
// its branch: a new commit of the branch, or a new approval, replaces it.
const integrationFailedFor = 14 * 24 * time.Hour

// IntegrationQueue is an app's integration queue, in order, and after it
// the requests that failed lately and nobody asked again for that pull
// request.
func (s *Store) IntegrationQueue(ctx context.Context, appID int64) ([]IntegrationTurn, error) {
	rows, err := s.pool.Query(ctx, `
		WITH open AS (
			SELECT q.id, q.pull_number, q.branch, q.head_sha, q.queued_at, q.test_run_id,
				row_number() OVER (ORDER BY q.id) AS turn
			FROM integration_queue q WHERE q.app_id = $1 AND q.closed_at IS NULL
		), failed AS (
			SELECT DISTINCT ON (q.pull_number) q.id, q.pull_number, q.branch, q.head_sha, q.closed_at, q.last_run_id
			FROM integration_queue q
			WHERE q.app_id = $1 AND q.outcome = 'failed' AND q.closed_at > $2
			  AND NOT EXISTS (SELECT 1 FROM open o WHERE o.pull_number = q.pull_number)
			ORDER BY q.pull_number, q.id DESC
		)
		SELECT id, pull_number, branch, head_sha,
			CASE WHEN test_run_id IS NULL THEN 'queued'
				WHEN turn = 1 THEN 'testing'
				WHEN r.status = 'succeeded' AND cardinality(r.untested) = 0 AND NOT r.dry_failed THEN 'passed'
				WHEN r.status IN ('succeeded', 'failed', 'cancelled') THEN 'unsure'
				ELSE 'testing' END, turn::int,
			coalesce(test_run_id, 0), '{}'::text[], queued_at, turn
		FROM (SELECT open.*, r.status, r.untested, r.dry_failed FROM open LEFT JOIN runs r ON r.id = open.test_run_id) r
		UNION ALL
		SELECT f.id, f.pull_number, f.branch, f.head_sha, 'failed', 0, coalesce(f.last_run_id, 0),
			COALESCE((SELECT array_agg(st.step_id ORDER BY st.step_id) FROM steps st WHERE st.run_id = f.last_run_id AND st.status = 'failed'), '{}'),
			f.closed_at, 1000000000 + f.id
		FROM failed f
		ORDER BY 10`, appID, time.Now().Add(-integrationFailedFor))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IntegrationTurn{}
	for rows.Next() {
		var t IntegrationTurn
		var order int64
		if err := rows.Scan(&t.ID, &t.Pull, &t.Branch, &t.Head, &t.State, &t.Turn, &t.Run, &t.Failed, &t.At, &order); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	open, err := s.OpenIntegrations(ctx, appID)
	if err != nil {
		return nil, err
	}
	ahead := delante(open)
	for i := range out {
		if out[i].State != "failed" {
			out[i].Ahead = ahead[out[i].ID]
		}
	}
	return out, nil
}

// FailedSteps are the steps of a run that failed, by name.
func (s *Store) FailedSteps(ctx context.Context, runID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT step_id FROM steps WHERE run_id = $1 AND status = 'failed' ORDER BY step_id`, runID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
