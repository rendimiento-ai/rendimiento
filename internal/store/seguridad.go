package store

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/rendimiento-ai/rendimiento/internal/revision"
)

// ---- The security review of each run (encargo 167, Seguridad 2) ----
//
// A run keeps its review (its findings, what was and was not looked at,
// whether it stops the deploy). A person lets a finding that stops it
// through with a pass: who, when and why stay written, like a retention;
// lifting it keeps it, with who and when, and the finding stops again.

// ErrPaseVivo is a second live pass for the same finding.
var ErrPaseVivo = errors.New("this finding already has a pass")

// GuardarRevision keeps a run's review (again: the newest stays).
func (s *Store) GuardarRevision(ctx context.Context, runID, appID int64, r revision.Revision) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO run_seguridad (run_id, app_id, revision, detenida) VALUES ($1, $2, $3, $4)
		ON CONFLICT (run_id) DO UPDATE SET revision = EXCLUDED.revision, detenida = EXCLUDED.detenida, created_at = now()`,
		runID, appID, r, r.Detenida)
	return err
}

// RevisionDe is a run's review: ErrNotFound when it has none.
func (s *Store) RevisionDe(ctx context.Context, runID int64) (*revision.Revision, error) {
	var r revision.Revision
	err := s.pool.QueryRow(ctx, `SELECT revision FROM run_seguridad WHERE run_id = $1`, runID).Scan(&r)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// RevisionReciente is the newest review of an app's runs on branch, and its
// run: ErrNotFound when none has one.
func (s *Store) RevisionReciente(ctx context.Context, appID int64, branch string) (*revision.Revision, int64, error) {
	var r revision.Revision
	var runID int64
	err := s.pool.QueryRow(ctx, `SELECT s.revision, s.run_id FROM run_seguridad s JOIN runs r ON r.id = s.run_id
		WHERE s.app_id = $1 AND r.branch = $2 ORDER BY s.run_id DESC LIMIT 1`, appID, branch).Scan(&r, &runID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	return &r, runID, nil
}

// Detenida is an app whose default branch's newest review stops its deploy.
type Detenida struct {
	App      string `json:"app"`
	RunID    int64  `json:"runId"`
	Detienen int    `json:"detienen"`
}

// AppsDetenidas are the apps of an organization whose default branch's
// newest review stops the deploy (the bell asks a person about them).
func (s *Store) AppsDetenidas(ctx context.Context, orgID int64) ([]Detenida, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (a.id) a.name, s.run_id, s.detenida, s.revision
		FROM run_seguridad s JOIN runs r ON r.id = s.run_id JOIN apps a ON a.id = s.app_id
		WHERE a.org_id = $1 AND r.branch = a.default_branch
		ORDER BY a.id, s.run_id DESC`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Detenida{}
	for rows.Next() {
		var d Detenida
		var stops bool
		var r revision.Revision
		if err := rows.Scan(&d.App, &d.RunID, &stops, &r); err != nil {
			return nil, err
		}
		if stops {
			d.Detienen = len(r.Detienen())
			out = append(out, d)
		}
	}
	return out, rows.Err()
}

// DejarPasar keeps a person's pass on a finding: ErrPaseVivo when it has
// one already.
func (s *Store) DejarPasar(ctx context.Context, appID int64, runID *int64, huella, titulo, razon, por string) (revision.Pase, error) {
	var p revision.Pase
	err := s.pool.QueryRow(ctx, `INSERT INTO pases_seguridad (app_id, huella, titulo, razon, por, run_id) VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, huella, titulo, razon, por, created_at`, appID, huella, titulo, strings.TrimSpace(razon), por, runID).
		Scan(&p.ID, &p.Huella, &p.Titulo, &p.Reason, &p.Por, &p.Cuando)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return p, ErrPaseVivo
	}
	return p, err
}

// PaseSeguridad is a pass as its list shows it: lifted ones say who and
// when.
type PaseSeguridad struct {
	revision.Pase
	RunID        *int64  `json:"runId,omitempty"`
	LevantadoPor string  `json:"levantadoPor,omitempty"`
	Levantado    *string `json:"levantado,omitempty"`
}

// PasesDe are an app's passes, the newest first: the live ones, or all.
func (s *Store) PasesDe(ctx context.Context, appID int64, levantados bool) ([]PaseSeguridad, error) {
	q := `SELECT id, huella, titulo, razon, por, created_at, run_id, levantado_por, to_char(levantado_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM pases_seguridad WHERE app_id = $1`
	if !levantados {
		q += ` AND levantado_at IS NULL`
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY id DESC`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PaseSeguridad{}
	for rows.Next() {
		var p PaseSeguridad
		if err := rows.Scan(&p.ID, &p.Huella, &p.Titulo, &p.Reason, &p.Por, &p.Cuando, &p.RunID, &p.LevantadoPor, &p.Levantado); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PasesVivos are an app's live passes, as the review reads them.
func (s *Store) PasesVivos(ctx context.Context, appID int64) ([]revision.Pase, error) {
	list, err := s.PasesDe(ctx, appID, false)
	if err != nil {
		return nil, err
	}
	out := make([]revision.Pase, len(list))
	for i, p := range list {
		out[i] = p.Pase
	}
	return out, nil
}

// LevantarPase lifts a live pass: ErrNotFound when the app has none with
// that id.
func (s *Store) LevantarPase(ctx context.Context, appID, id int64, por string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE pases_seguridad SET levantado_at = now(), levantado_por = $3
		WHERE id = $1 AND app_id = $2 AND levantado_at IS NULL`, id, appID, por)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
