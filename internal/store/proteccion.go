package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Proteccion is the last look at how an app's default branch is
// protected on its forja (encargo 141): whether a change must come
// through a pull request, whether rendimiento's check must pass, and
// whether a force-push and deleting the branch are blocked. Error says
// why the last look could not be made; the rest is then the look before.
// SinReglas: the forja's plan allows no rules for the repository at all.
type Proteccion struct {
	AppID     int64     `json:"-"`
	Pull      bool      `json:"pull"`
	Check     bool      `json:"check"`
	NoForzar  bool      `json:"noForzar"`
	NoBorrar  bool      `json:"noBorrar"`
	SinReglas bool      `json:"sinReglas,omitempty"`
	Error     string    `json:"error,omitempty"`
	Revisada  time.Time `json:"revisada"`
}

// Completa reports whether all of it is there.
func (p Proteccion) Completa() bool { return p.Pull && p.Check && p.NoForzar && p.NoBorrar }

const proteccionCols = `app_id, pull, check_ok, no_forzar, no_borrar, sin_reglas, error, revisada`

func scanProteccion(row pgx.Row) (*Proteccion, error) {
	var p Proteccion
	if err := row.Scan(&p.AppID, &p.Pull, &p.Check, &p.NoForzar, &p.NoBorrar, &p.SinReglas, &p.Error, &p.Revisada); err != nil {
		return nil, err
	}
	return &p, nil
}

// GuardarProteccion keeps a look at an app's branch.
func (s *Store) GuardarProteccion(ctx context.Context, p Proteccion) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO app_proteccion (`+proteccionCols+`) VALUES ($1, $2, $3, $4, $5, false, '', now())
		ON CONFLICT (app_id) DO UPDATE SET pull = $2, check_ok = $3, no_forzar = $4, no_borrar = $5, sin_reglas = false, error = '', revisada = now()`,
		p.AppID, p.Pull, p.Check, p.NoForzar, p.NoBorrar)
	return err
}

// ProteccionFallo keeps why a look could not be made, and the look before.
func (s *Store) ProteccionFallo(ctx context.Context, appID int64, why string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO app_proteccion (app_id, error, revisada) VALUES ($1, $2, now())
		ON CONFLICT (app_id) DO UPDATE SET error = $2, revisada = now()`, appID, why)
	return err
}

// ProteccionSinReglas keeps a look that found the forja's plan allows no
// rules for the repository: nothing is protected, and nothing can be yet.
func (s *Store) ProteccionSinReglas(ctx context.Context, appID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO app_proteccion (`+proteccionCols+`) VALUES ($1, false, false, false, false, true, '', now())
		ON CONFLICT (app_id) DO UPDATE SET pull = false, check_ok = false, no_forzar = false, no_borrar = false, sin_reglas = true, error = '', revisada = now()`, appID)
	return err
}

// Proteccion is the last look at an app's branch (ErrNotFound before the
// first).
func (s *Store) Proteccion(ctx context.Context, appID int64) (*Proteccion, error) {
	p, err := scanProteccion(s.pool.QueryRow(ctx, `SELECT `+proteccionCols+` FROM app_proteccion WHERE app_id = $1`, appID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

// Protecciones is the last look at every app's branch, by app.
func (s *Store) Protecciones(ctx context.Context) (map[int64]Proteccion, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+proteccionCols+` FROM app_proteccion`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Proteccion{}
	for rows.Next() {
		p, err := scanProteccion(rows)
		if err != nil {
			return nil, err
		}
		out[p.AppID] = *p
	}
	return out, rows.Err()
}
