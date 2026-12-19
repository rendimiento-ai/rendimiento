package api

// rutasSitio registers the routes of sitio: the public pages.
func (s *Server) rutasSitio(r *rutas) {
	r.publica("GET /llms.txt", s.llmsTxt)
	if !s.StatsInternalOnly {
		r.publica("GET /api/public/stats", s.publicStats)
	}
	r.publica("GET /api/public/activity", s.publicActivity)
}
