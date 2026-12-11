package api

import (
	"errors"
	"net/http"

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
