package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasEncargos registers the routes of encargos: encargos, their queue,
// the inbox, comments and the mesa.
func (s *Server) rutasEncargos(r *rutas) {
	r.auth(store.MemberGuest, "GET /api/encargos", s.listEncargos)
	r.auth(store.MemberCollaborator, "POST /api/encargos", s.createEncargo)
	r.auth(store.MemberGuest, "GET /api/encargos/{id}", s.getEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/review", s.reviewEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/cancel", s.cancelEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/soltar", s.soltarEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/route", s.routeEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/estimate", s.reestimateEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/do", s.doEncargos)
	r.auth(store.MemberGuest, "GET /api/encargos/cola", s.cola)
	r.auth(store.MemberCollaborator, "POST /api/encargos/cola/orden", s.reorderCola)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/app", s.setEncargoApp)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/categoria", s.setEncargoCategoria)
	// How the person will know it is done (aceptacion.go).
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/aceptacion", s.setFrases)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/aceptacion/{n}/vista", s.verFrase)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/stop", s.stopEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/actualizar", s.pedirActualizar)
	// What the coding agent asks: a person answers, or passes it to their agent (preguntas.go).
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/answer", s.answerEncargo)
	r.auth(store.MemberCollaborator, "POST /api/encargos/{id}/pass", s.passEncargo)
	// What people say about agents' work (a cargo, an encargo), and agents'
	// answers, which reach the person who commented in the bell.
	r.auth(store.MemberGuest, "GET /api/comentarios", s.listComentarios)
	r.auth(store.MemberCollaborator, "POST /api/comentarios", s.addComentario)
	r.auth(store.MemberGuest, "GET /api/comentarios/respuestas", s.respuestasSinVer)
	r.auth(store.MemberGuest, "POST /api/comentarios/vistos", s.verRespuestas)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/mesa", s.appMesa)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/mesa/close", s.closeSpare)
	r.auth(store.MemberGuest, "GET /api/mesa", s.mesaCounts)
	// The inbox «Para integrar»: what is ready in every app, merged from one place (bandeja.go, Ruta 272).
	r.auth(store.MemberGuest, "GET /api/bandeja", s.getBandeja)
	r.auth(store.MemberCollaborator, "POST /api/bandeja/integrar", s.bandejaIntegrar)
}
