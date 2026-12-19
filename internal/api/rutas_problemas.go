package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasProblemas registers the routes of problemas: the Problems and Log
// pages.
func (s *Server) rutasProblemas(r *rutas) {
	// The UI's error pages, reported to the Problems page.
	r.anonima(store.MemberGuest, "POST /api/fallas", "who saw a broken page is not kept", s.recibirFalla)
	r.plat(store.MemberAdmin, "GET /api/registro", s.listRegistro)
	r.plat(store.MemberGuest, "GET /api/problems", s.listProblems)
	r.plat(store.MemberGuest, "GET /api/problems/count", s.problemCount)
	r.plat(store.MemberCollaborator, "POST /api/problems/{id}/dismiss", s.dismissProblem)
	r.plat(store.MemberGuest, "GET /api/problems/se-reparan", s.seReparan)
	r.plat(store.MemberAdmin, "PUT /api/problems/se-reparan", s.putSeRepara)
}
