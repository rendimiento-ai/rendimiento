package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasCopias registers the routes of copias: live copies, caminos and
// open branches.
func (s *Server) rutasCopias(r *rutas) {
	r.auth(store.MemberGuest, "GET /api/apps/{app}/branch-kinds", s.branchKinds)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/caminos", s.appCaminos)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/abiertas", s.appAbiertas)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/abiertas/traer", s.traerMain)
	r.auth(store.MemberCollaborator, "GET /api/apps/{app}/choque", s.appChoque)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/vueltas", s.appVueltas)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/choques", s.appChoques)
	// Its live copies, on the Caminos tab (copias.go).
	s.copiasRoutes(r)
	// Its exploratory tests (exploracion.go).
	s.exploracionRoutes(r)
}
