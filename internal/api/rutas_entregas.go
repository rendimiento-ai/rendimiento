package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasEntregas registers the routes of entregas: releases, rollbacks and
// environments.
func (s *Server) rutasEntregas(r *rutas) {
	r.auth(store.MemberGuest, "GET /api/apps/{app}/releases", s.listReleases)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/releases/{number}/tasks/{task}/log", s.releaseTaskLog)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/releases/{number}/evidence", s.releaseEvidence)
	r.auth(store.MemberAdmin, "POST /api/apps/{app}/rollback", s.rollback)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/ambientes", s.getAmbientes)
	r.auth(store.MemberAdmin, "POST /api/apps/{app}/ambientes/{ambiente}/promover", s.promover)
}
