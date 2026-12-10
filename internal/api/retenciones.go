package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- Retenciones (encargo 143, Renovate 4) ----
//
// Whoever can see an app reads its retentions (its Caminos tab); a person
// who may merge holds a dependency back or lifts a retention, and gets the
// link of the branch that writes the rule into renovate.json.

// retencionesRoutes adds the routes of an app's retentions.
func (s *Server) retencionesRoutes(auth func(role, pattern string, h func(http.ResponseWriter, *http.Request, string))) {
	auth(store.MemberGuest, "GET /api/apps/{app}/retenciones", s.appRetenciones)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/retenciones", s.retener)
	auth(store.MemberCollaborator, "POST /api/apps/{app}/retenciones/{id}/levantar", s.levantarRetencion)
	auth(store.MemberGuest, "GET /api/runs/{id}/fijadas", s.runFijadas)
}

// runFijadas are the pins a branch's run adds without a retention: its
// page asks why each version is pinned.
func (s *Server) runFijadas(w http.ResponseWriter, r *http.Request, _ string) {
	run, _, ok := s.fixRunApp(w, r)
	if !ok {
		return
	}
	list, err := s.Store.FijadasDe(r.Context(), run.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{"fijadas": list})
}

func (s *Server) appRetenciones(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	list, err := s.Platform.Retenciones(r.Context(), a.ID, true)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if list == nil {
		list = []store.Retencion{}
	}
	writeJSON(w, map[string]any{"retenciones": list})
}

// RetenerIn is a retention as the page sends it: the date as 2006-01-02.
type RetenerIn struct {
	Dependencia    string `json:"dependencia"`
	Permitidas     string `json:"permitidas"`
	Retenida       string `json:"retenida"`
	Decision       string `json:"decision"`
	Razon          string `json:"razon"`
	Evidencia      string `json:"evidencia"`
	RunID          *int64 `json:"runId"`
	Revisar        string `json:"revisar"`
	RevisarFecha   string `json:"revisarFecha"`
	RevisarVersion string `json:"revisarVersion"`
}

// Retencion is the retention it asks for, decided by who: an error when
// its date cannot be read.
func (in RetenerIn) Retencion(who string) (store.Retencion, error) {
	r := store.Retencion{Dependencia: in.Dependencia, Permitidas: in.Permitidas, Retenida: in.Retenida, Decision: in.Decision,
		Razon: in.Razon, Evidencia: in.Evidencia, RunID: in.RunID, Revisar: in.Revisar, RevisarVersion: in.RevisarVersion, Quien: who}
	if d := strings.TrimSpace(in.RevisarFecha); d != "" && in.Revisar == store.RevisarFecha {
		t, err := time.Parse(time.DateOnly, d)
		if err != nil {
			return r, platform.RetencionInvalida(i18n.M("a retention looked at again on a date needs a date after today"))
		}
		r.RevisarFecha = &t
	}
	return r, nil
}

func (s *Server) retener(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var in RetenerIn
	if !readJSON(w, r, &in) {
		return
	}
	ret, err := in.Retencion(login)
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return
	}
	done, err := s.Platform.Retener(r.Context(), a, ret)
	switch {
	case errors.Is(err, store.ErrRetencionViva):
		httpError(w, http.StatusConflict, i18n.M("the dependency is already held; lift that retention first"))
		return
	case errors.As(err, new(platform.RetencionInvalida)):
		httpError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "retencion", done.ID)
	writeJSON(w, done)
}

func (s *Server) levantarRetencion(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		httpError(w, http.StatusBadRequest, i18n.M("this app has no such retention, or it was lifted already"))
		return
	}
	var in struct {
		Razon string `json:"razon"`
	}
	if r.ContentLength > 0 && !readJSON(w, r, &in) {
		return
	}
	done, err := s.Platform.LevantarRetencion(r.Context(), a, id, login, in.Razon)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, i18n.M("this app has no such retention, or it was lifted already"))
		return
	case errors.As(err, new(platform.RetencionInvalida)):
		httpError(w, http.StatusBadRequest, err.Error())
		return
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	anotarDetalle(r, "retencion", done.ID)
	writeJSON(w, done)
}
