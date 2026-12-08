package api

import (
	"context"
	"net/http"

	gh "github.com/rendimiento-ai/rendimiento/internal/github"

	"github.com/rendimiento-ai/rendimiento/internal/externos"
)

// getExternos is «What leaves here» on the Environment page (encargo 110,
// decision 269): each thing the platform talks to and where it goes. A
// platform that does not say (no cluster) answers an empty list.
func (s *Server) getExternos(w http.ResponseWriter, r *http.Request, _ string) {
	if s.Externos == nil {
		writeJSON(w, externos.Vista{Dependencias: []externos.Dependencia{}})
		return
	}
	writeJSON(w, s.Externos.Ver(r.Context()))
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
