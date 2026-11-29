package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// The infrastructure agent (Ruta 203, internal/infra): every hour it reads
// the nodes, their memory and disks, and the BuildKit daemons this
// installation has, and keeps what it saw here, with the action it would
// take. Its mode says whether it only looks, asks a person, or also does
// by itself what is safe.

// The agent's modes.
const (
	InfraMirar = "mirar" // it only looks and says why
	InfraPedir = "pedir" // it offers each action, and a person says yes
	InfraSolo  = "solo"  // it does by itself what is safe, and asks for the rest
)

// InfraModos are the modes, in the order the page shows them.
var InfraModos = []string{InfraMirar, InfraPedir, InfraSolo}

// AjusteInfra is the agent's mode, who chose it, and how its last look went.
type AjusteInfra struct {
	Modo   string     `json:"modo"`
	Por    string     `json:"por,omitempty"`
	At     *time.Time `json:"at,omitempty"`
	Ultima *time.Time `json:"ultima,omitempty"`
	Error  string     `json:"error,omitempty"`
}

// GetAjusteInfra is the agent's setting (nobody set it: it asks).
func (s *Store) GetAjusteInfra(ctx context.Context) (AjusteInfra, error) {
	a := AjusteInfra{Modo: InfraPedir}
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'agente-infra'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, nil
	}
	if err != nil {
		return a, err
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return AjusteInfra{Modo: InfraPedir}, err
	}
	if a.Modo == "" {
		a.Modo = InfraPedir
	}
	return a, nil
}

func (s *Store) saveAjusteInfra(ctx context.Context, a AjusteInfra, by string) error {
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO platform_settings (key, value, updated_by, updated_at) VALUES ('agente-infra', $1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = $1, updated_by = $2, updated_at = now()`, raw, by)
	return err
}

// SetModoInfra changes the agent's mode.
func (s *Store) SetModoInfra(ctx context.Context, modo, by string) (AjusteInfra, error) {
	a, err := s.GetAjusteInfra(ctx)
	if err != nil {
		return a, err
	}
	now := time.Now()
	a.Modo, a.Por, a.At = modo, by, &now
	return a, s.saveAjusteInfra(ctx, a, by)
}

// MarcarMiradaInfra keeps when the agent last looked, and what stopped it
// ("" when it saw all it could).
func (s *Store) MarcarMiradaInfra(ctx context.Context, at time.Time, problema string) error {
	a, err := s.GetAjusteInfra(ctx)
	if err != nil {
		return err
	}
	a.Ultima, a.Error = &at, problema
	return s.saveAjusteInfra(ctx, a, a.Por)
}

// HallazgoInfra is one thing the agent saw: what it is about (Tipo, on Nodo),
// the numbers the page words it with (Datos), and the action it would take
// on Objetivo (a node, or namespace/pod), Segura when it may do it by itself.
type HallazgoInfra struct {
	ID           int64          `json:"id"`
	Clave        string         `json:"clave"`
	Tipo         string         `json:"tipo"`
	Nodo         string         `json:"nodo"`
	Datos        map[string]any `json:"datos"`
	Accion       string         `json:"accion,omitempty"`
	Objetivo     string         `json:"objetivo,omitempty"`
	Segura       bool           `json:"segura,omitempty"`
	Primera      time.Time      `json:"primera"`
	Ultima       time.Time      `json:"ultima"`
	NoAhoraHasta *time.Time     `json:"noAhoraHasta,omitempty"`
	NoAhoraPor   string         `json:"noAhoraPor,omitempty"`
}

const hallazgoInfraCols = `id, clave, tipo, nodo, datos, accion, objetivo, segura, primera, ultima, no_ahora_hasta, no_ahora_por`

func scanHallazgoInfra(r pgx.Row) (HallazgoInfra, error) {
	var h HallazgoInfra
	var raw []byte
	err := r.Scan(&h.ID, &h.Clave, &h.Tipo, &h.Nodo, &raw, &h.Accion, &h.Objetivo, &h.Segura, &h.Primera, &h.Ultima, &h.NoAhoraHasta, &h.NoAhoraPor)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, err
	}
	h.Datos = map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &h.Datos)
	}
	return h, nil
}

// GuardarMiradaInfra keeps what one look saw: a finding seen before keeps
// its id and first time, with its numbers and action brought up to date;
// a new one opens; an open one this look did not see closes (it went by
// itself, or somebody fixed it).
func (s *Store) GuardarMiradaInfra(ctx context.Context, vistos []HallazgoInfra, now time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		claves := make([]string, 0, len(vistos))
		for _, h := range vistos {
			datos, err := json.Marshal(h.Datos)
			if err != nil {
				return err
			}
			claves = append(claves, h.Clave)
			_, err = tx.Exec(ctx, `INSERT INTO infra_hallazgos (clave, tipo, nodo, datos, accion, objetivo, segura, primera, ultima)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
				ON CONFLICT (clave) WHERE cerrado IS NULL DO UPDATE SET tipo = $2, nodo = $3, datos = $4, accion = $5, objetivo = $6, segura = $7, ultima = $8`,
				h.Clave, h.Tipo, h.Nodo, datos, h.Accion, h.Objetivo, h.Segura, now)
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `UPDATE infra_hallazgos SET cerrado = $2 WHERE cerrado IS NULL AND NOT (clave = ANY($1))`, claves, now)
		return err
	})
}

// HallazgosInfra are the open findings, in the order they were first seen.
func (s *Store) HallazgosInfra(ctx context.Context) ([]HallazgoInfra, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+hallazgoInfraCols+` FROM infra_hallazgos WHERE cerrado IS NULL ORDER BY primera, id`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (HallazgoInfra, error) { return scanHallazgoInfra(r) })
	if out == nil {
		out = []HallazgoInfra{}
	}
	return out, err
}

// HallazgoInfraDe is one open finding.
func (s *Store) HallazgoInfraDe(ctx context.Context, id int64) (HallazgoInfra, error) {
	return scanHallazgoInfra(s.pool.QueryRow(ctx, `SELECT `+hallazgoInfraCols+` FROM infra_hallazgos WHERE id = $1 AND cerrado IS NULL`, id))
}

// NoAhoraInfra sets a finding's action aside until hasta.
func (s *Store) NoAhoraInfra(ctx context.Context, id int64, hasta time.Time, by string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE infra_hallazgos SET no_ahora_hasta = $2, no_ahora_por = $3 WHERE id = $1 AND cerrado IS NULL`, id, hasta, by)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// CerrarHallazgoInfra closes a finding its action took care of.
func (s *Store) CerrarHallazgoInfra(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE infra_hallazgos SET cerrado = now() WHERE id = $1 AND cerrado IS NULL`, id)
	return err
}

// HechoInfra is one action the agent took: on what, with whose yes (Por
// empty: by itself), and how it went.
type HechoInfra struct {
	ID         int64          `json:"id"`
	At         time.Time      `json:"at"`
	HallazgoID *int64         `json:"hallazgoId,omitempty"`
	Tipo       string         `json:"tipo"`
	Nodo       string         `json:"nodo"`
	Accion     string         `json:"accion"`
	Objetivo   string         `json:"objetivo,omitempty"`
	Datos      map[string]any `json:"datos"`
	Por        string         `json:"por,omitempty"`
	OK         bool           `json:"ok"`
	Error      string         `json:"error,omitempty"`
}

// AnotarHechoInfra keeps an action taken.
func (s *Store) AnotarHechoInfra(ctx context.Context, h HechoInfra) (HechoInfra, error) {
	datos, err := json.Marshal(h.Datos)
	if err != nil {
		return h, err
	}
	err = s.pool.QueryRow(ctx, `INSERT INTO infra_hechos (hallazgo_id, tipo, nodo, accion, objetivo, datos, por, ok, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id, at`,
		h.HallazgoID, h.Tipo, h.Nodo, h.Accion, h.Objetivo, datos, h.Por, h.OK, h.Error).Scan(&h.ID, &h.At)
	return h, err
}

// HechosInfra are the latest actions, the newest first.
func (s *Store) HechosInfra(ctx context.Context, limit int) ([]HechoInfra, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, at, hallazgo_id, tipo, nodo, accion, objetivo, datos, por, ok, error FROM infra_hechos ORDER BY at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (HechoInfra, error) {
		var h HechoInfra
		var raw []byte
		if err := r.Scan(&h.ID, &h.At, &h.HallazgoID, &h.Tipo, &h.Nodo, &h.Accion, &h.Objetivo, &raw, &h.Por, &h.OK, &h.Error); err != nil {
			return h, err
		}
		h.Datos = map[string]any{}
		_ = json.Unmarshal(raw, &h.Datos)
		return h, nil
	})
	if out == nil {
		out = []HechoInfra{}
	}
	return out, err
}
