package api

import (
	"context"
	"net/http"
	"time"

	gh "github.com/rendimiento-ai/rendimiento/internal/github"

	"github.com/rendimiento-ai/rendimiento/internal/agentes"
	"github.com/rendimiento-ai/rendimiento/internal/externos"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// VistaExternos is «What leaves here» with what AI sees (encargo 120).
type VistaExternos struct {
	externos.Vista
	IA *AlcanceIA `json:"ia,omitempty"`
}

// AlcanceIA is what leaves to an AI: the model each of the platform's
// agents thinks with, the apps whose data does not leave, and the agent
// keys of a model outside, which do not see them.
type AlcanceIA struct {
	Agentes   []AgenteIA `json:"agentes"`
	SoloLocal []string   `json:"soloLocal"`
	Llaves    []LlaveIA  `json:"llaves"`
}

// AgenteIA is one of the platform's agents and its provider: local
// (nothing leaves), own or platform (the data goes to a model outside).
type AgenteIA struct {
	Agente    string `json:"agente"`
	Proveedor string `json:"proveedor"`
	Propio    bool   `json:"propio"` // its own choice, not the organization's
}

// LlaveIA is an active agent key and where its model runs.
type LlaveIA struct {
	Nombre string   `json:"nombre"`
	Modelo string   `json:"modelo"`
	Apps   []string `json:"apps"` // empty: every app it is allowed, but the local-only ones
}

// agentesIA are the agents that read an app's data, in the order shown.
var agentesIA = []string{agentes.Source, agentes.CoderSource, agentes.EstimateSource, agentes.AlDiaSource, agentes.PlaticaSource, agentes.SummarySource}

// alcanceIA is what leaves to an AI for the organization.
func (s *Server) alcanceIA(ctx context.Context, org int64) (*AlcanceIA, error) {
	set, err := s.Store.AISettingsOf(ctx, org)
	if err != nil {
		return nil, err
	}
	out := &AlcanceIA{Agentes: []AgenteIA{}, Llaves: []LlaveIA{}}
	for _, a := range agentesIA {
		p, propio := set.Provider, false
		if v := set.Agentes[a]; v != "" {
			p, propio = v, true
		}
		out.Agentes = append(out.Agentes, AgenteIA{Agente: a, Proveedor: p, Propio: propio})
	}
	if out.SoloLocal, err = s.Store.AppsSoloLocal(ctx, org); err != nil {
		return nil, err
	}
	if out.SoloLocal == nil {
		out.SoloLocal = []string{}
	}
	keys, err := s.Store.ListAgentKeys(ctx, org)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	for _, k := range keys {
		if !k.Usable(now) {
			continue
		}
		apps := k.Apps
		if apps == nil {
			apps = []string{}
		}
		out.Llaves = append(out.Llaves, LlaveIA{Nombre: k.Name, Modelo: k.Modelo, Apps: apps})
	}
	return out, nil
}

// getExternos is «What leaves here» on the Environment page (encargo 110,
// decision 269): each thing the platform talks to and where it goes. A
// platform that does not say (no cluster) answers an empty list.
func (s *Server) getExternos(w http.ResponseWriter, r *http.Request, _ string) {
	v := VistaExternos{Vista: externos.Vista{Dependencias: []externos.Dependencia{}}}
	if s.Externos != nil {
		v.Vista = s.Externos.Ver(r.Context())
	}
	if s.Store != nil {
		ia, err := s.alcanceIA(r.Context(), orgOf(r))
		if err != nil {
			s.Log.Warn("what AI sees", "err", err)
		}
		v.IA = ia
	}
	writeJSON(w, v)
}

// probarExternos runs the test: a pod in the builds' namespace tries each
// destination, and says which answered.
func (s *Server) probarExternos(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Externos == nil {
		httpError(w, http.StatusServiceUnavailable, "the test needs the cluster: this platform runs without one")
		return
	}
	if _, err := s.Externos.Probar(r.Context()); err != nil {
		httpError(w, http.StatusBadGateway, err.Error())
		return
	}
	s.getExternos(w, r, "")
}

// fuera is the mode «nothing external» (Fuera) on one address: nil when
// it may be used, or when the mode is off.
func (s *Server) fuera(ctx context.Context, id, address, variable string) error {
	if s.Fuera == nil || address == "" {
		return nil
	}
	return s.Fuera(ctx, id, address, variable)
}

// dentro answers 403 with the reason when the mode «nothing external»
// refuses address; false means the answer was written.
func (s *Server) dentro(w http.ResponseWriter, r *http.Request, id, address, variable string) bool {
	if err := s.fuera(r.Context(), id, address, variable); err != nil {
		httpError(w, http.StatusForbidden, err.Error())
		return false
	}
	return true
}

// githubAPI is GitHub's API address the platform uses.
func (s *Server) githubAPI() string {
	if s.GitHubAPI != "" {
		return s.GitHubAPI
	}
	return gh.APIBase
}
