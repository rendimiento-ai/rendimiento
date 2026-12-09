package api

import (
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

func (s *Server) integrationStatus(w http.ResponseWriter, r *http.Request, _ string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	status, err := s.Store.IntegrationStatusForRun(r.Context(), id)
	if err != nil {
		httpError(w, http.StatusInternalServerError, "could not read the integration request")
		return
	}
	writeJSON(w, status)
}

func (s *Server) requestIntegrationTest(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	status, err := s.Platform.RequestIntegrationTest(r.Context(), id, login)
	var no *platform.NotApprovable
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "no such run")
	case err != nil:
		s.Log.Warn("request integration test", "run", id, "err", err)
		httpError(w, http.StatusInternalServerError, "could not request the integration test")
	default:
		writeJSON(w, status)
	}
}
