package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Peldaños 3 (encargo 174, decision 306): what the app's Settings say of
// its rungs, what the olfato learns from, and what each run saved.

// PeldanosApp is an app's rung settings: the olfato (on unless a person
// turned it off) and the rungs set with «Apply» on a suggestion, by step
// id, which win over rendimiento.yaml's from:.
type PeldanosApp struct {
	Olfato  bool              `json:"olfato"`
	Ajustes map[string]string `json:"ajustes"`
	// Por is who changed them last, and when ("" and nil: nobody yet).
	Por         string     `json:"por,omitempty"`
	Actualizado *time.Time `json:"actualizado,omitempty"`
}

// RutaOlfato is a folder the branches that broke a step had changed: in
// how many of the step's failures on a branch, and in how many of its runs.
type RutaOlfato struct {
	Ruta     string `json:"ruta"`
	Fallas   int    `json:"fallas"`
	Corridas int    `json:"corridas"`
}

// OlfatoPaso is a step the olfato brought down to «Cada envío» on a run:
// the rung it would have run from (Desde), the folders of the branch that
// broke it before (Rutas), or the step that needed it (Por).
type OlfatoPaso struct {
	Paso  string       `json:"paso"`
	Desde int          `json:"desde"`
	Rutas []RutaOlfato `json:"rutas,omitempty"`
	Por   string       `json:"por,omitempty"`
}

// Ahorro is a run's machine time, in seconds: what its steps took
// (Corridos), and what running every step of it would have taken (Todo),
// with the median of each step that did not run.
type Ahorro struct {
	Corridos int `json:"corridos"`
	Todo     int `json:"todo"`
}

// PasoHist is one step that ran on one of an app's runs: the history the
// suggestions and the olfato read.
type PasoHist struct {
	RunID  int64
	Branch string
	Deploy bool
	Paso   string
	Kind   string
	Fallo  bool
	Seg    int
	// Archivos are the files the branch changed, when they are known
	// (ConArchivos): a run from before Peldaños 3 has none until they are
	// read again.
	Archivos    []string
	ConArchivos bool
	// Leido says its files were looked for, found or not (a list too long
	// or a commit the forja no longer has stays unknown): not asked again.
	Leido bool
}

// LeerPeldanosApp is the app's rung settings; an app nobody changed has
// the olfato on and no rungs set.
func (s *Store) LeerPeldanosApp(ctx context.Context, appID int64) (PeldanosApp, error) {
	out := PeldanosApp{Olfato: true, Ajustes: map[string]string{}}
	var raw []byte
	var at time.Time
	err := s.pool.QueryRow(ctx, `SELECT olfato, ajustes, por, actualizado FROM app_peldanos WHERE app_id = $1`, appID).
		Scan(&out.Olfato, &raw, &out.Por, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Actualizado = &at
	if err := json.Unmarshal(raw, &out.Ajustes); err != nil || out.Ajustes == nil {
		out.Ajustes = map[string]string{}
	}
	return out, nil
}

// PonerOlfato turns the app's olfato on or off.
func (s *Store) PonerOlfato(ctx context.Context, appID int64, on bool, por string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO app_peldanos (app_id, olfato, por) VALUES ($1, $2, $3)
		ON CONFLICT (app_id) DO UPDATE SET olfato = $2, por = $3, actualizado = now()`, appID, on, por)
	return err
}

// AjustarPeldano sets the rung step runs from (a from: value) in the app's
// Settings; an empty from takes the setting off, and rendimiento.yaml's
// from: counts again.
func (s *Store) AjustarPeldano(ctx context.Context, appID int64, step, from, por string) error {
	if from == "" {
		_, err := s.pool.Exec(ctx, `UPDATE app_peldanos SET ajustes = ajustes - $2, por = $3, actualizado = now() WHERE app_id = $1`, appID, step, por)
		return err
	}
	raw, err := json.Marshal(map[string]string{step: from})
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO app_peldanos (app_id, ajustes, por) VALUES ($1, $2, $3)
		ON CONFLICT (app_id) DO UPDATE SET ajustes = app_peldanos.ajustes || $2, por = $3, actualizado = now()`, appID, raw, por)
	return err
}

// GuardarArchivos records the files a branch's run changed against the
// default branch; complete is false when the forja cut the list short.
func (s *Store) GuardarArchivos(ctx context.Context, runID int64, files []string, complete bool) error {
	if files == nil {
		files = []string{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO run_archivos (run_id, archivos, completo) VALUES ($1, $2, $3)
		ON CONFLICT (run_id) DO UPDATE SET archivos = $2, completo = $3`, runID, files, complete)
	return err
}

// GuardarOlfato records the steps the olfato brought down on a run, in
// place of what an earlier pass of it recorded.
func (s *Store) GuardarOlfato(ctx context.Context, runID int64, pasos []OlfatoPaso) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM step_olfato WHERE run_id = $1`, runID); err != nil {
			return err
		}
		for _, p := range pasos {
			rutas, err := json.Marshal(p.Rutas)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO step_olfato (run_id, step_id, desde, rutas, por) VALUES ($1, $2, $3, $4, $5)`,
				runID, p.Paso, p.Desde, rutas, p.Por); err != nil {
				return err
			}
		}
		return nil
	})
}

// GuardarAhorro records a run's machine time and what running all of it
// would have taken.
func (s *Store) GuardarAhorro(ctx context.Context, runID int64, a Ahorro) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO run_ahorro (run_id, seg_corridos, seg_todo) VALUES ($1, $2, $3)
		ON CONFLICT (run_id) DO UPDATE SET seg_corridos = $2, seg_todo = $3`, runID, a.Corridos, a.Todo)
	return err
}

// olfatoYAhorro fills in a run's olfato and savings (GetRun).
func (s *Store) olfatoYAhorro(ctx context.Context, r *Run) error {
	var a Ahorro
	err := s.pool.QueryRow(ctx, `SELECT seg_corridos, seg_todo FROM run_ahorro WHERE run_id = $1`, r.ID).Scan(&a.Corridos, &a.Todo)
	switch {
	case err == nil:
		r.Ahorro = &a
	case !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	rows, err := s.pool.Query(ctx, `SELECT step_id, desde, rutas, por FROM step_olfato WHERE run_id = $1 ORDER BY step_id`, r.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p OlfatoPaso
		var rutas []byte
		if err := rows.Scan(&p.Paso, &p.Desde, &rutas, &p.Por); err != nil {
			return err
		}
		_ = json.Unmarshal(rutas, &p.Rutas)
		r.Olfato = append(r.Olfato, p)
	}
	return rows.Err()
}

// HistorialPasos is every step that ran (passed or failed) on the app's
// runs since a moment, oldest run first, with the files of the branch
// when they are known: what the suggestions and the olfato learn from.
// Internal publications are left out: they publish what a run tested.
func (s *Store) HistorialPasos(ctx context.Context, appID int64, since time.Time) ([]PasoHist, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id, r.branch, r.deploy, s.step_id, s.kind, s.status = 'failed',
			GREATEST(EXTRACT(EPOCH FROM (s.finished_at - s.started_at)), 0)::int,
			COALESCE(a.archivos, '{}'), COALESCE(a.completo, false), a.run_id IS NOT NULL
		FROM runs r JOIN steps s ON s.run_id = r.id LEFT JOIN run_archivos a ON a.run_id = r.id
		WHERE r.app_id = $1 AND r.created_at >= $2 AND r.event <> $3
			AND s.status IN ('succeeded', 'failed') AND s.started_at IS NOT NULL AND s.finished_at IS NOT NULL
		ORDER BY r.id, s.step_id`, appID, since, IntegrationPublicationEvent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PasoHist
	for rows.Next() {
		var h PasoHist
		if err := rows.Scan(&h.RunID, &h.Branch, &h.Deploy, &h.Paso, &h.Kind, &h.Fallo, &h.Seg, &h.Archivos, &h.ConArchivos, &h.Leido); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// RunsSinArchivos are the app's branch runs since a moment whose files are
// not known yet (runs from before Peldaños 3), those where a step failed
// first, then the newest: the olfato reads their files from the forja, a
// few at a time.
func (s *Store) RunsSinArchivos(ctx context.Context, appID int64, since time.Time, limit int) ([]*Run, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+runColsAs("r")+` FROM runs r
		WHERE r.app_id = $1 AND r.created_at >= $2 AND NOT r.deploy AND r.event <> $3
			AND r.status IN ('succeeded', 'failed')
			AND NOT EXISTS (SELECT 1 FROM run_archivos a WHERE a.run_id = r.id)
		ORDER BY EXISTS (SELECT 1 FROM steps s WHERE s.run_id = r.id AND s.status = 'failed') DESC, r.id DESC
		LIMIT $4`, appID, since, IntegrationPublicationEvent, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// runColsAs is runCols with each column named by table t ("r.id, …").
func runColsAs(t string) string {
	cols := strings.Split(runCols, ", ")
	for i := range cols {
		cols[i] = t + "." + cols[i]
	}
	return strings.Join(cols, ", ")
}

// ShaPrincipalAntes is the commit of the app's latest run of its default
// branch before a moment: what the default branch was when a branch ran
// then, to read the branch's files against it.
func (s *Store) ShaPrincipalAntes(ctx context.Context, appID int64, before time.Time) (string, error) {
	var sha string
	err := s.pool.QueryRow(ctx, `SELECT sha FROM runs WHERE app_id = $1 AND deploy AND created_at < $2 ORDER BY created_at DESC LIMIT 1`, appID, before).Scan(&sha)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return sha, err
}
