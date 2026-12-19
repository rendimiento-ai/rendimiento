package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasRuta registers the routes of ruta: la Ruta and its conversations.
func (s *Server) rutasRuta(r *rutas) {
	// Platicar una entrada: a conversation about a Ruta entry (platica.go).
	s.platicaRoutes(r)
	r.auth(store.MemberGuest, "GET /api/ruta", s.listRuta)
	r.auth(store.MemberCollaborator, "POST /api/ruta", s.addRuta)
	r.auth(store.MemberCollaborator, "PUT /api/ruta/{id}", s.updateRuta)
	r.auth(store.MemberCollaborator, "POST /api/ruta/{id}/archive", s.archiveRuta)
	r.auth(store.MemberGuest, "GET /api/ruta/activity", s.rutaActivity)
	// What is known of the open to-dos, and a person's «Sigue abierto» (Ruta 267).
	r.auth(store.MemberGuest, "GET /api/ruta/estado", s.rutaEstado)
	r.auth(store.MemberCollaborator, "POST /api/ruta/{id}/sigue-abierto", s.sigueAbierto)
	r.auth(store.MemberGuest, "GET /api/ruta/portada", s.portada)
	// «Ahora»: which agent works on what, and its last call (Ruta 267).
	r.auth(store.MemberGuest, "GET /api/ruta/ahora", s.rutaAhora)
}
