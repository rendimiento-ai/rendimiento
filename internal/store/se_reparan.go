package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// SeReparan is how the platform's list of problems that repair themselves
// was changed on the Problems page: messages added to the list rendimiento
// comes with, and messages of it taken out. The list in use is the built-in
// one, less Quitados, plus Agregados, so a message a newer release adds
// still arrives, and one taken out stays out.
type SeReparan struct {
	Agregados []MensajeEditado `json:"agregados"`
	Quitados  []MensajeEditado `json:"quitados"`
}

// MensajeEditado is one message added or taken out, by whom and when.
type MensajeEditado struct {
	Mensaje string    `json:"mensaje"`
	Por     string    `json:"por"`
	At      time.Time `json:"at"`
}

// GetSeReparan is how the list was changed (nothing: as it comes).
func (s *Store) GetSeReparan(ctx context.Context) (SeReparan, error) {
	sr := SeReparan{Agregados: []MensajeEditado{}, Quitados: []MensajeEditado{}}
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'se-reparan'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return sr, nil
	}
	if err != nil {
		return sr, err
	}
	if err := json.Unmarshal(raw, &sr); err != nil {
		return sr, err
	}
	if sr.Agregados == nil {
		sr.Agregados = []MensajeEditado{}
	}
	if sr.Quitados == nil {
		sr.Quitados = []MensajeEditado{}
	}
	return sr, nil
}

// SaveSeReparan keeps how the list was changed.
func (s *Store) SaveSeReparan(ctx context.Context, sr SeReparan, by string) error {
	raw, err := json.Marshal(sr)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO platform_settings (key, value, updated_by, updated_at) VALUES ('se-reparan', $1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = $1, updated_by = $2, updated_at = now()`, raw, by)
	return err
}

// Cerrados is how many problems a message of the list closed (resolved with
// resolution) in the problems kept, and when the last.
type Cerrados struct {
	Cuantos int
	Ultimo  time.Time
}

// CerradosPor counts, by message, the problems resolved with resolution.
func (s *Store) CerradosPor(ctx context.Context, resolution string) (map[string]Cerrados, error) {
	rows, err := s.pool.Query(ctx, `SELECT message, count(*), max(resolved_at) FROM problems
		WHERE resolution = $1 AND resolved_at IS NOT NULL GROUP BY message`, resolution)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Cerrados{}
	for rows.Next() {
		var m string
		var c Cerrados
		if err := rows.Scan(&m, &c.Cuantos, &c.Ultimo); err != nil {
			return nil, err
		}
		out[m] = c
	}
	return out, rows.Err()
}
