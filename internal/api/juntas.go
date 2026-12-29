package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- several branches tried together, in one copy (Ruta 409) ----

// appJuntas says which branches may be tried together, and those that are.
func (s *Server) appJuntas(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	v, err := s.Platform.JuntasOf(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, v)
}

// probarJuntas joins the branches a person chose in a temporary one, tests
// it and gives it a copy. Nothing is merged.
func (s *Server) probarJuntas(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in struct {
		Branches []string `json:"branches"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&in); err != nil {
		httpError(w, http.StatusBadRequest, i18n.M("say which branches"))
		return
	}
	got, err := s.Platform.JoinBranches(r.Context(), a, in.Branches, login)
	if err != nil {
		copiaError(w, err)
		return
	}
	anotarDetalle(r, "run", got.Run)
	writeJSON(w, got)
}

// dejarJuntas ends their run, their copy and their temporary branch.
func (s *Server) dejarJuntas(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	err := s.Platform.LeaveJoined(r.Context(), a, login)
	if errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, i18n.M("these branches are no longer tried together"))
		return
	}
	if err != nil {
		copiaError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
