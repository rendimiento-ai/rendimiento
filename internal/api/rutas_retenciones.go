package api

// rutasRetenciones registers the routes of retenciones: dependency updates
// and the versions held back.
func (s *Server) rutasRetenciones(r *rutas) {
	// Its dependency updates' reports, and putting it up to date (al_dia.go, decision 191).
	s.alDiaRoutes(r)
	// The dependencies it holds back, and their Renovate rules (retenciones.go, encargo 143).
	s.retencionesRoutes(r)
}
