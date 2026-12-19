package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasPermisos registers the routes of permisos: what agents may do, and
// the approvals they ask for.
func (s *Server) rutasPermisos(r *rutas) {
	// Changes to production agents ask for; an administrator decides.
	r.auth(store.MemberCollaborator, "GET /api/aprobaciones", s.listAprobaciones)
	r.auth(store.MemberAdmin, "POST /api/aprobaciones/{id}/decidir", s.decidirAprobacion)
	// What each agent may do (permisos.go): seen by members, changed by
	// administrators; an agent's request answered (a no by a collaborator).
	r.auth(store.MemberGuest, "GET /api/permisos", s.permisosView)
	r.auth(store.MemberAdmin, "PUT /api/permisos/{sujeto}", s.putPermisos)
	r.auth(store.MemberAdmin, "DELETE /api/permisos/dados/{id}", s.deletePermisoDado)
	r.auth(store.MemberCollaborator, "POST /api/permisos/pedidos/{id}", s.answerPermiso)
	// Rules finer than one mode (encargo 125), and «what may this key do?».
	r.auth(store.MemberAdmin, "POST /api/permisos/reglas", s.postPermisoRegla)
	r.auth(store.MemberAdmin, "PUT /api/permisos/reglas/{id}", s.putPermisoRegla)
	r.auth(store.MemberAdmin, "DELETE /api/permisos/reglas/{id}", s.deletePermisoRegla)
	r.auth(store.MemberGuest, "GET /api/permisos/simular", s.simularPermisos)
}
