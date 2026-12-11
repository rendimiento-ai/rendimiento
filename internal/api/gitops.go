package api

import (
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/api/v1alpha1"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people

	"github.com/rendimiento-ai/rendimiento/internal/gitops"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// GitOpsVista is where an app keeps its configuration in git, for its
// Settings (encargo 157): the setting, how the last write went, and the
// version running now.
type GitOpsVista struct {
	store.AppGitOps
	// Live is the number of the version running now (0 before the first).
	Live int64 `json:"live"`
	// Desvio are the fields changed by hand in each environment, in Git
	// manda mode (encargo 159), by environment.
	Desvio map[string][]v1alpha1.Desvio `json:"desvio,omitempty"`
}

func (s *Server) gitopsVista(r *http.Request, a *store.App) (*GitOpsVista, error) {
	g, err := s.Store.AppGitOps(r.Context(), a.ID)
	if err != nil {
		return nil, err
	}
	v := &GitOpsVista{AppGitOps: *g}
	if s.Platform != nil {
		if rel, err := s.Platform.LiveRelease(r.Context(), a); err == nil {
			v.Live = rel.Number
		}
		if g.Manda() {
			if d := s.Platform.Desvios(r.Context(), a); len(d) > 0 {
				v.Desvio = d
			}
		}
	}
	return v, nil
}

// getGitOps is the app's GitOps setting and its last write.
func (s *Server) getGitOps(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	v, err := s.gitopsVista(r, a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// putGitOps keeps where the app writes its configuration: the mode, the
// repository (never the app's own), the branch and the folder.
func (s *Server) putGitOps(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in struct {
		Mode   string `json:"mode"`
		Repo   string `json:"repo"`
		Branch string `json:"branch"`
		Folder string `json:"folder"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	mode, repo, branch, folder, err := gitops.Clean(a.Repo, in.Mode, in.Repo, in.Branch, in.Folder)
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Another app's repository: a write on its branch would start its
	// pipeline, and on its main branch deploy it.
	if repo != "" {
		others, err := s.Store.AppsForRepo(r.Context(), repo)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if len(others) > 0 {
			httpError(w, http.StatusBadRequest, gitops.ErrAppRepo.Error())
			return
		}
	}
	if err := s.Store.SetAppGitOps(r.Context(), a.ID, mode, repo, branch, folder, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app gitops set", "app", a.Name, "mode", mode, "repo", repo, "branch", branch, "folder", folder, "by", login)
	if s.Platform != nil {
		s.Platform.MarcarGit(r.Context(), a) // Git manda: changes by hand are reported, not put back
		if mode == store.GitOpsGit {
			s.Platform.LeerGitManda(repo) // its first sync, now
		}
	}
	v, err := s.gitopsVista(r, a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// exportGitOps writes the version running now to the configuration
// repository («Write to git now»).
func (s *Server) exportGitOps(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	if s.Platform == nil {
		httpError(w, http.StatusServiceUnavailable, "the platform is not running here")
		return
	}
	_, err := s.Platform.ExportGitOps(r.Context(), a)
	switch {
	case errors.Is(err, platform.ErrGitOpsOff), errors.Is(err, platform.ErrNoLiveRelease):
		httpError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		// The write failed: the view says why (lastError), as the page
		// shows it after an automatic write.
		s.Log.Warn("gitops: export", "app", a.Name, "by", login, "err", err)
	default:
		s.Log.Info("gitops: exported", "app", a.Name, "by", login)
	}
	v, verr := s.gitopsVista(r, a)
	if verr != nil {
		httpError(w, http.StatusInternalServerError, verr.Error())
		return
	}
	writeJSON(w, v)
}

// GitPlanVista is what a configuration repository asks for against what
// runs (Git manda, encargo 159): the changes, how many would be made
// (porActualizar: 0 means they match) and the files that cannot be used.
type GitPlanVista struct {
	*platform.PlanGit
	PorActualizar int `json:"porActualizar"`
}

// vistaPreviaGit says what Git manda would change: with the repository in
// the query (repo, branch, folder) before it is saved, or the saved one.
func (s *Server) vistaPreviaGit(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	q := r.URL.Query()
	var (
		pl  *platform.PlanGit
		err error
	)
	if q.Get("repo") != "" {
		_, repo, branch, folder, cerr := gitops.Clean(a.Repo, store.GitOpsGit, q.Get("repo"), q.Get("branch"), q.Get("folder"))
		if cerr != nil {
			httpError(w, http.StatusBadRequest, cerr.Error())
			return
		}
		pl, err = s.Platform.PlanGitDe(r.Context(), a, repo, branch, folder)
	} else {
		pl, err = s.Platform.PlanGit(r.Context(), a)
	}
	switch {
	case errors.Is(err, platform.ErrGitOpsOff):
		httpError(w, http.StatusConflict, err.Error())
	case err != nil:
		httpError(w, http.StatusBadGateway, M("the configuration repository could not be read: %s", err.Error()))
	default:
		writeJSON(w, GitPlanVista{PlanGit: pl, PorActualizar: pl.PorActualizar()})
	}
}

// sincronizarGit reads the configuration repository now and applies it
// («Sync now»), in Git manda mode.
func (s *Server) sincronizarGit(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	pl, err := s.Platform.SyncGit(r.Context(), a)
	switch {
	case errors.Is(err, platform.ErrNotGitManda):
		httpError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		httpError(w, http.StatusBadGateway, M("the configuration repository could not be read: %s", err.Error()))
		return
	}
	s.Log.Info("gitmanda: synced by hand", "app", a.Name, "by", login, "commit", pl.Commit, "changes", pl.PorActualizar())
	writeJSON(w, GitPlanVista{PlanGit: pl, PorActualizar: pl.PorActualizar()})
}

// regresarDesvio puts back what git says in an environment where something
// was changed by hand («Go back to git»).
func (s *Server) regresarDesvio(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	env := r.PathValue("ambiente")
	if err := s.Platform.Regresar(r.Context(), a, env); err != nil {
		s.desvioError(w, err)
		return
	}
	s.Log.Info("gitmanda: back to git", "app", a.Name, "ambiente", env, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// guardarDesvio opens a pull request in the configuration repository that
// keeps what was changed by hand («Save to git»).
func (s *Server) guardarDesvio(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil || !s.platformHere(w) {
		return
	}
	env := r.PathValue("ambiente")
	url, err := s.Platform.GuardarEnGit(r.Context(), a, env, login)
	if err != nil {
		s.desvioError(w, err)
		return
	}
	s.Log.Info("gitmanda: pull request to keep a change by hand", "app", a.Name, "ambiente", env, "by", login, "url", url)
	writeJSON(w, map[string]string{"url": url})
}

func (s *Server) desvioError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, platform.ErrNoEnvironment):
		httpError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, platform.ErrNotGitManda), errors.Is(err, platform.ErrSinDesvio), errors.Is(err, platform.ErrNoGuardable):
		httpError(w, http.StatusConflict, err.Error())
	default:
		httpError(w, http.StatusInternalServerError, err.Error())
	}
}

func (s *Server) platformHere(w http.ResponseWriter) bool {
	if s.Platform == nil {
		httpError(w, http.StatusServiceUnavailable, "the platform is not running here")
		return false
	}
	return true
}
