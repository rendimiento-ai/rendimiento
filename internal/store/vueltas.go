package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/vueltas"
)

// ---- conflicts and rounds before a merge, kept to be measured (encargo 183) ----

// migracionVueltas is the migration this is kept since: when it was applied
// tells a zero from what nobody was writing down yet.
const migracionVueltas = "migrations/20261220T1820_choques_medidos.sql"

// What resolved a conflict between a branch and the default one.
const (
	ResueltoLineas   = "lineas"   // both sides only added lines, and rendimiento joined them
	ResueltoSintaxis = "sintaxis" // rendimiento merged the files by their syntax
	ResueltoAgente   = "agente"   // an agent merged the default branch and resolved it
	ResueltoPersona  = "persona"  // a person did
)

// GuardarChoqueResuelto keeps what resolved a branch's conflict with the
// default branch (metodo, one of Resuelto…) and in which files. sha is the
// commit that resolved it: the merge on the branch. Saving the same commit
// again replaces its method and files, and keeps when it was first saved.
func (s *Store) GuardarChoqueResuelto(ctx context.Context, appID int64, rama, sha, metodo string, archivos []string) error {
	if !slices.Contains([]string{ResueltoLineas, ResueltoSintaxis, ResueltoAgente, ResueltoPersona}, metodo) {
		return fmt.Errorf("unknown way to resolve a conflict: %q", metodo)
	}
	if archivos == nil {
		archivos = []string{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO choques_resueltos (app_id, rama, sha, metodo, archivos) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (app_id, rama, sha) DO UPDATE SET metodo = EXCLUDED.metodo, archivos = EXCLUDED.archivos`,
		appID, rama, sha, metodo, archivos)
	return err
}

// GuardarChoqueVisto keeps that a branch's commit conflicted with the
// default branch, and in which files (none: only the conflict is known).
// The first time it was seen stays; files learned later are added.
func (s *Store) GuardarChoqueVisto(ctx context.Context, appID int64, rama, sha string, archivos []string) error {
	if archivos == nil {
		archivos = []string{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO choques_vistos (app_id, rama, sha, archivos) VALUES ($1, $2, $3, $4)
		ON CONFLICT (app_id, rama, sha) DO UPDATE SET archivos =
			ARRAY(SELECT DISTINCT f FROM unnest(choques_vistos.archivos || EXCLUDED.archivos) AS f ORDER BY f)`,
		appID, rama, sha, archivos)
	return err
}

// GuardarIntegrada keeps when a branch went into the default one, with its
// head then. Told twice (rendimiento, then the forja's webhook), the first
// stays.
func (s *Store) GuardarIntegrada(ctx context.Context, appID int64, rama, sha string, cuando time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO ramas_integradas (app_id, rama, sha, cuando) VALUES ($1, $2, $3, $4)
		ON CONFLICT DO NOTHING`, appID, rama, sha, cuando)
	return err
}

// SetRunBase keeps the last commit of the default branch a branch's run
// holds. Only the first answer is kept: once the branch is merged, the forja
// would name the branch's own commit.
func (s *Store) SetRunBase(ctx context.Context, runID int64, sha string) error {
	_, err := s.pool.Exec(ctx, `UPDATE runs SET base_main = $2 WHERE id = $1 AND base_main = ''`, runID, sha)
	return err
}

// RunBase is what SetRunBase kept of a run ("" when nothing).
func (s *Store) RunBase(ctx context.Context, runID int64) (string, error) {
	var sha string
	err := s.pool.QueryRow(ctx, `SELECT base_main FROM runs WHERE id = $1`, runID).Scan(&sha)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return sha, err
}

// DatosVueltas reads what vueltas.Medir measures of an app: what happened
// since desde, the days counted in tz.
func (s *Store) DatosVueltas(ctx context.Context, appID int64, desde time.Time, tz *time.Location) (vueltas.Datos, error) {
	var d vueltas.Datos
	err := s.pool.QueryRow(ctx, `SELECT GREATEST(a.created_at, m.applied_at), a.created_at,
			EXISTS (SELECT 1 FROM choques_resueltos r WHERE r.app_id = a.id)
		FROM apps a, schema_migrations m WHERE a.id = $1 AND m.name = $2`, appID, migracionVueltas).Scan(&d.Desde, &d.Creada, &d.HayMetodos)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	// The merge before the period says where the first one's rounds start and
	// how long after it came: they are read from further back.
	rows, err := s.pool.Query(ctx, `SELECT rama, sha, cuando FROM ramas_integradas WHERE app_id = $1 ORDER BY cuando, rama`, appID)
	if err != nil {
		return d, err
	}
	if d.Integradas, err = pgx.CollectRows(rows, pgx.RowToStructByPos[vueltas.Integrada]); err != nil {
		return d, err
	}
	rows, err = s.pool.Query(ctx, `SELECT r.branch, r.sha, r.status = 'succeeded', r.created_at, r.finished_at, r.base_main
		FROM runs r WHERE r.app_id = $1 AND NOT r.deploy AND r.event <> $3 AND r.started_at IS NOT NULL
			AND r.branch IN (SELECT rama FROM ramas_integradas WHERE app_id = $1 AND cuando >= $2)
		ORDER BY r.id`, appID, desde, IntegrationCandidateEvent)
	if err != nil {
		return d, err
	}
	if d.Ejecuciones, err = pgx.CollectRows(rows, pgx.RowToStructByPos[vueltas.Ejecucion]); err != nil {
		return d, err
	}
	rows, err = s.pool.Query(ctx, `SELECT rama, archivos, cuando FROM choques_vistos WHERE app_id = $1 AND cuando >= $2 ORDER BY cuando`, appID, desde)
	if err != nil {
		return d, err
	}
	if d.Choques, err = pgx.CollectRows(rows, pgx.RowToStructByPos[vueltas.Choque]); err != nil {
		return d, err
	}
	rows, err = s.pool.Query(ctx, `SELECT metodo, cuando FROM choques_resueltos WHERE app_id = $1 AND cuando >= $2 ORDER BY cuando`, appID, desde)
	if err != nil {
		return d, err
	}
	if d.Resueltos, err = pgx.CollectRows(rows, pgx.RowToStructByPos[vueltas.Resuelto]); err != nil {
		return d, err
	}
	// A step's time is from its start to its end, as everywhere (see
	// DuracionesDePasos); one carried over from another run takes none.
	rows, err = s.pool.Query(ctx, `SELECT to_char(st.started_at AT TIME ZONE $3, 'YYYY-MM-DD'),
			COALESCE(SUM(EXTRACT(EPOCH FROM st.finished_at - st.started_at)) FILTER (WHERE NOT r.deploy), 0)::float8 / 60,
			COALESCE(SUM(EXTRACT(EPOCH FROM st.finished_at - st.started_at)) FILTER (WHERE r.deploy), 0)::float8 / 60
		FROM runs r JOIN steps st ON st.run_id = r.id
		WHERE r.app_id = $1 AND st.started_at >= $2 AND st.finished_at > st.started_at
		GROUP BY 1 ORDER BY 1`, appID, desde, tz.String())
	if err != nil {
		return d, err
	}
	d.Minutos, err = pgx.CollectRows(rows, pgx.RowToStructByPos[vueltas.Minutos])
	return d, err
}
