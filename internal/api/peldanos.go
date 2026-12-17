package api

import (
	"net/http"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Peldaños 3 (encargo 174, decision 306): the app's rungs in its Settings,
// the suggestions from the steps' history, the olfato and the simulator.

// peldanosRoutes adds the routes of the rungs' Settings.
func (s *Server) peldanosRoutes(auth func(role, pattern string, h func(http.ResponseWriter, *http.Request, string))) {
	auth(store.MemberGuest, "GET /api/apps/{app}/peldanos", s.getPeldanos)
	auth(store.MemberCollaborator, "PUT /api/apps/{app}/peldanos/olfato", s.putOlfato)
	auth(store.MemberCollaborator, "PUT /api/apps/{app}/peldanos/ajustes/{step}", s.putAjustePeldano)
	auth(store.MemberGuest, "POST /api/apps/{app}/peldanos/simular", s.simularPeldanos)
}

// getPeldanos is the app's rung settings, the steps' history and its
// suggestions.
func (s *Server) getPeldanos(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	v, err := s.Platform.Peldanos(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// putOlfato turns the app's olfato on or off.
func (s *Server) putOlfato(w http.ResponseWriter, r *http.Request, login string) {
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
	if err := s.Store.PonerOlfato(r.Context(), a.ID, in.On, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app olfato set", "app", a.Name, "on", in.On, "by", login)
	anotarDetalle(r, "olfato", map[bool]string{true: "on", false: "off"}[in.On])
	v, err := s.Platform.Peldanos(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// putAjustePeldano sets the rung a step runs from in the app's Settings
// («Apply» on a suggestion); an empty from takes the setting off.
func (s *Server) putAjustePeldano(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	step := r.PathValue("step")
	var in struct {
		From string `json:"from"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.From != "" && spec.RungFrom(in.From) == 0 {
		httpError(w, http.StatusBadRequest, i18n.M("from must be push, review, ready or main"))
		return
	}
	if in.From != "" && !s.Platform.PasoDelPlan(a, step) {
		httpError(w, http.StatusBadRequest, i18n.M("the app has no step %s", step))
		return
	}
	if err := s.Store.AjustarPeldano(r.Context(), a.ID, step, in.From, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("app rung set", "app", a.Name, "step", step, "from", in.From, "by", login)
	anotarDetalle(r, "paso", step)
	v, err := s.Platform.Peldanos(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

// simularPeldanos is what a change to some folders would run at a rung.
func (s *Server) simularPeldanos(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in struct {
		Carpetas []string `json:"carpetas"`
		Peldano  int      `json:"peldano"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if spec.RungName(in.Peldano) == "" {
		httpError(w, http.StatusBadRequest, i18n.M("the rung must be 1 to 4"))
		return
	}
	if len(in.Carpetas) > 50 {
		in.Carpetas = in.Carpetas[:50]
	}
	sim, err := s.Platform.Simular(r.Context(), a, in.Carpetas, in.Peldano)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, sim)
}
