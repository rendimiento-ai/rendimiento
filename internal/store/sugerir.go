package store

import (
	"context"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/sugerir"
)

// ParaSugerir reads what «Sugerir» on the Environment page works from
// (encargo 128): every step that ran since `since`, with the node it ran
// on, and every run that started.
func (s *Store) ParaSugerir(ctx context.Context, since time.Time) ([]sugerir.Paso, []sugerir.Corrida, error) {
	rows, err := s.pool.Query(ctx, `SELECT s.run_id, COALESCE(s.lugares->0->>'nodo', ''), s.status, s.message, s.started_at, COALESCE(s.finished_at, s.started_at)
		FROM steps s JOIN runs r ON r.id = s.run_id
		WHERE r.created_at > $1 AND s.started_at IS NOT NULL`, since)
	if err != nil {
		return nil, nil, err
	}
	pasos := []sugerir.Paso{}
	for rows.Next() {
		var p sugerir.Paso
		if err := rows.Scan(&p.Run, &p.Nodo, &p.Status, &p.Message, &p.Started, &p.Finished); err != nil {
			rows.Close()
			return nil, nil, err
		}
		pasos = append(pasos, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT id, status, started_at, finished_at FROM runs WHERE created_at > $1 AND started_at IS NOT NULL ORDER BY started_at`, since)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	corridas := []sugerir.Corrida{}
	for rows.Next() {
		var c sugerir.Corrida
		var fin *time.Time
		if err := rows.Scan(&c.ID, &c.Status, &c.Started, &fin); err != nil {
			return nil, nil, err
		}
		if fin != nil {
			c.Finished = *fin
		}
		corridas = append(corridas, c)
	}
	return pasos, corridas, rows.Err()
}
