package api

import (
	"net/http"

	"github.com/rendimiento-ai/rendimiento/instalar"
)

// rutasInstalacion registers the routes of instalacion: installing
// rendimiento.
func (s *Server) rutasInstalacion(r *rutas) {
	r.publica("GET /instalar", func(w http.ResponseWriter, _ *http.Request) {
		// curl -fsSL https://rendimiento.ai/instalar | sh
		w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
		_, _ = w.Write(instalar.Script)
	})
	r.publica("GET /api/setup/status", s.setupStatus)
	r.publica("GET /api/setup/github", s.setupStart)
	r.publica("GET /api/setup/github/callback", s.setupCallback)
	// Installing with GitLab or Bitbucket (internal/api/instalar.go).
	r.publica("POST /api/setup/token", s.setupToken)
	r.publica("POST /api/setup/gitlab", s.setupGitLab)
	r.publica("POST /api/setup/bitbucket", s.setupBitbucket)
	r.publica("POST /api/setup/forgejo", s.setupForgejo)
}
