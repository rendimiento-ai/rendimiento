package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// ---- The platform's security agent (encargo 170, Seguridad 5) ----
//
// Whoever can see an organization's apps reads its advisories and the apps
// each one affects, with their states and the total cost. A person who may
// merge every affected app sends agents to fix them all, and presses
// «Deploy to all now»: these are routes of a person's session, and no MCP
// tool does either, so an agent never presses it. An administrator sets an
// advisory aside, or asks the agent to look now.

func (s *Server) seguridadAgenteRoutes(auth func(role, pattern string, h func(http.ResponseWriter, *http.Request, string))) {
	auth(store.MemberGuest, "GET /api/seguridad/avisos", s.avisosSeguridad)
	auth(store.MemberCollaborator, "POST /api/seguridad/avisos/{id}/mandar", s.mandarSeguridad)
	auth(store.MemberCollaborator, "POST /api/seguridad/avisos/{id}/desplegar", s.desplegarSeguridad)
	auth(store.MemberAdmin, "POST /api/seguridad/avisos/{id}/descartar", s.descartarSeguridad)
	auth(store.MemberAdmin, "POST /api/seguridad/vigilar", s.vigilarSeguridad)
}

// agenteSeguridad is the security agent: the one the platform runs, or one
// that crosses only what is kept (no OSV), for a test or a platform that
// does not run the agents.
func (s *Server) agenteSeguridad() *agentes.Seguridad {
	if s.Seguridad != nil {
		return s.Seguridad
	}
	return &agentes.Seguridad{Store: s.Store, Est: s.estimador(), Lang: s.AgentLang, Log: s.Log}
}

// AvisoSeguridadView is an advisory as its page shows it: the apps the
// reader can see, and whether they may send agents and deploy (they may
// merge every affected app).
type AvisoSeguridadView struct {
	store.SegAviso
	Puede bool `json:"puede"`
	// Listas is how many apps' branches passed: what «Deploy to all now»
	// integrates.
	Listas int `json:"listas"`
	// Retenidas is how many affected apps hold the package back.
	Retenidas int `json:"retenidas"`
}

// avisosSeguridad lists the organization's advisories (?todos=1: the last
// 30 days' too), each with the apps the reader sees.
func (s *Server) avisosSeguridad(w http.ResponseWriter, r *http.Request, _ string) {
	list, err := s.Store.AvisosSeguridad(r.Context(), orgOf(r), r.URL.Query().Get("todos") == "1")
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	acc := accessOf(r)
	out := []AvisoSeguridadView{}
	for _, a := range list {
		v := AvisoSeguridadView{SegAviso: a, Puede: true}
		v.Apps = []store.SegApp{}
		todas := true
		for _, x := range a.Apps {
			role := acc.RoleOn(x.App)
			if role == "" {
				todas = false
				continue
			}
			if !puedeIntegrar(role) {
				v.Puede = false
			}
			v.Apps = append(v.Apps, x)
			if x.Estado == store.SegAppLista {
				v.Listas++
			}
			if x.RetencionID != nil {
				v.Retenidas++
			}
		}
		if len(a.Apps) > 0 && len(v.Apps) == 0 {
			continue // none of its apps is the reader's
		}
		v.Puede = v.Puede && todas && (a.Estado == store.SegAbierto || a.Estado == store.SegMandado)
		out = append(out, v)
	}
	writeJSON(w, out)
}

// avisoParaActuar is the advisory of the path's {id} when the reader may
// merge every app it affects (404 otherwise: it is not theirs to act on).
func (s *Server) avisoParaActuar(w http.ResponseWriter, r *http.Request) (store.SegAviso, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusNotFound, "no such advisory")
		return store.SegAviso{}, false
	}
	a, err := s.Store.AvisoSeguridad(r.Context(), orgOf(r), id)
	if err != nil {
		httpError(w, http.StatusNotFound, "no such advisory")
		return a, false
	}
	acc := accessOf(r)
	for _, x := range a.Apps {
		if !puedeIntegrar(acc.RoleOn(x.App)) {
			httpError(w, http.StatusNotFound, "no such advisory")
			return a, false
		}
	}
	return a, true
}

// mandarSeguridad opens one encargo per affected app, each on its own
// branch, and says what they would cost in all.
func (s *Server) mandarSeguridad(w http.ResponseWriter, r *http.Request, login string) {
	a, ok := s.avisoParaActuar(w, r)
	if !ok {
		return
	}
	m, err := s.agenteSeguridad().Mandar(r.Context(), orgOf(r), a.ID, login)
	switch {
	case errors.Is(err, store.ErrEncargoState):
		httpError(w, http.StatusConflict, i18n.M("this vulnerability is closed or set aside"))
	case err != nil:
		httpError(w, http.StatusInternalServerError, err.Error())
	default:
		s.Log.Info("security: agents sent", "aviso", a.Aviso, "encargos", len(m.Encargos), "by", login)
		writeJSON(w, m)
	}
}

// desplegarSeguridad integrates at once every affected app's branch that
// passed. Only a person's session reaches it: agents have no such tool.
func (s *Server) desplegarSeguridad(w http.ResponseWriter, r *http.Request, login string) {
	a, ok := s.avisoParaActuar(w, r)
	if !ok {
		return
	}
	integrar := s.Integrar
	if integrar == nil {
		if s.Platform == nil {
			httpError(w, http.StatusServiceUnavailable, "no platform to deploy with")
			return
		}
		integrar = s.Platform.Integrar
	}
	out, err := s.agenteSeguridad().Desplegar(r.Context(), orgOf(r), a.ID, login, integrar)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("security: deploy to all now", "aviso", a.Aviso, "apps", len(out), "by", login)
	writeJSON(w, map[string]any{"desplegadas": out})
}

// descartarSeguridad sets an advisory aside, with why.
func (s *Server) descartarSeguridad(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		Razon string `json:"razon"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Razon = strings.TrimSpace(in.Razon)
	if in.Razon == "" {
		httpError(w, http.StatusBadRequest, i18n.M("say why it does not apply"))
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err := s.Store.DescartarAviso(r.Context(), orgOf(r), id, login, in.Razon); err != nil {
		httpError(w, http.StatusNotFound, "no such advisory")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// vigilarSeguridad has the agent look at the advisories now.
func (s *Server) vigilarSeguridad(w http.ResponseWriter, r *http.Request, _ string) {
	n, err := s.agenteSeguridad().Vigilar(r.Context())
	if err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, map[string]int{"nuevos": n})
}
