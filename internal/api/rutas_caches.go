package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasCaches registers the routes of caches: the CI caches on the nodes'
// disks, their cleaning and its maintenance (caches_ci.go, Ruta 358).
func (s *Server) rutasCaches(r *rutas) {
	r.plat(store.MemberGuest, "GET /api/environment/caches", s.getCachesCI)
	r.plat(store.MemberAdmin, "PUT /api/environment/caches", s.putCachesCI)
	r.plat(store.MemberAdmin, "POST /api/environment/caches/nodos/{node}/limpiar", s.limpiarCachesCI)
	r.plat(store.MemberAdmin, "POST /api/environment/caches/nodos/{node}/medir", s.medirCachesCI)
}
