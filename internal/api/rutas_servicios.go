package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasServicios registers the routes of servicios: the Services page.
func (s *Server) rutasServicios(r *rutas) {
	r.plat(store.MemberGuest, "GET /api/services", s.services)
}
