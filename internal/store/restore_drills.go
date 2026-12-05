package store

import (
	"context"
	"fmt"
	"time"
)

// RestoreDrill is the terminal outcome of an isolated restoration. A nil
// AppID identifies rendimiento's own database. Keep object names and a
// bounded outcome, since database contents and raw logs may contain secrets.
type RestoreDrill struct {
	ID         string    `json:"id"`
	AppID      *int64    `json:"-"`
	Backup     string    `json:"backup"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	Result     string    `json:"result"`
}

// RestoreDrillStatus keeps the last successful verification visible even
// after a more recent attempt fails.
type RestoreDrillStatus struct {
	App         string        `json:"app,omitempty"` // empty for the platform
	LastAttempt RestoreDrill  `json:"lastAttempt"`
	LastSuccess *RestoreDrill `json:"lastSuccess,omitempty"`
}

// SaveRestoreDrill records a completed attempt. Reconciliation may submit the
// same attempt again after losing its response; the first result is durable.
func (s *Store) SaveRestoreDrill(ctx context.Context, d RestoreDrill) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO backup_restore_drills (id, app_id, backup, started_at, finished_at, result)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING`,
		d.ID, d.AppID, d.Backup, d.StartedAt, d.FinishedAt, d.Result)
	return err
}

// RestoreDrillStatuses returns one summary per database with a recorded
// attempt. Only platform administrators should receive this cluster-wide view.
func (s *Store) RestoreDrillStatuses(ctx context.Context) ([]RestoreDrillStatus, error) {
	rows, err := s.pool.Query(ctx, `
		WITH latest AS (
			SELECT DISTINCT ON (app_id) id, app_id, backup, started_at, finished_at, result
			FROM backup_restore_drills ORDER BY app_id, finished_at DESC, id DESC
		), good AS (
			SELECT DISTINCT ON (app_id) id, app_id, backup, started_at, finished_at
			FROM backup_restore_drills WHERE result = 'verified'
			ORDER BY app_id, finished_at DESC, id DESC
		)
		SELECT COALESCE(a.name, ''), l.id, l.backup, l.started_at, l.finished_at, l.result,
		       g.id, g.backup, g.started_at, g.finished_at
		FROM latest l LEFT JOIN apps a ON a.id = l.app_id
		LEFT JOIN good g ON g.app_id IS NOT DISTINCT FROM l.app_id
		ORDER BY a.name NULLS FIRST`)
	if err != nil {
		return nil, fmt.Errorf("read restore drill outcomes: %w", err)
	}
	defer rows.Close()

	out := []RestoreDrillStatus{}
	for rows.Next() {
		var item RestoreDrillStatus
		var id, backup *string
		var started, finished *time.Time
		last := &item.LastAttempt
		err := rows.Scan(&item.App, &last.ID, &last.Backup, &last.StartedAt, &last.FinishedAt, &last.Result,
			&id, &backup, &started, &finished)
		if err != nil {
			return nil, err
		}
		if id != nil {
			item.LastSuccess = &RestoreDrill{
				ID: *id, Backup: *backup, StartedAt: *started, FinishedAt: *finished, Result: "verified",
			}
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
