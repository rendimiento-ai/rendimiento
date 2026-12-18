package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// GitOps modes (encargo 157). Apagado writes nothing; Espejo writes each
// version the app deploys to its configuration repository, as a record:
// the cluster still follows rendimiento. In Git (Git manda, encargo 159)
// the repository decides: rendimiento makes what runs match it, and writes
// there first whatever it changes itself.
const (
	GitOpsApagado = "apagado"
	GitOpsEspejo  = "espejo"
	GitOpsGit     = "git"
)

// Forms of the configuration repository (encargo 160). Carpetas, the
// recommended one: one branch, a folder per environment. Ramas: a branch per
// environment. Repos: a repository per environment.
const (
	FormaCarpetas = "carpetas"
	FormaRamas    = "ramas"
	FormaRepos    = "repos"
)

// LugarGitOps is where one environment lives when the app's form is not
// carpetas and the default does not fit: its repository (repos) and branch.
// Empty fields take the default.
type LugarGitOps struct {
	Repo string `json:"repo,omitempty"`
	Rama string `json:"rama,omitempty"`
}

// AppGitOps is how an app keeps its configuration in git: the mode, the
// repository (owner/name on the app's forja, never the app's own) and its
// branch, and how the last write went.
type AppGitOps struct {
	AppID  int64  `json:"-"`
	Mode   string `json:"mode"`
	Repo   string `json:"repo"`
	Branch string `json:"branch"`
	Folder string `json:"folder"`
	// Forma is carpetas, ramas or repos; Lugares, where each environment
	// lives when it is not the default (encargo 160).
	Forma       string                 `json:"forma"`
	Lugares     map[string]LugarGitOps `json:"lugares,omitempty"`
	LastRelease *int64                 `json:"lastRelease,omitempty"`
	LastCommit  string                 `json:"lastCommit,omitempty"`
	LastError   string                 `json:"lastError,omitempty"`
	LastAt      *time.Time             `json:"lastAt,omitempty"`
	UpdatedBy   string                 `json:"updatedBy,omitempty"`
	// The last read of the repository in mode Git: the commit read, why it
	// could not be read or applied, and when.
	SyncCommit string     `json:"syncCommit,omitempty"`
	SyncError  string     `json:"syncError,omitempty"`
	SyncAt     *time.Time `json:"syncAt,omitempty"`
	// Renovate: Renovate also covers the configuration repository, for
	// the third-party images of each environment (encargo 161).
	Renovate bool `json:"renovate"`
}

// On reports whether rendimiento writes to the repository.
func (g AppGitOps) On() bool {
	return (g.Mode == GitOpsEspejo || g.Mode == GitOpsGit) && g.Repo != ""
}

// Manda reports whether the repository decides what runs (mode Git).
func (g AppGitOps) Manda() bool { return g.Mode == GitOpsGit && g.Repo != "" }

const gitopsCols = `app_id, mode, repo, branch, folder, last_release, last_commit, last_error, last_at, updated_by, sync_commit, sync_error, sync_at, forma, lugares, renovate`

func scanGitOps(row pgx.Row) (*AppGitOps, error) {
	var g AppGitOps
	err := row.Scan(&g.AppID, &g.Mode, &g.Repo, &g.Branch, &g.Folder, &g.LastRelease, &g.LastCommit, &g.LastError, &g.LastAt, &g.UpdatedBy, &g.SyncCommit, &g.SyncError, &g.SyncAt, &g.Forma, &g.Lugares, &g.Renovate)
	if g.Forma == "" {
		g.Forma = FormaCarpetas
	}
	return &g, err
}

// AppGitOps is the app's GitOps setting; an app that never set one is
// Apagado on main.
func (s *Store) AppGitOps(ctx context.Context, appID int64) (*AppGitOps, error) {
	g, err := scanGitOps(s.pool.QueryRow(ctx, `SELECT `+gitopsCols+` FROM app_gitops WHERE app_id = $1`, appID))
	if errors.Is(err, pgx.ErrNoRows) {
		return &AppGitOps{AppID: appID, Mode: GitOpsApagado, Branch: "main", Forma: FormaCarpetas}, nil
	}
	if err != nil {
		return nil, err
	}
	return g, nil
}

// AppsGitManda are the settings of the apps whose repository decides what
// runs (mode Git), for the loop that reads them.
func (s *Store) AppsGitManda(ctx context.Context) ([]*AppGitOps, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+gitopsCols+` FROM app_gitops WHERE mode = $1 AND repo <> '' ORDER BY app_id`, GitOpsGit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*AppGitOps
	for rows.Next() {
		g, err := scanGitOps(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// AppsGitOpsRenovate are the settings of the apps in mode Git whose
// configuration repository Renovate covers (encargo 161).
func (s *Store) AppsGitOpsRenovate(ctx context.Context) ([]*AppGitOps, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+gitopsCols+` FROM app_gitops WHERE mode = $1 AND repo <> '' AND renovate ORDER BY app_id`, GitOpsGit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*AppGitOps
	for rows.Next() {
		g, err := scanGitOps(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SetAppGitOpsRenovate switches Renovate in the configuration repository
// on or off (encargo 161). The app must have a setting already.
func (s *Store) SetAppGitOpsRenovate(ctx context.Context, appID int64, on bool, by string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE app_gitops SET renovate = $2, updated_by = $3, updated_at = now() WHERE app_id = $1`, appID, on, by)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// RecordGitSync keeps how a read of the repository went in mode Git: the
// commit read and why it could not be read or applied ("" when it was).
func (s *Store) RecordGitSync(ctx context.Context, appID int64, commit, errText string) error {
	_, err := s.pool.Exec(ctx, `UPDATE app_gitops SET sync_commit = CASE WHEN $2 = '' THEN sync_commit ELSE $2 END,
		sync_error = $3, sync_at = now() WHERE app_id = $1`, appID, commit, errText)
	return err
}

// SetAppGitOps keeps the app's GitOps setting. A new repository, branch or
// folder forgets the last write, which was somewhere else.
func (s *Store) SetAppGitOps(ctx context.Context, appID int64, mode, repo, branch, folder, by string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO app_gitops (app_id, mode, repo, branch, folder, updated_by, updated_at)
		VALUES ($1, $2, $3, $4, $6, $5, now())
		ON CONFLICT (app_id) DO UPDATE SET mode = $2, repo = $3, branch = $4, folder = $6, updated_by = $5, updated_at = now(),
			last_release = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.last_release END,
			last_commit = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.last_commit ELSE '' END,
			last_error = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.last_error ELSE '' END,
			last_at = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.last_at END,
			sync_commit = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.sync_commit ELSE '' END,
			sync_error = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.sync_error ELSE '' END`,
		appID, mode, repo, branch, by, folder)
	return err
}

// SetAppGitOpsForma keeps the app's form and where each environment lives
// (encargo 160). Like a new repository, a new form forgets the last write
// and the last read, which were somewhere else. The app must have a setting
// already (SetAppGitOps first).
func (s *Store) SetAppGitOpsForma(ctx context.Context, appID int64, forma string, lugares map[string]LugarGitOps) error {
	if forma == "" {
		forma = FormaCarpetas
	}
	if lugares == nil {
		lugares = map[string]LugarGitOps{}
	}
	_, err := s.pool.Exec(ctx, `UPDATE app_gitops SET forma = $2, lugares = $3,
			last_release = CASE WHEN forma = $2 AND lugares = $3 THEN last_release END,
			last_commit = CASE WHEN forma = $2 AND lugares = $3 THEN last_commit ELSE '' END,
			last_error = CASE WHEN forma = $2 AND lugares = $3 THEN last_error ELSE '' END,
			last_at = CASE WHEN forma = $2 AND lugares = $3 THEN last_at END,
			sync_commit = CASE WHEN forma = $2 AND lugares = $3 THEN sync_commit ELSE '' END,
			sync_error = CASE WHEN forma = $2 AND lugares = $3 THEN sync_error ELSE '' END
		WHERE app_id = $1`, appID, forma, lugares)
	return err
}

// RecordGitOpsWrite keeps how a write of a version went: the commit it made
// ("" when the files were already the same), or why it failed. A failure
// keeps the last commit that was made.
func (s *Store) RecordGitOpsWrite(ctx context.Context, appID, release int64, commit, errText string) error {
	if errText != "" {
		_, err := s.pool.Exec(ctx, `UPDATE app_gitops SET last_error = $2, last_at = now() WHERE app_id = $1`, appID, errText)
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE app_gitops SET last_release = $2,
		last_commit = CASE WHEN $3 = '' THEN last_commit ELSE $3 END, last_error = '', last_at = now() WHERE app_id = $1`,
		appID, release, commit)
	return err
}
