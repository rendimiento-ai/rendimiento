package api

import (
	"io"
	"net"
	"net/http"
)

// rutasGeneral registers the routes of general: what no topic owns:
// health, the search and the web UI.
func (s *Server) rutasGeneral(r *rutas) {
	r.publica("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		// The window of rendimiento for Windows follows the version inside
		// it; only this computer is told, not the internet.
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil && net.ParseIP(host).IsLoopback() && s.Version != "" {
			w.Header().Set("X-Rendimiento-Version", s.Version)
		}
		io.WriteString(w, "ok")
	})
	s.buscarRoutes(r)
	// The web UI answers everything else.
	r.publica("/", s.ui().ServeHTTP)
}
