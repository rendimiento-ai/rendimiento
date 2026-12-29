package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasAgentes registers the routes of agentes: AI, the coding agent, the
// lookout, the infrastructure agent, diagnoses, lessons and the helper.
func (s *Server) rutasAgentes(r *rutas) {
	r.auth(store.MemberGuest, "GET /api/ia", s.iaView)
	r.auth(store.MemberAdmin, "PUT /api/ia", s.putIA)
	r.auth(store.MemberAdmin, "PUT /api/ia/agentes", s.putIAAgentes)
	// The repository of the infrastructure's encargos (infra_repo.go).
	r.auth(store.MemberGuest, "GET /api/ia/repo-infra", s.getInfraRepo)
	r.auth(store.MemberAdmin, "PUT /api/ia/repo-infra", s.putInfraRepo)
	r.auth(store.MemberCollaborator, "POST /api/ia/test", s.testIA)
	r.auth(store.MemberGuest, "GET /api/ia/cuentas", s.iaCuentas)
	r.plat(store.MemberAdmin, "GET /api/ia/orgs", s.iaOrgs)
	r.plat(store.MemberAdmin, "GET /api/ia/local", s.getLocalModel)
	r.plat(store.MemberAdmin, "PUT /api/ia/local", s.putLocalModel)
	r.plat(store.MemberAdmin, "POST /api/ia/local/probe", s.probeLocal)
	r.plat(store.MemberAdmin, "PUT /api/ia/orgs/{id}/allowance", s.putIAAllowance)
	r.plat(store.MemberAdmin, "PUT /api/ia/cap", s.putIACap)
	s.ayudanteRoutes(r)
	// The infrastructure agent (agente_infra.go).
	r.plat(store.MemberGuest, "GET /api/environment/agente", s.getAgenteInfra)
	r.plat(store.MemberAdmin, "PUT /api/environment/agente", s.putAgenteInfra)
	r.plat(store.MemberAdmin, "POST /api/environment/agente/mirar", s.mirarAgenteInfra)
	r.plat(store.MemberAdmin, "POST /api/environment/agente/hallazgos/{id}/hacer", s.hacerAgenteInfra)
	r.plat(store.MemberAdmin, "POST /api/environment/agente/hallazgos/{id}/no-ahora", s.noAhoraAgenteInfra)
	// The lookout on the Log page (internal/api/vigia.go).
	r.plat(store.MemberAdmin, "GET /api/vigia", s.getVigia)
	r.plat(store.MemberAdmin, "GET /api/vigia/nuevos", s.vigiaNuevos)
	r.plat(store.MemberAdmin, "PUT /api/vigia", s.putVigia)
	r.plat(store.MemberAdmin, "POST /api/vigia/revisar", s.revisarVigia)
	r.plat(store.MemberAdmin, "POST /api/vigia/hallazgos/{id}/encargo", s.decidirHallazgo(store.HallazgoEncargo))
	r.plat(store.MemberAdmin, "POST /api/vigia/hallazgos/{id}/ruta", s.decidirHallazgo(store.HallazgoRuta))
	r.plat(store.MemberAdmin, "POST /api/vigia/hallazgos/{id}/descartar", s.decidirHallazgo(store.HallazgoDescartado))
	// Lo aprendido: the lessons each part learned, and what people teach it (lecciones.go).
	r.auth(store.MemberGuest, "GET /api/lecciones", s.listLecciones)
	r.auth(store.MemberGuest, "GET /api/lecciones/{id}", s.getLeccion)
	r.auth(store.MemberCollaborator, "POST /api/lecciones", s.ensenarLeccion)
	r.auth(store.MemberCollaborator, "PUT /api/lecciones/{id}", s.editarLeccion)
	r.auth(store.MemberCollaborator, "POST /api/lecciones/{id}/estado", s.estadoLeccion)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/solo-local", s.putAppSoloLocal)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/fix", s.getRunFix)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/fix", s.runFix)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/fix/add", s.addFix)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/fixes/{fix}/log", s.fixRunLog)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/diagnosis", s.getDiagnosis)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/diagnosis", s.askDiagnosis)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/diagnosis/feedback", s.diagnosisFeedback)
}
