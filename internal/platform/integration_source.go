package platform

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"

	"github.com/rendimiento-ai/rendimiento/internal/pipeline"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ParseInternalGitOrigins reads the operator's per-app clone URLs. Public
// requests cannot supply or override them.
func ParseInternalGitOrigins(raw string) (map[int64]string, error) {
	if raw == "" {
		return nil, nil
	}
	var origins map[int64]string
	if err := json.Unmarshal([]byte(raw), &origins); err != nil {
		return nil, errors.New("INTERNAL_GIT_ORIGINS must be an object of app IDs and clone URLs")
	}
	for id, address := range origins {
		u, err := url.Parse(address)
		if id <= 0 || err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
			u.User != nil || u.Fragment != "" || u.RawQuery != "" {
			return nil, errors.New("INTERNAL_GIT_ORIGINS needs positive app IDs and HTTP clone URLs without credentials")
		}
	}
	return origins, nil
}

// ParseInternalGitRepositories accepts only explicit, absolute server paths.
func ParseInternalGitRepositories(raw string) (map[int64]string, error) {
	if raw == "" {
		return nil, nil
	}
	var repos map[int64]string
	if err := json.Unmarshal([]byte(raw), &repos); err != nil {
		return nil, errors.New("INTERNAL_GIT_REPOSITORIES must be an object of app IDs and bare Git paths")
	}
	for id, path := range repos {
		if id <= 0 || !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" {
			return nil, errors.New("INTERNAL_GIT_REPOSITORIES needs positive app IDs and absolute bare Git paths")
		}
	}
	return repos, nil
}

func (p *Platform) sourceForRun(ctx context.Context, app *store.App, run *store.Run) (pipeline.Source, context.Context, error) {
	src := pipeline.Source{SHA: run.SHA, Branch: run.Branch, Deploy: run.Deploy, App: app.Name}
	if run.Event != store.IntegrationPublicationEvent {
		src.Repo = p.cloneURL(ctx, app)
		return src, withInstallation(ctx, app), nil
	}
	src.Repo = p.Config.InternalGitOrigins[app.ID]
	if src.Repo == "" || !run.Deploy || !fullSHA.MatchString(run.SHA) || run.Branch != app.DefaultBranch {
		return pipeline.Source{}, ctx, errors.New("internal Git publication has no valid configured origin")
	}
	// Mask even an inherited forge installation so the executor sends no
	// GitHub, GitLab or other forge credentials to the internal Git server.
	return src, context.WithValue(ctx, installationKey{}, installation{}), nil
}
