package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
)

// ---- several branches tried together (Ruta 409) ----

// JuntasEvent is the run of several branches joined to be tried together.
const JuntasEvent = "juntas"

// JuntasDesde is where the numbers of their copies start: a copy is known
// by its pull request's number, and no repository has this many.
const JuntasDesde = 900000

// EsJuntas says whether a copy's number is that of several branches joined.
func EsJuntas(number int) bool { return number > JuntasDesde }

// Why a branch was left out (JuntasRama.Out).
const (
	JuntasChocaMain = "main"  // it conflicts with the default branch
	JuntasChocaOtra = "other" // it conflicts with one that is in (With)
	JuntasCambio    = "moved" // its last commit did not pass yet, or it is gone
)

// JuntasRama is one of the branches asked for.
type JuntasRama struct {
	Branch string `json:"branch"`
	Pull   int    `json:"pull,omitempty"`
	Title  string `json:"title,omitempty"`
	SHA    string `json:"sha"`
	// Out is why it was left out ("": it is in), and With the branch it
	// conflicts with.
	Out  string `json:"out,omitempty"`
	With string `json:"with,omitempty"`
}

// Juntas are several branches joined in a temporary one.
type Juntas struct {
	ID      int64
	AppID   int64
	RunID   int64
	Rama    string
	SHA     string
	Ramas   []JuntasRama
	Por     string
	Creada  time.Time
	Cerrada *time.Time
}

// Number is its copy's.
func (j Juntas) Number() int { return JuntasDesde + int(j.ID) }

// Dentro are the branches that are in.
func (j Juntas) Dentro() []JuntasRama {
	var out []JuntasRama
	for _, r := range j.Ramas {
		if r.Out == "" {
			out = append(out, r)
		}
	}
	return out
}

const juntasCols = `id, app_id, run_id, rama, sha, ramas, por, creada, cerrada`

func scanJuntas(row pgx.Row) (Juntas, error) {
	var j Juntas
	err := row.Scan(&j.ID, &j.AppID, &j.RunID, &j.Rama, &j.SHA, &j.Ramas, &j.Por, &j.Creada, &j.Cerrada)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

// CrearJuntas queues the run of several branches joined and records them.
// The app must have none open.
func (s *Store) CrearJuntas(ctx context.Context, j *Juntas, run *Run, steps []pipeline.Step) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := createRun(ctx, tx, run, steps); err != nil {
			return err
		}
		j.RunID = run.ID
		return tx.QueryRow(ctx, `INSERT INTO juntas (app_id, run_id, rama, sha, ramas, por) VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, creada`, j.AppID, j.RunID, j.Rama, j.SHA, j.Ramas, j.Por).Scan(&j.ID, &j.Creada)
	})
}

// JuntasDe are the open ones of an app (ErrNotFound: none).
func (s *Store) JuntasDe(ctx context.Context, appID int64) (Juntas, error) {
	return scanJuntas(s.pool.QueryRow(ctx, `SELECT `+juntasCols+` FROM juntas WHERE app_id = $1 AND cerrada IS NULL`, appID))
}

// JuntasDeRun are those a run tests, open or not.
func (s *Store) JuntasDeRun(ctx context.Context, runID int64) (Juntas, error) {
	return scanJuntas(s.pool.QueryRow(ctx, `SELECT `+juntasCols+` FROM juntas WHERE run_id = $1`, runID))
}

// JuntasAbiertas are every app's open ones.
func (s *Store) JuntasAbiertas(ctx context.Context) ([]Juntas, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+juntasCols+` FROM juntas WHERE cerrada IS NULL ORDER BY id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Juntas, error) { return scanJuntas(r) })
}

// CerrarJuntas records that their copy and temporary branch are gone.
func (s *Store) CerrarJuntas(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE juntas SET cerrada = now() WHERE id = $1 AND cerrada IS NULL`, id)
	return err
}
