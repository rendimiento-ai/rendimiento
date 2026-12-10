package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- Policies (encargo 116) ----
//
// A branch's run keeps who said yes to it (each person once), and what the
// app's policies decided for it; once rendimiento merges it, the release
// that carries it says which policy let it out and who approved. A release
// with no merge of rendimiento's behind it, of an app with policies, was
// let out another way (merged on the forja itself): it says so.

// RunPolitica is what the policies decided for a run's commit, and who
// said yes to it.
type RunPolitica struct {
	spec.PolicyDecision
	ApprovedBy []string `json:"approvedBy,omitempty"`
}

// ReleasePolitica is one change a release carried and what let it out, or
// (Outside) a release that came out with no merge of rendimiento's.
type ReleasePolitica struct {
	RunID  int64  `json:"runId,omitempty"`
	Branch string `json:"branch,omitempty"`
	spec.PolicyDecision
	ApprovedBy []string `json:"approvedBy,omitempty"`
	// Outside: the release's commit reached the default branch another way
	// (merged on the forja, a push), so no policy decided it.
	Outside bool `json:"outside,omitempty"`
}

// AprobarRun writes down a person's yes to a run's commit: the first is
// also the run's ApprovedBy; each person counts once.
func (s *Store) AprobarRun(ctx context.Context, runID int64, who string) error {
	if _, err := s.pool.Exec(ctx, `INSERT INTO run_aprobaciones (run_id, quien) VALUES ($1, $2) ON CONFLICT DO NOTHING`, runID, who); err != nil {
		return err
	}
	return s.ApproveRun(ctx, runID, who)
}

// CopiarAprobaciones carries the yeses given to a run over to another of
// the same change (the commit rendimiento made joining a conflict).
func (s *Store) CopiarAprobaciones(ctx context.Context, from, to int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO run_aprobaciones (run_id, quien, created_at)
		SELECT $2, quien, created_at FROM run_aprobaciones WHERE run_id = $1 ON CONFLICT DO NOTHING`, from, to)
	return err
}

// AprobacionesDe are the people who said yes to a run's commit, first
// first. A run approved before policies has its ApprovedBy only.
func (s *Store) AprobacionesDe(ctx context.Context, runID int64) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT quien FROM (
			SELECT quien, created_at FROM run_aprobaciones WHERE run_id = $1
			UNION SELECT approved_by, '-infinity'::timestamptz FROM runs WHERE id = $1 AND approved_by <> ''
				AND NOT EXISTS (SELECT 1 FROM run_aprobaciones WHERE run_id = $1 AND quien = runs.approved_by)
		) a ORDER BY created_at, quien`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var who string
		if err := rows.Scan(&who); err != nil {
			return nil, err
		}
		out = append(out, who)
	}
	return out, rows.Err()
}

// GuardarPoliticaRun keeps what the policies decided for a run's commit
// (decided again, it replaces the earlier decision until it is merged).
func (s *Store) GuardarPoliticaRun(ctx context.Context, runID, appID int64, d spec.PolicyDecision) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO run_politica (run_id, app_id, decision) VALUES ($1, $2, $3)
		ON CONFLICT (run_id) DO UPDATE SET decision = EXCLUDED.decision, updated_at = now() WHERE run_politica.merged_at IS NULL`,
		runID, appID, d)
	return err
}

// PoliticaDeRun is what the policies decided for a run's commit, with who
// said yes; ok is false when they never decided it (the app has none).
func (s *Store) PoliticaDeRun(ctx context.Context, runID int64) (rp RunPolitica, ok bool, err error) {
	err = s.pool.QueryRow(ctx, `SELECT decision FROM run_politica WHERE run_id = $1`, runID).Scan(&rp.PolicyDecision)
	if errors.Is(err, pgx.ErrNoRows) {
		return rp, false, nil
	}
	if err != nil {
		return rp, false, err
	}
	rp.ApprovedBy, err = s.AprobacionesDe(ctx, runID)
	return rp, err == nil, err
}

// PoliticaIntegrada writes down that rendimiento merged the run's commit
// under its decision, for the release that carries it.
func (s *Store) PoliticaIntegrada(ctx context.Context, runID int64, at time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE run_politica SET merged_at = $2 WHERE run_id = $1 AND merged_at IS NULL`, runID, at)
	return err
}

// PoliticasDeVersion writes down, on a new release, the changes it
// carries (the runs rendimiento merged up to built, when its run started,
// that no release carried yet) and what let each out, and returns them.
// With none, outside says whether to write that the release came out
// another way.
func (s *Store) PoliticasDeVersion(ctx context.Context, appID, releaseID, number int64, built time.Time, outside bool) ([]ReleasePolitica, error) {
	rows, err := s.pool.Query(ctx, `UPDATE run_politica p SET release_number = $2
		FROM runs r WHERE r.id = p.run_id AND p.app_id = $1 AND p.merged_at IS NOT NULL AND p.merged_at <= $3 AND p.release_number IS NULL
		RETURNING p.run_id, r.branch, p.decision`, appID, number, built)
	if err != nil {
		return nil, err
	}
	var out []ReleasePolitica
	for rows.Next() {
		var rp ReleasePolitica
		if err := rows.Scan(&rp.RunID, &rp.Branch, &rp.PolicyDecision); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, rp)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].ApprovedBy, err = s.AprobacionesDe(ctx, out[i].RunID); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		if !outside {
			return nil, nil
		}
		out = []ReleasePolitica{{Outside: true}}
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO release_politicas (release_id, detalle) VALUES ($1, $2)
		ON CONFLICT (release_id) DO NOTHING`, releaseID, out)
	return out, err
}

// ReleasePoliticas is what let a release out (none: it was not decided by
// policies).
func (s *Store) ReleasePoliticas(ctx context.Context, releaseID int64) ([]ReleasePolitica, error) {
	var out []ReleasePolitica
	err := s.pool.QueryRow(ctx, `SELECT detalle FROM release_politicas WHERE release_id = $1`, releaseID).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return out, err
}

// ReleasesPoliticas is what let each of some releases out, by release id.
func (s *Store) ReleasesPoliticas(ctx context.Context, ids []int64) (map[int64][]ReleasePolitica, error) {
	rows, err := s.pool.Query(ctx, `SELECT release_id, detalle FROM release_politicas WHERE release_id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64][]ReleasePolitica{}
	for rows.Next() {
		var id int64
		var d []ReleasePolitica
		if err := rows.Scan(&id, &d); err != nil {
			return nil, err
		}
		out[id] = d
	}
	return out, rows.Err()
}
