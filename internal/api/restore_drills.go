package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func (s *Server) restoreDrills(w http.ResponseWriter, r *http.Request, _ string) {
	out, err := s.Store.RestoreDrillStatuses(r.Context())
	if err != nil {
		s.Log.Error("read restore drill history", "err", err)
		httpError(w, http.StatusInternalServerError, "could not read restore drill history")
		return
	}
	writeJSON(w, out)
}

func (s *Server) restoreDrillTargets(w http.ResponseWriter, _ *http.Request, _ string) {
	names := []string{}
	if s.RestoreDrills != nil {
		for _, target := range s.RestoreDrills.Targets {
			names = append(names, target.App)
		}
	}
	writeJSON(w, names)
}

func (s *Server) restoreDrillResult(w http.ResponseWriter, r *http.Request, _ string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpError(w, http.StatusBadRequest, "bad restore drill id")
		return
	}
	result, err := s.Store.RestoreDrillResult(r.Context(), id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no such restore drill")
	case err != nil:
		s.Log.Error("read restore drill result", "err", err)
		httpError(w, http.StatusInternalServerError, "could not read restore drill result")
	default:
		writeJSON(w, struct {
			Result string `json:"result,omitempty"`
		}{Result: result})
	}
}

func (s *Server) queueRestoreDrill(w http.ResponseWriter, r *http.Request, login string) {
	if s.RestoreDrills == nil {
		httpError(w, http.StatusServiceUnavailable, "restore drills are disabled")
		return
	}
	var body struct {
		App *string `json:"app"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.App == nil {
		httpError(w, http.StatusBadRequest, "this database is not approved for restore drills")
		return
	}
	id, err := s.RestoreDrills.Queue(r.Context(), *body.App, login)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "this database is not approved for restore drills")
	case errors.Is(err, store.ErrRestoreDrillActive):
		httpError(w, http.StatusConflict, "a restore drill is already queued or running for this database")
	case err != nil:
		s.Log.Error("queue restore drill", "err", err)
		httpError(w, http.StatusInternalServerError, "could not queue a restore drill")
	default:
		writeJSONStatus(w, http.StatusAccepted, struct {
			ID int64 `json:"id"`
		}{ID: id})
	}
}
