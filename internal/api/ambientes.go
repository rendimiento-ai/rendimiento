package api

import (
	"errors"
	"net/http"

	. "github.com/rendimiento-ai/rendimiento/internal/i18n" //nolint:revive // M marks messages for people
	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// AmbientesVista is an app's environments for its page (encargo 158): the
// ones before production as they run, in order, and production's
// release (nil before its first).
type AmbientesVista struct {
	Antes      []platform.EnvironmentState `json:"antes"`
	Produccion *store.Release              `json:"produccion,omitempty"`
	// ProduccionPasos are the steps of production's newest release, and
	// ProduccionCompleta whether it is done (verified, or not checked).
	ProduccionPasos    []platform.Paso `json:"produccionPasos,omitempty"`
	ProduccionCompleta bool            `json:"produccionCompleta"`
	ProduccionURL      string          `json:"produccionUrl,omitempty"`
}

// getAmbientes is the app's environments before production, and
// production, for the environment cards.
func (s *Server) getAmbientes(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	v := AmbientesVista{Antes: []platform.EnvironmentState{}}
	envs, err := s.Platform.Environments(r.Context(), a)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if envs != nil {
		v.Antes = envs
	}
	if rel, err := s.Store.LatestRelease(r.Context(), a.ID); err == nil {
		v.Produccion = rel
		v.ProduccionPasos, v.ProduccionCompleta = platform.PasosProduccion(rel)
		v.ProduccionURL = platform.SiteURL(rel.Spec)
	}
	writeJSON(w, v)
}

// promover carries a version of an environment to the next one, by digest
// and with its number: from the last before production, it is a
// production release.
func (s *Server) promover(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	var req struct {
		Number int64 `json:"number"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	env := r.PathValue("ambiente")
	got, err := s.Platform.Promote(r.Context(), a, env, req.Number, login)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, M("environment %s never ran version #%d", env, req.Number))
		return
	case errors.Is(err, platform.ErrNoEnvironment), errors.Is(err, platform.ErrNoNextEnvironment):
		httpError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, platform.ErrAlreadyPromoted):
		httpError(w, http.StatusConflict, err.Error())
		return
	case err != nil && got == nil:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	case err != nil:
		// Recorded, but its pre-deploy task or the deploy failed: the
		// release says why.
		httpError(w, http.StatusConflict, M("#%d was recorded in %s but not deployed: %s", got.Number, got.Ambiente, err.Error()))
		return
	}
	s.Log.Info("promote", "app", a.Name, "number", req.Number, "from", env, "to", got.Ambiente, "by", login)
	writeJSON(w, got)
}
