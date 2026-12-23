package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/infra"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// The infrastructure agent on the Environment page (Ruta 203): what it saw
// on its last look, the action it would take with its reason, and what it
// did. Reading is for the platform's people; a mode, a look now, a yes or
// a «not now» are an administrator's.

// AgenteInfraVista is what the page shows of the agent.
type AgenteInfraVista struct {
	// Disponible: the platform runs on a cluster (the agent reads it).
	Disponible bool                  `json:"disponible"`
	Ajuste     store.AjusteInfra     `json:"ajuste"`
	Modos      []string              `json:"modos"`
	Hallazgos  []store.HallazgoInfra `json:"hallazgos"`
	Hechos     []store.HechoInfra    `json:"hechos"`
	// Fuentes say what it can read here: memory needs metrics-server, the
	// disks a metrics store with node-exporter.
	Disco bool `json:"disco"`
}

func (s *Server) agenteInfraVista(r *http.Request) (AgenteInfraVista, error) {
	ctx := r.Context()
	v := AgenteInfraVista{Disponible: s.Infra != nil, Modos: store.InfraModos, Hallazgos: []store.HallazgoInfra{}, Hechos: []store.HechoInfra{}}
	var err error
	if v.Ajuste, err = s.Store.GetAjusteInfra(ctx); err != nil {
		return v, err
	}
	if v.Hallazgos, err = s.Store.HallazgosInfra(ctx); err != nil {
		return v, err
	}
	if v.Hechos, err = s.Store.HechosInfra(ctx, 20); err != nil {
		return v, err
	}
	if s.Infra != nil {
		v.Disco = s.Infra.Fuentes.MetricsURL != ""
	}
	return v, nil
}

func (s *Server) getAgenteInfra(w http.ResponseWriter, r *http.Request, _ string) {
	v, err := s.agenteInfraVista(r)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, v)
}

func (s *Server) putAgenteInfra(w http.ResponseWriter, r *http.Request, login string) {
	var in struct {
		Modo string `json:"modo"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if !slices.Contains(store.InfraModos, in.Modo) {
		httpError(w, http.StatusBadRequest, "the mode is mirar, pedir or solo")
		return
	}
	if _, err := s.Store.SetModoInfra(r.Context(), in.Modo, login); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Log.Info("the infrastructure agent's mode changed", "mode", in.Modo, "by", login)
	s.getAgenteInfra(w, r, login)
}

// mirarAgenteInfra is a look now, and what it saw.
func (s *Server) mirarAgenteInfra(w http.ResponseWriter, r *http.Request, login string) {
	if s.Infra == nil {
		httpError(w, http.StatusServiceUnavailable, "the infrastructure agent reads a cluster, and this platform has none")
		return
	}
	if err := s.Infra.Mirar(r.Context()); err != nil {
		s.Log.Warn("the infrastructure agent could not see everything", "err", err)
	}
	s.getAgenteInfra(w, r, login)
}

// hacerAgenteInfra is an administrator's yes to a finding's action.
func (s *Server) hacerAgenteInfra(w http.ResponseWriter, r *http.Request, login string) {
	if s.Infra == nil {
		httpError(w, http.StatusServiceUnavailable, "the infrastructure agent reads a cluster, and this platform has none")
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "which finding?")
		return
	}
	aj, err := s.Store.GetAjusteInfra(r.Context())
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if aj.Modo == store.InfraMirar {
		httpError(w, http.StatusConflict, "the agent only looks now: choose another mode to let it act")
		return
	}
	hecho, err := s.Infra.Hacer(r.Context(), id, login)
	switch {
	case errors.Is(err, store.ErrNotFound):
		httpError(w, http.StatusNotFound, "that finding went by itself or was already taken care of")
		return
	case errors.Is(err, infra.ErrSinAccion):
		httpError(w, http.StatusConflict, err.Error())
		return
	case err != nil && hecho.ID == 0:
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// A failed action is kept too: the page shows it in what the agent did.
	s.getAgenteInfra(w, r, login)
}

func (s *Server) noAhoraAgenteInfra(w http.ResponseWriter, r *http.Request, login string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "which finding?")
		return
	}
	if err := s.Store.NoAhoraInfra(r.Context(), id, time.Now().Add(infra.NoAhora), login); errors.Is(err, store.ErrNotFound) {
		httpError(w, http.StatusNotFound, "that finding went by itself or was already taken care of")
		return
	} else if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.getAgenteInfra(w, r, login)
}

// infraEsperando are the findings that wait for a platform administrator,
// for «Para usted» (none for anybody else): an action's yes, unless the
// agent only looks; and a disk running out of room, which only a person
// frees, whatever the mode.
func (s *Server) infraEsperando(r *http.Request, login string) []store.HallazgoInfra {
	out := []store.HallazgoInfra{}
	if s.Infra == nil {
		return out
	}
	ctx := r.Context()
	if role, err := s.Store.MemberRole(ctx, store.DefaultOrg, login); err != nil || role != store.MemberAdmin {
		return out
	}
	aj, err := s.Store.GetAjusteInfra(ctx)
	if err != nil {
		return out
	}
	hs, err := s.Store.HallazgosInfra(ctx)
	if err != nil {
		return out
	}
	now := time.Now()
	for _, h := range hs {
		if h.NoAhoraHasta != nil && h.NoAhoraHasta.After(now) {
			continue // set aside
		}
		if h.Tipo != infra.TipoDisco && (h.Accion == "" || aj.Modo == store.InfraMirar || (h.Segura && aj.Modo == store.InfraSolo)) {
			continue // nothing to do, or it only looks, or it does it by itself
		}
		out = append(out, h)
	}
	return out
}
