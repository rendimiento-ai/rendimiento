package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasMercado registers the routes of mercado: the Mercado.
func (s *Server) rutasMercado(r *rutas) {
	r.plat(store.MemberGuest, "GET /api/mercado", s.listMercado)
	r.plat(store.MemberCollaborator, "POST /api/mercado", s.openPuesto)
	r.plat(store.MemberCollaborator, "POST /api/mercado/preview", s.previewMercado)
	r.plat(store.MemberGuest, "GET /api/mercado/{app}", s.getPuesto)
	r.plat(store.MemberCollaborator, "PUT /api/mercado/{app}", s.savePuesto)
}
