package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/platform"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ProteccionVista is how an app's default branch is protected, for its
// page (encargo 141).
type ProteccionVista struct {
	// Estado: "completa", "falta" (something is missing), "sin-reglas"
	// (the forja's plan allows no rules for the repository), "pendiente"
	// (not looked at yet) or "sin-forja" (its forja cannot say).
	Estado string `json:"estado"`
	// Proteccion is the last look, with what it found.
	Proteccion *store.Proteccion `json:"proteccion,omitempty"`
	// Regla: there is a rule to download and import (GitHub's ruleset).
	Regla bool `json:"regla"`
	// RulesetsURL is where the forja's rules are made (GitHub's page).
	RulesetsURL string `json:"rulesetsUrl,omitempty"`
	// AjustesURL is where the repository's visibility is changed, when its
	// plan allows no rules (GitHub's settings page).
	AjustesURL string `json:"ajustesUrl,omitempty"`
	// Git is the app's address through rendimiento (/git/<app>, encargo 115).
	Git string `json:"git"`
}

// proteccionVista is the app's view from its last look.
func (s *Server) proteccionVista(ctx context.Context, a *store.App, p *store.Proteccion, err error) ProteccionVista {
	if s.Platform == nil {
		return ProteccionVista{Estado: "sin-forja"}
	}
	v := ProteccionVista{Estado: "pendiente", Git: strings.TrimRight(s.Platform.Config.BaseURL, "/") + "/git/" + a.Name}
	switch {
	case errors.Is(err, platform.ErrProteccionSinForja):
		v.Estado = "sin-forja"
		return v
	case p != nil && p.SinReglas:
		v.Estado, v.Proteccion = "sin-reglas", p
		if _, _, ok := s.Platform.ReglaProteccion(a); ok {
			v.AjustesURL = "https://github.com/" + a.Repo + "/settings"
		}
		return v
	case p != nil && p.Completa():
		v.Estado, v.Proteccion = "completa", p
	case p != nil:
		v.Estado, v.Proteccion = "falta", p
	}
	if _, _, ok := s.Platform.ReglaProteccion(a); ok {
		v.Regla = true
		v.RulesetsURL = "https://github.com/" + a.Repo + "/settings/rules"
	}
	return v
}

// getProteccion is how the app's default branch is protected, at its last
// look.
func (s *Server) getProteccion(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	p, err := s.Store.Proteccion(r.Context(), a.ID)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if p == nil && a.InstallationID == 0 {
		err = platform.ErrProteccionSinForja
	}
	writeJSON(w, s.proteccionVista(r.Context(), a, p, err))
}

// revisarProteccion looks at the forja's rule again («Look again»).
func (s *Server) revisarProteccion(w http.ResponseWriter, r *http.Request, login string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	if s.Platform == nil {
		httpError(w, http.StatusServiceUnavailable, "the platform is not running here")
		return
	}
	p, err := s.Platform.RevisarProteccion(r.Context(), a)
	if err != nil && !errors.Is(err, platform.ErrProteccionSinForja) {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.Log.Info("protection looked at again", "app", a.Name, "by", login)
	writeJSON(w, s.proteccionVista(r.Context(), a, p, err))
}

// reglaProteccion downloads the rule to import in the forja for the app's
// branch (GitHub: Settings › Rules › Rulesets › Import a ruleset).
func (s *Server) reglaProteccion(w http.ResponseWriter, r *http.Request, _ string) {
	a := s.app(w, r)
	if a == nil {
		return
	}
	if s.Platform == nil {
		httpError(w, http.StatusNotFound, "this app's forja imports no rule")
		return
	}
	name, body, ok := s.Platform.ReglaProteccion(a)
	if !ok {
		httpError(w, http.StatusNotFound, "this app's forja imports no rule")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(body)
}

// sinProteger are the organization's apps the person sees whose default
// branch's rule, at its last look, misses something. An app whose forja's
// plan allows no rules is left out: nothing in rendimiento or the forja's
// rules can fix it, and its own page says so.
func (s *Server) sinProteger(ctx context.Context, org int64, acc store.AppAccess) []string {
	out := []string{}
	all, err := s.Store.Protecciones(ctx)
	if err != nil || len(all) == 0 {
		return out
	}
	apps, err := s.Store.ListAppsInOrg(ctx, org)
	if err != nil {
		return out
	}
	for _, a := range apps {
		if p, ok := all[a.ID]; ok && !p.Completa() && !p.SinReglas && acc.Sees(a.Name) {
			out = append(out, a.Name)
		}
	}
	return out
}
