package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// GitOps modes (encargo 157). Apagado writes nothing; Espejo writes each
// version the app deploys to its configuration repository, as a record:
// the cluster still follows rendimiento.
const (
	GitOpsApagado = "apagado"
	GitOpsEspejo  = "espejo"
)

// AppGitOps is how an app keeps its configuration in git: the mode, the
// repository (owner/name on the app's forja, never the app's own) and its
// branch, and how the last write went.
type AppGitOps struct {
	AppID       int64      `json:"-"`
	Mode        string     `json:"mode"`
	Repo        string     `json:"repo"`
	Branch      string     `json:"branch"`
	Folder      string     `json:"folder"`
	LastRelease *int64     `json:"lastRelease,omitempty"`
	LastCommit  string     `json:"lastCommit,omitempty"`
	LastError   string     `json:"lastError,omitempty"`
	LastAt      *time.Time `json:"lastAt,omitempty"`
	UpdatedBy   string     `json:"updatedBy,omitempty"`
}

// On reports whether rendimiento writes to the repository.
func (g AppGitOps) On() bool { return g.Mode == GitOpsEspejo && g.Repo != "" }

const gitopsCols = `app_id, mode, repo, branch, folder, last_release, last_commit, last_error, last_at, updated_by`

// AppGitOps is the app's GitOps setting; an app that never set one is
// Apagado on main.
func (s *Store) AppGitOps(ctx context.Context, appID int64) (*AppGitOps, error) {
	var g AppGitOps
	err := s.pool.QueryRow(ctx, `SELECT `+gitopsCols+` FROM app_gitops WHERE app_id = $1`, appID).
		Scan(&g.AppID, &g.Mode, &g.Repo, &g.Branch, &g.Folder, &g.LastRelease, &g.LastCommit, &g.LastError, &g.LastAt, &g.UpdatedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return &AppGitOps{AppID: appID, Mode: GitOpsApagado, Branch: "main"}, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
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
			last_at = CASE WHEN app_gitops.repo = $3 AND app_gitops.branch = $4 AND app_gitops.folder = $6 THEN app_gitops.last_at END`,
		appID, mode, repo, branch, by, folder)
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
