package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// InfraNombre names the infrastructure where an app's name goes (the
// permissions' rules, the bitácora): an encargo about it has no app.
const InfraNombre = "infraestructura"

// InfraRepo is the repository an organization keeps its infrastructure in
// (the cluster's configuration): where the coding agent does the encargos
// that are of no app. An administrator chooses it.
type InfraRepo struct {
	OrgID          int64     `json:"-"`
	Repo           string    `json:"repo"`
	Forja          string    `json:"forja"`
	InstallationID int64     `json:"installation"`
	DefaultBranch  string    `json:"defaultBranch"`
	UpdatedBy      string    `json:"updatedBy"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// App is the repository as the coding agent's tools take one. It is not an
// app: it has no id, so no runs, releases or services.
func (r InfraRepo) App() *App {
	return &App{Name: InfraNombre, Repo: r.Repo, Forja: r.Forja, InstallationID: r.InstallationID, DefaultBranch: r.DefaultBranch, OrgID: r.OrgID}
}

// InfraRepoOf is an organization's infrastructure repository (ErrNotFound
// when nobody chose one).
func (s *Store) InfraRepoOf(ctx context.Context, orgID int64) (InfraRepo, error) {
	var r InfraRepo
	err := s.pool.QueryRow(ctx, `SELECT org_id, repo, forja, installation_id, default_branch, updated_by, updated_at FROM infra_repos WHERE org_id = $1`, orgOr(orgID)).
		Scan(&r.OrgID, &r.Repo, &r.Forja, &r.InstallationID, &r.DefaultBranch, &r.UpdatedBy, &r.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// SetInfraRepo keeps an administrator's choice of the repository; one with
// no name takes the choice back.
func (s *Store) SetInfraRepo(ctx context.Context, r InfraRepo) error {
	if r.Repo == "" {
		_, err := s.pool.Exec(ctx, `DELETE FROM infra_repos WHERE org_id = $1`, orgOr(r.OrgID))
		return err
	}
	if r.Forja == "" {
		r.Forja = ForjaGitHub
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO infra_repos (org_id, repo, forja, installation_id, default_branch, updated_by) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (org_id) DO UPDATE SET repo = $2, forja = $3, installation_id = $4, default_branch = $5, updated_by = $6, updated_at = now()`,
		orgOr(r.OrgID), r.Repo, r.Forja, r.InstallationID, r.DefaultBranch, r.UpdatedBy)
	return err
}

// SetEncargoInfra says a pending encargo nobody has is about the
// infrastructure, of no app: the estimator rates it again, unless a person
// chose who does it. One about a run is of the run's app, and stays there.
func (s *Store) SetEncargoInfra(ctx context.Context, id int64, who string) (Encargo, error) {
	return s.change(ctx, id, who, "infra", "", `UPDATE encargos SET infra = true, app = '', do_now = false, queue_pos = NULL,
		difficulty = NULL, estimate_micros = NULL, estimate_reason = '', estimated_at = NULL,
		route = CASE WHEN EXISTS (SELECT 1 FROM encargo_log WHERE encargo_id = $1 AND what = 'routed') THEN route ELSE '' END, updated_at = now()
		WHERE id = $1 AND status = 'pending' AND key_id IS NULL AND run_id IS NULL`, id)
}

// AllowsComentario reports whether the key may see a comment: AllowsEncargo,
// for the encargo it is about; one on a cargo, any key may.
func (k AgentKey) AllowsComentario(c Comentario) bool {
	return k.AllowsEncargo(Encargo{App: c.App, Infra: c.infra})
}

// AllowsEncargo reports whether the key may see and take an encargo: its
// app's, or one about the infrastructure when the key is not limited to
// some apps. One that says neither, any key may.
func (k AgentKey) AllowsEncargo(e Encargo) bool {
	if e.Infra {
		return len(k.Apps) == 0
	}
	return e.App == "" || k.AllowsApp(e.App)
}
