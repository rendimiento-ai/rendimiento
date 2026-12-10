package api

import (
	"encoding/json"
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
	publishable := false
	if status.State == "passed" {
		if app, ok := s.routeApp(r); ok && app != nil && accessOf(r).Role(app) == store.MemberAdmin {
			publishable = s.Platform.CanApproveInternalPublication(app)
		}
	}
	writeJSON(w, struct {
		store.IntegrationStatus
		Publishable bool `json:"publishable,omitempty"`
	}{status, publishable})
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

func (s *Server) approveInternalPublication(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	source, err := s.Store.GetRun(r.Context(), id)
	if err != nil {
		httpError(w, http.StatusNotFound, "no such run")
		return
	}
	app, err := s.Store.GetAppByID(r.Context(), source.AppID)
	if err != nil || accessOf(r).Role(app) == "" {
		httpError(w, http.StatusNotFound, "no such run")
		return
	}
	if accessOf(r).Role(app) != store.MemberAdmin {
		httpError(w, http.StatusForbidden, "your role here does not allow this; ask an administrator")
		return
	}
	var body struct {
		CandidateID int64 `json:"candidateId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil || body.CandidateID <= 0 {
		httpError(w, http.StatusBadRequest, "a candidate run is required")
		return
	}
	run, err := s.Platform.ApproveInternalPublication(r.Context(), app, source, body.CandidateID, login)
	switch {
	case errors.Is(err, store.ErrIntegrationNotPublishable), errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusConflict, "the integration candidate is no longer ready for publication")
	case err != nil:
		s.Log.Warn("publish internal integration", "run", id, "err", err)
		httpError(w, http.StatusConflict, "the internal Git publication could not be completed")
	default:
		writeJSON(w, run)
	}
}
