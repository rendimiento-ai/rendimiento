package api

import (
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/platform"
)

// Pasos a pedido (encargo 173): «Run now» on a step that waits, and
// «Ready to integrate» on a branch's run. Both routes need a collaborator
// of the app, the people who can merge it (puedeIntegrar).

// correrPaso runs a waiting step of a branch's run now.
func (s *Server) correrPaso(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	paso := r.PathValue("step")
	run, err := s.Platform.PedirPaso(r.Context(), id, paso, login)
	var no *platform.NoPedible
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		anotarDetalle(r, "paso", paso)
		writeJSON(w, run)
	}
}

// listaRun climbs a branch's run to «Ready to integrate» without an
// approval: what waited for it runs now.
func (s *Server) listaRun(w http.ResponseWriter, r *http.Request, login string) {
	id, ok := s.runID(w, r)
	if !ok {
		return
	}
	_, err := s.Platform.ListaRama(r.Context(), id, login)
	var no *platform.NoPedible
	switch {
	case errors.As(err, &no):
		httpError(w, http.StatusConflict, no.Why)
		return
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	run, err := s.Store.GetRun(r.Context(), id)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, run)
}
