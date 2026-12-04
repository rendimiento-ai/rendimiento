package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Trampa is a honeytoken (decision 276): a string an agent only sees once
// it is out of its scope.
type Trampa struct {
	ID     int64     `json:"id"`
	OrgID  int64     `json:"orgId"`
	Valor  string    `json:"-"` // never sent to a page: only its start (Asomo)
	Tipo   string    `json:"tipo"`
	Lugar  string    `json:"lugar"`
	Creada time.Time `json:"creada"`
}

// The kinds of trampa.
const (
	TrampaTexto = "texto" // a string: cut when a model would read it
	TrampaLlave = "llave" // a decoy agent key: caught when presented to /mcp
)

// Asomo is a trampa's first characters, for people to tell them apart.
func (t Trampa) Asomo() string {
	if r := []rune(t.Valor); len(r) > 6 {
		return string(r[:6]) + "…"
	}
	return "…"
}

// TrampasActivas are every organization's trampas not retired.
func (s *Store) TrampasActivas(ctx context.Context) ([]Trampa, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, org_id, valor, tipo, lugar, creada FROM trampas WHERE retirada IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Trampa, error) {
		var t Trampa
		err := r.Scan(&t.ID, &t.OrgID, &t.Valor, &t.Tipo, &t.Lugar, &t.Creada)
		return t, err
	})
}

// AsegurarTrampas returns an organization's active trampas of a place,
// making them with nuevas when it has none there.
func (s *Store) AsegurarTrampas(ctx context.Context, orgID int64, lugar string, nuevas func() []Trampa) ([]Trampa, error) {
	var out []Trampa
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One maker at a time per organization and place.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, fmt.Sprintf("trampas:%d:%s", orgOr(orgID), lugar)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, org_id, valor, tipo, lugar, creada FROM trampas WHERE org_id = $1 AND lugar = $2 AND retirada IS NULL ORDER BY id`, orgOr(orgID), lugar)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Trampa, error) {
			var t Trampa
			err := r.Scan(&t.ID, &t.OrgID, &t.Valor, &t.Tipo, &t.Lugar, &t.Creada)
			return t, err
		})
		if err != nil || len(out) > 0 {
			return err
		}
		for _, t := range nuevas() {
			t.OrgID, t.Lugar = orgOr(orgID), lugar
			if err := tx.QueryRow(ctx, `INSERT INTO trampas (org_id, valor, tipo, lugar) VALUES ($1, $2, $3, $4) RETURNING id, creada`,
				t.OrgID, t.Valor, t.Tipo, t.Lugar).Scan(&t.ID, &t.Creada); err != nil {
				return err
			}
			out = append(out, t)
		}
		return nil
	})
	return out, err
}

// RetirarTrampas retires an organization's trampas (to rotate them): the
// next AsegurarTrampas makes new ones.
func (s *Store) RetirarTrampas(ctx context.Context, orgID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE trampas SET retirada = now() WHERE org_id = $1 AND retirada IS NULL`, orgOr(orgID))
	return err
}

// DisparoTrampa is one time a trampa was seen.
type DisparoTrampa struct {
	ID       int64     `json:"id"`
	OrgID    int64     `json:"orgId"`
	TrampaID int64     `json:"trampaId"`
	Fuente   string    `json:"fuente"`
	Detalle  string    `json:"detalle"`
	Prueba   bool      `json:"prueba"`
	At       time.Time `json:"at"`
	Lugar    string    `json:"lugar"`
}

// DispararTrampa keeps that a trampa was seen.
func (s *Store) DispararTrampa(ctx context.Context, d DisparoTrampa) (DisparoTrampa, error) {
	err := s.pool.QueryRow(ctx, `INSERT INTO trampa_disparos (org_id, trampa_id, fuente, detalle, prueba) VALUES ($1, $2, $3, $4, $5)
		RETURNING id, at, (SELECT lugar FROM trampas WHERE id = $2)`, orgOr(d.OrgID), d.TrampaID, d.Fuente, d.Detalle, d.Prueba).Scan(&d.ID, &d.At, &d.Lugar)
	return d, err
}

// RevisarTrampas keeps the last look at whether an organization's seeded
// trampas are where they should be.
func (s *Store) RevisarTrampas(ctx context.Context, orgID int64, enSuLugar bool, detalle string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO trampa_revisiones (org_id, at, en_su_lugar, detalle) VALUES ($1, now(), $2, $3)
		ON CONFLICT (org_id) DO UPDATE SET at = now(), en_su_lugar = $2, detalle = $3`, orgOr(orgID), enSuLugar, detalle)
	return err
}

// EstadoTrampas is what the Environment page shows of an organization's
// trampas: how many, where, the last look, and what was caught.
type EstadoTrampas struct {
	Activas   int             `json:"activas"`
	Lugares   []LugarTrampas  `json:"lugares"`
	Revisada  *time.Time      `json:"revisada,omitempty"`
	EnSuLugar bool            `json:"enSuLugar"`
	Detalle   string          `json:"detalle,omitempty"`
	Disparos  int             `json:"disparos30"` // in 30 days, tests left out
	Ultimos   []DisparoTrampa `json:"ultimos"`    // the last ten, tests included
}

// LugarTrampas is one place and how many trampas it holds.
type LugarTrampas struct {
	Lugar  string   `json:"lugar"`
	Cuenta int      `json:"cuenta"`
	Asomos []string `json:"asomos"`
}

// EstadoDeTrampas is an organization's EstadoTrampas.
func (s *Store) EstadoDeTrampas(ctx context.Context, orgID int64) (EstadoTrampas, error) {
	e := EstadoTrampas{Lugares: []LugarTrampas{}, Ultimos: []DisparoTrampa{}}
	org := orgOr(orgID)
	ts, err := s.TrampasActivas(ctx)
	if err != nil {
		return e, err
	}
	donde := map[string]int{}
	for _, t := range ts {
		if t.OrgID != org {
			continue
		}
		e.Activas++
		i, ok := donde[t.Lugar]
		if !ok {
			i = len(e.Lugares)
			donde[t.Lugar] = i
			e.Lugares = append(e.Lugares, LugarTrampas{Lugar: t.Lugar, Asomos: []string{}})
		}
		e.Lugares[i].Cuenta++
		e.Lugares[i].Asomos = append(e.Lugares[i].Asomos, t.Asomo())
	}
	var at time.Time
	err = s.pool.QueryRow(ctx, `SELECT at, en_su_lugar, detalle FROM trampa_revisiones WHERE org_id = $1`, org).Scan(&at, &e.EnSuLugar, &e.Detalle)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return e, err
	default:
		e.Revisada = &at
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM trampa_disparos WHERE org_id = $1 AND NOT prueba AND at > now() - interval '30 days'`, org).Scan(&e.Disparos); err != nil {
		return e, err
	}
	rows, err := s.pool.Query(ctx, `SELECT d.id, d.org_id, d.trampa_id, d.fuente, d.detalle, d.prueba, d.at, t.lugar
		FROM trampa_disparos d JOIN trampas t ON t.id = d.trampa_id WHERE d.org_id = $1 ORDER BY d.at DESC LIMIT 10`, org)
	if err != nil {
		return e, err
	}
	e.Ultimos, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (DisparoTrampa, error) {
		var d DisparoTrampa
		err := r.Scan(&d.ID, &d.OrgID, &d.TrampaID, &d.Fuente, &d.Detalle, &d.Prueba, &d.At, &d.Lugar)
		return d, err
	})
	if e.Ultimos == nil {
		e.Ultimos = []DisparoTrampa{}
	}
	return e, err
}
