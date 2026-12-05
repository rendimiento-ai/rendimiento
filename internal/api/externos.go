package api

import (
	"net/http"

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
