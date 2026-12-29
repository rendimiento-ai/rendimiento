package api

import (
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
)

// putAppOpensPulls is whether rendimiento opens the pull request of each of
// the app's branches once it passes. Merging it stays a person's.
func (s *Server) putAppOpensPulls(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in struct {
		On bool `json:"on"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.Store.SetAppOpensPulls(r.Context(), a.ID, in.On); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app opens pull requests set", "app", a.Name, "on", in.On, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// appChoque is where a branch (?rama=) conflicts with the app's default
// branch, with the lines of each side. A collaborator's: it is the code.
func (s *Server) appChoque(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	branch := r.URL.Query().Get("rama")
	if branch == "" || branch == a.DefaultBranch {
		httpError(w, http.StatusBadRequest, i18n.M("say which branch"))
		return
	}
	got, err := s.Platform.ConflictOf(r.Context(), a, branch)
	if err != nil {
		httpError(w, http.StatusBadGateway, forja.Says(err))
		return
	}
	writeJSON(w, got)
}
