package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasUniverso registers the routes of universo: the Universe page.
func (s *Server) rutasUniverso(r *rutas) {
	r.auth(store.MemberGuest, "GET /api/universe", s.universe)
	r.auth(store.MemberGuest, "GET /api/universe/spans", s.universeSpans)
	r.auth(store.MemberGuest, "GET /api/universe/traces", s.universeTraces)
	r.auth(store.MemberGuest, "GET /api/universe/traces/{id}", s.universeTrace)
}
