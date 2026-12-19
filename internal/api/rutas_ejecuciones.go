package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasEjecuciones registers the routes of ejecuciones: runs, their steps
// and rungs, and the integration queue.
func (s *Server) rutasEjecuciones(r *rutas) {
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/integration-queue", s.putAppIntegrationQueue)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/runs", s.listRuns)
	// The rungs in its Settings: suggestions, olfato and simulator (peldanos.go, encargo 174).
	s.peldanosRoutes(r)
	r.auth(store.MemberGuest, "GET /api/corriendo", s.corriendo)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/runs", s.triggerRun)
	r.auth(store.MemberGuest, "GET /api/runs/{id}", s.getRun)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/cancel", s.cancelRun)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/retry", s.retryRun)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/steps/{step}/run", s.correrPaso)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/ready", s.listaRun)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/merge", s.approveMerge)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/integration", s.integrationStatus)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/integration", s.requestIntegrationTest)
	r.auth(store.MemberAdmin, "POST /api/runs/{id}/integration/publish", s.approveInternalPublication)
	r.auth(store.MemberCollaborator, "POST /api/runs/{id}/pull", s.openPull)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/steps/{step}/log", s.stepLog)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/dry/{task}/log", s.dryTaskLog)
	r.auth(store.MemberGuest, "GET /api/runs/{id}/events", s.runEvents)
}
