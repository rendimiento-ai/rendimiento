package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrRestoreDrillActive    = errors.New("a restore drill is already queued or running for this database")
	ErrRestoreDrillLeaseLost = errors.New("restore drill worker no longer holds the lease")
)

// RestoreDrillRequest is work claimed from the durable queue. Generation
// fences off a worker that lost its lease, including after a restart.
type RestoreDrillRequest struct {
	ID          int64
	AppID       *int64
	RequestedBy string
	RequestedAt time.Time
	Generation  int
}

// QueueRestoreDrill adds one request for an application or, with nil appID,
// for the platform. Concurrent submissions cannot queue the same target twice.
func (s *Store) QueueRestoreDrill(ctx context.Context, appID *int64, requestedBy string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `
		INSERT INTO backup_restore_requests (app_id, requested_by) VALUES ($1, $2)
		ON CONFLICT DO NOTHING RETURNING id`, appID, requestedBy).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrRestoreDrillActive
	}
	return id, err
}

// RestoreDrillResult reads the result for one request, even after a newer
// attempt replaces it in the database's history summary. Empty means pending.
func (s *Store) RestoreDrillResult(ctx context.Context, id int64) (string, error) {
	var result string
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(d.result, '') FROM backup_restore_requests r
		LEFT JOIN backup_restore_drills d ON d.id = $2
		WHERE r.id = $1`, id, fmt.Sprintf("request-%d", id)).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return result, err
}

// ClaimRestoreDrill claims the oldest available request. A restarted worker
// can reclaim an expired lease and must reconcile the request's scratch
// resources by ID before it starts another restore.
func (s *Store) ClaimRestoreDrill(ctx context.Context, lease time.Duration) (RestoreDrillRequest, error) {
	var r RestoreDrillRequest
	if lease <= 0 {
		return r, errors.New("restore drill lease must be positive")
	}
	err := s.pool.QueryRow(ctx, `
		WITH next AS (
			SELECT id FROM backup_restore_requests
			WHERE finished_at IS NULL AND (lease_until IS NULL OR lease_until <= now())
			ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		UPDATE backup_restore_requests r SET
			started_at = COALESCE(started_at, now()),
			lease_until = now() + make_interval(secs => $1::double precision),
			generation = generation + 1
		FROM next WHERE r.id = next.id
		RETURNING r.id, r.app_id, r.requested_by, r.requested_at, r.generation`, lease.Seconds()).
		Scan(&r.ID, &r.AppID, &r.RequestedBy, &r.RequestedAt, &r.Generation)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// FinishRestoreDrill writes history and releases the target in one statement.
// A previous lease holder cannot commit a result or unblock the current worker.
func (s *Store) FinishRestoreDrill(ctx context.Context, request RestoreDrillRequest, backup, result string) error {
	tag, err := s.pool.Exec(ctx, `
		WITH finished AS (
			UPDATE backup_restore_requests SET finished_at = now(), lease_until = NULL
			WHERE id = $1 AND generation = $2 AND finished_at IS NULL AND lease_until > now()
			RETURNING app_id, started_at, finished_at
		)
		INSERT INTO backup_restore_drills (id, app_id, backup, started_at, finished_at, result)
		SELECT $3, app_id, $4, started_at, finished_at, $5 FROM finished`,
		request.ID, request.Generation, fmt.Sprintf("request-%d", request.ID), backup, result)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrRestoreDrillLeaseLost
	}
	return err
}

// QueueMonthlyRestoreDrill records at most one scheduled request per UTC month
// and database, even after the process restarts.
func (s *Store) QueueMonthlyRestoreDrill(ctx context.Context, appID *int64, month string) error {
	_, err := s.pool.Exec(ctx, `
		WITH adopted AS (
			UPDATE backup_restore_requests SET schedule_month = $2
			WHERE app_id IS NOT DISTINCT FROM $1::bigint AND finished_at IS NULL AND schedule_month IS NULL
			  AND NOT EXISTS (SELECT 1 FROM backup_restore_requests
			    WHERE app_id IS NOT DISTINCT FROM $1::bigint AND schedule_month = $2)
			RETURNING id
		)
		INSERT INTO backup_restore_requests (app_id, requested_by, schedule_month)
		SELECT $1, 'scheduler', $2 WHERE NOT EXISTS (SELECT 1 FROM adopted)
		ON CONFLICT DO NOTHING`, appID, month)
	return err
}
