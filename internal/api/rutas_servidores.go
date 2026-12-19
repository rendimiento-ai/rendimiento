package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasServidores registers the routes of servidores: servers of one's
// own, and what runs there.
func (s *Server) rutasServidores(r *rutas) {
	// Servers of one's own, over SSH, for environments (internal/api/servidores.go, encargo 163).
	r.plat(store.MemberAdmin, "GET /api/servidores", s.listarServidores)
	r.plat(store.MemberAdmin, "POST /api/servidores", s.crearServidor)
	r.plat(store.MemberAdmin, "PUT /api/servidores/{nombre}", s.cambiarServidor)
	r.plat(store.MemberAdmin, "DELETE /api/servidores/{nombre}", s.borrarServidor)
	r.plat(store.MemberAdmin, "POST /api/servidores/{nombre}/probar", s.probarServidor)
	r.plat(store.MemberAdmin, "POST /api/servidores/{nombre}/huella", s.confirmarHuella)
	r.plat(store.MemberAdmin, "GET /api/servidores/{nombre}/corre", s.correServidor)
	// What runs there and git does not describe (encargo 162).
	r.auth(store.MemberGuest, "GET /api/apps/{app}/corre", s.getCorre)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/corre/adoptar", s.adoptarCorre)
	r.plat(store.MemberAdmin, "POST /api/corre/contenedores/{nombre}/quitar", s.quitarSuelto)
}
