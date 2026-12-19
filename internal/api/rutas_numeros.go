package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasNumeros registers the routes of numeros: visits, deliveries,
// reliability, the interface's use and the señales de vida.
func (s *Server) rutasNumeros(r *rutas) {
	r.publica("POST /api/senales", s.recibirSenal)
	// How the interface is used, as totals (internal/api/uso.go).
	r.anonima(store.MemberGuest, "POST /api/uso", "the interface's use is kept as totals: a row would tie each batch to who sent it", s.anotarUso)
	r.plat(store.MemberAdmin, "GET /api/uso", s.verUso)
	r.plat(store.MemberAdmin, "GET /api/uso/etapas", s.verEtapas)
	r.plat(store.MemberAdmin, "PUT /api/uso", s.putUso)
	r.plat(store.MemberGuest, "GET /api/stats/delivery", s.delivery)
	r.auth(store.MemberGuest, "GET /api/stats/visits", s.visitsSummary)
	// The señales de vida: what this installation sends, for the operators.
	r.plat(store.MemberAdmin, "GET /api/senales/estado", s.verSenales)
	r.plat(store.MemberAdmin, "PUT /api/senales/estado", s.putSenales)
	r.plat(store.MemberAdmin, "GET /api/senales/instalaciones", s.listarInstalaciones)
	r.plat(store.MemberAdmin, "PUT /api/senales/instalaciones/{id}/equipo", s.marcarEquipo)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/reliability", s.reliability)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/visits", s.visits)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/visits/{site}/sessions/{session}", s.visitActivity)
}
