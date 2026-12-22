package api

import (
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
)

// traerMain brings the default branch into an open branch and tests it
// (Ruta 363). The person was asked before, on the page: it writes a merge
// commit on a branch that may be someone else's. A conflict answers with its
// files, and the branch is as it was.
func (s *Server) traerMain(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var req struct {
		Branch string `json:"branch"`
		SHA    string `json:"sha"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Branch == "" || req.SHA == "" {
		httpError(w, http.StatusBadRequest, i18n.M("say which branch, and the commit you saw"))
		return
	}
	anotarDetalle(r, "branch", req.Branch)
	got, err := s.Platform.TraerMain(r.Context(), a, req.Branch, req.SHA)
	var no *platform.TraerNo
	switch {
	case errors.As(err, &no) && len(no.Files) > 0:
		writeJSON(w, map[string]any{"conflicts": no.Files}) // an answer, not a failure: nothing was written
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case err != nil:
		httpError(w, http.StatusBadGateway, forja.Says(err))
	default:
		anotarDetalle(r, "sha", got.SHA)
		writeJSON(w, got)
	}
}
