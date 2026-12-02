package store

import (
	"context"
	"time"
)

// ---- before taking something: is it done already, who has it (Ruta 267) ----
//
// An agent went for two to-dos that had been merged two days before: the
// Ruta knew (ruta_ramas), but said it nowhere. Now what is known of a to-do
// (its branches and who is on it) is read here, and the Ruta's tools and
// page tell it before anyone starts.

// CargoActivo is how long since its last call a cargo still counts as
// having its to-dos: one nobody handed over stops counting after that.
const CargoActivo = 6 * time.Hour

// RamaDeEntrada is a branch an entry is worked on, and whether it was
// merged and in which release.
type RamaDeEntrada struct {
	Branch   string     `json:"branch"`
	MergedAt *time.Time `json:"mergedAt,omitempty"`
	Release  int64      `json:"release,omitempty"`
}

// QuienTiene is an open cargo that said it is doing an entry.
type QuienTiene struct {
	CargoID  int64     `json:"cargo"`
	KeyID    int64     `json:"keyId"`
	Llave    string    `json:"llave"`
	Purpose  string    `json:"purpose"`
	Since    time.Time `json:"since"`
	LastCall time.Time `json:"lastCall"`
}

// EstadoEntrada is what is known of an entry before anyone takes it.
type EstadoEntrada struct {
	Ramas  []RamaDeEntrada `json:"ramas"`
	Tienen []QuienTiene    `json:"tienen"`
	// SigueAbierto: when a person last said it is still open, though a
	// branch of it was merged.
	SigueAbierto *time.Time `json:"sigueAbierto,omitempty"`
}

// Integradas are its merged branches since a person last said it is
// still open, the latest first: none, nothing to confirm.
func (e EstadoEntrada) Integradas() []RamaDeEntrada {
	var out []RamaDeEntrada
	for _, r := range e.Ramas {
		if r.MergedAt != nil && (e.SigueAbierto == nil || r.MergedAt.After(*e.SigueAbierto)) {
			out = append(out, r)
		}
	}
	for i := 1; i < len(out); i++ { // few: insertion, latest first
		for j := i; j > 0 && out[j].MergedAt.After(*out[j-1].MergedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// EstadoEntradas is what is known of each entry: its branches, the open
// cargos in use that said they are doing it, and «Sigue abierto».
func (s *Store) EstadoEntradas(ctx context.Context, ids []int64) (map[int64]EstadoEntrada, error) {
	out := map[int64]EstadoEntrada{}
	if len(ids) == 0 {
		return out, nil
	}
	get := func(id int64) EstadoEntrada {
		e, ok := out[id]
		if !ok {
			e = EstadoEntrada{Ramas: []RamaDeEntrada{}, Tienen: []QuienTiene{}}
		}
		return e
	}
	rows, err := s.pool.Query(ctx, `SELECT entry_id, branch, merged_at, COALESCE(release_number, 0)
		FROM ruta_ramas WHERE entry_id = ANY($1) ORDER BY entry_id, created_at`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var r RamaDeEntrada
		if err := rows.Scan(&id, &r.Branch, &r.MergedAt, &r.Release); err != nil {
			rows.Close()
			return nil, err
		}
		e := get(id)
		e.Ramas = append(e.Ramas, r)
		out[id] = e
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT x.entry_id, x.id, x.key_id, x.name, x.purpose, x.started_at, x.last FROM (
			SELECT ce.entry_id, c.id, c.key_id, k.name, c.purpose, c.started_at,
				COALESCE((SELECT max(a.at) FROM agent_actions a WHERE a.cargo_id = c.id), c.started_at) AS last
			FROM cargo_entradas ce JOIN cargos c ON c.id = ce.cargo_id AND c.ended_at IS NULL
			JOIN agent_keys k ON k.id = c.key_id
			WHERE ce.entry_id = ANY($1)
		) x WHERE x.last > now() - make_interval(secs => $2)
		ORDER BY x.entry_id, x.started_at`, ids, CargoActivo.Seconds())
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var q QuienTiene
		if err := rows.Scan(&id, &q.CargoID, &q.KeyID, &q.Llave, &q.Purpose, &q.Since, &q.LastCall); err != nil {
			rows.Close()
			return nil, err
		}
		e := get(id)
		e.Tienen = append(e.Tienen, q)
		out[id] = e
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT id, sigue_abierto FROM ruta_entries WHERE id = ANY($1) AND sigue_abierto IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		e := get(id)
		e.SigueAbierto = &at
		out[id] = e
	}
	return out, rows.Err()
}

// DeclararEntradas notes that a cargo is doing these to-dos (of its
// organization, not archived): the others the cargo names are left out.
// It returns how many are new.
func (s *Store) DeclararEntradas(ctx context.Context, cargoID, orgID int64, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tag, err := s.pool.Exec(ctx, `INSERT INTO cargo_entradas (cargo_id, entry_id)
		SELECT $1, e.id FROM ruta_entries e
		WHERE e.id = ANY($2) AND e.org_id = $3 AND e.kind = 'pendiente' AND e.archived_at IS NULL
		ON CONFLICT DO NOTHING`, cargoID, ids, orgOr(orgID))
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// SigueAbierta notes that a person says a to-do is still open though a
// branch of it was merged: it leaves «¿Ya quedaron?» until another one is.
func (s *Store) SigueAbierta(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE ruta_entries SET sigue_abierto = now() WHERE id = $1 AND kind = 'pendiente'`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
