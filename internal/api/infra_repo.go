package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Encargos about the infrastructure are of no app: they are done in the
// repository the organization keeps its cluster's configuration in, which
// an administrator chooses here. What is written there reaches every app,
// so only an administrator asks for one, sends it or answers about it;
// whoever sees the organization's encargos may read them.

// mayInfra says whether the person may act on the encargos about the
// infrastructure.
func mayInfra(r *http.Request) bool { return accessOf(r).OrgRole == store.MemberAdmin }

// getInfraRepo is the infrastructure's repository, empty when nobody chose
// one.
func (s *Server) getInfraRepo(w http.ResponseWriter, r *http.Request, _ string) {
	v, err := s.Store.InfraRepoOf(r.Context(), orgOf(r))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// putInfraRepo keeps the repository an administrator chose, once
// rendimiento could read its branch; with no repository, it takes the
// choice back. An app's repository is refused: an encargo there is that
// app's, with its runs to test it.
func (s *Server) putInfraRepo(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		Forja        string `json:"forja"`
		Installation int64  `json:"installation"`
		Repo         string `json:"repo"`
		Branch       string `json:"defaultBranch"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Repo, in.Branch = strings.TrimSpace(in.Repo), strings.TrimSpace(in.Branch)
	v := store.InfraRepo{OrgID: orgOf(r), Repo: in.Repo, Forja: in.Forja, InstallationID: in.Installation, DefaultBranch: in.Branch, UpdatedBy: login}
	if in.Repo != "" {
		if in.Branch == "" {
			httpError(w, http.StatusBadRequest, "say the repository's default branch")
			return
		}
		if !s.repoAllowed(w, r, login, in.Forja, in.Installation, in.Repo) {
			return
		}
		apps, err := s.Store.AppsForRepo(r.Context(), in.Repo)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if len(apps) > 0 {
			httpError(w, http.StatusConflict, "that repository is an app's: choose that app on the encargo instead")
			return
		}
		if _, err := s.Platform.Repos().BranchSHA(r.Context(), in.Installation, in.Repo, in.Branch); err != nil {
			httpError(w, http.StatusBadGateway, M("rendimiento could not read the branch %s of %s: %s", in.Branch, in.Repo, forja.Says(err)))
			return
		}
	}
	if err := s.Store.SetInfraRepo(r.Context(), v); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("infrastructure repository set", "repo", in.Repo, "branch", in.Branch, "by", login)
	s.getInfraRepo(w, r, login)
}
