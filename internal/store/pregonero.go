package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// ---- El Pregonero's summary of the day (Ruta 272, encargo 127) ----

// DefaultPregonHoras are when the summary of the day goes out when nothing
// was set: in the morning and in the evening.
var DefaultPregonHoras = []string{"09:00", "19:00"}

// PregoneroAjustes is when El Pregonero's summary of the day goes out.
type PregoneroAjustes struct {
	// Apagado: no summary by email.
	Apagado bool `json:"apagado"`
	// HorasSet are the hours ("09:00"), in the platform's time zone; none:
	// DefaultPregonHoras.
	HorasSet  []string `json:"horas"`
	UpdatedBy string   `json:"updatedBy,omitempty"`
}

// Horas are the hours it goes out.
func (a PregoneroAjustes) Horas() []string {
	if len(a.HorasSet) == 0 {
		return DefaultPregonHoras
	}
	return a.HorasSet
}

// GetPregonero is when the summary of the day goes out.
func (s *Store) GetPregonero(ctx context.Context) (PregoneroAjustes, error) {
	var a PregoneroAjustes
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value, updated_by FROM platform_settings WHERE key = 'pregonero'`).Scan(&raw, &a.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return PregoneroAjustes{}, nil
	}
	if err != nil {
		return a, err
	}
	err = json.Unmarshal(raw, &a)
	return a, err
}

// SavePregonero keeps when the summary of the day goes out.
func (s *Store) SavePregonero(ctx context.Context, a PregoneroAjustes, by string) error {
	horas := []string{}
	for _, h := range a.HorasSet {
		if h = strings.TrimSpace(h); h != "" {
			horas = append(horas, h)
		}
	}
	raw, err := json.Marshal(PregoneroAjustes{Apagado: a.Apagado, HorasSet: horas})
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO platform_settings (key, value, updated_by, updated_at) VALUES ('pregonero', $1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = $1, updated_by = $2, updated_at = now()`, raw, by)
	return err
}

// PregonEnviado claims a turn of the summary of the day ("2026-12-02
// 09:00"): true the first time, false when it was claimed already, so two
// copies of the platform never send it twice. Claims older than a week are
// dropped on the way.
func (s *Store) PregonEnviado(ctx context.Context, turno string) (bool, error) {
	_, _ = s.pool.Exec(ctx, `DELETE FROM platform_settings WHERE key LIKE 'pregon-enviado:%' AND updated_at < now() - interval '7 days'`)
	tag, err := s.pool.Exec(ctx, `INSERT INTO platform_settings (key, value) VALUES ($1, '{}') ON CONFLICT (key) DO NOTHING`, "pregon-enviado:"+turno)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}
