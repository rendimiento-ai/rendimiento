package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasAplicaciones registers the routes of aplicaciones: an app's page
// and its settings, new apps and the home page.
func (s *Server) rutasAplicaciones(r *rutas) {
	// The home page as each person lays it out, and the default (internal/api/inicio.go).
	r.auth(store.MemberGuest, "GET /api/inicio", s.verInicio)
	r.auth(store.MemberGuest, "PUT /api/inicio", s.putInicio)
	r.auth(store.MemberGuest, "DELETE /api/inicio", s.borrarInicio)
	r.plat(store.MemberAdmin, "PUT /api/inicio/predeterminado", s.putInicioPredeterminado)
	r.plat(store.MemberAdmin, "DELETE /api/inicio/predeterminado", s.borrarInicioPredeterminado)
	r.auth(store.MemberAdmin, "GET /api/zones", s.zones)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/auto-encargo", s.putAppAutoEncargo)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/auto-merge", s.putAppAutoMerge)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/abre-solicitudes", s.putAppOpensPulls)
	r.auth(store.MemberAdmin, "POST /api/propose", s.propose)
	r.plat(store.MemberAdmin, "GET /api/namespaces/{name}/migration", s.migration)
	r.auth(store.MemberGuest, "GET /api/apps", s.listApps)
	r.auth(store.MemberAdmin, "POST /api/apps", s.createApp)
	r.auth(store.MemberGuest, "GET /api/apps/{app}", s.getApp)
	r.auth(store.MemberAdmin, "DELETE /api/apps/{app}", s.deleteApp)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/impact", s.deleteImpact)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/barda", s.appBarda)
	r.auth(store.MemberAdmin, "POST /api/apps/{app}/disconnect", s.disconnectApp)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/libreta", s.appLibreta)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/libreta", s.anotarPedido)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/libreta/{id}/discard", s.descartarPedido)
	r.auth(store.MemberGuest, "GET /api/summary", s.getSummary)
	r.auth(store.MemberCollaborator, "POST /api/summary/redo", s.redoSummary)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/resources", s.resources)
	r.auth(store.MemberAdmin, "GET /api/apps/{app}/secrets/{secret}", s.getSecret)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/secrets/{secret}", s.putSecret)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/preview-secrets", s.previewSecrets)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/events", s.appEvents)
}
