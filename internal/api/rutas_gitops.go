package api

import "github.com/rendimiento-ai/rendimiento/internal/store"

// rutasGitops registers the routes of gitops: an app's configuration kept
// in git.
func (s *Server) rutasGitops(r *rutas) {
	// Where the app keeps its configuration in git (GitOps, encargo 157).
	r.auth(store.MemberGuest, "GET /api/apps/{app}/gitops", s.getGitOps)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/gitops", s.putGitOps)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/gitops/renovate", s.putRenovateGit)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/gitops/export", s.exportGitOps)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/gitops/vista-previa", s.vistaPreviaGit)
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/gitops/sincronizar", s.sincronizarGit)
	r.auth(store.MemberAdmin, "POST /api/apps/{app}/gitops/desvio/{ambiente}/regresar", s.regresarDesvio)
	r.auth(store.MemberAdmin, "POST /api/apps/{app}/gitops/desvio/{ambiente}/guardar", s.guardarDesvio)
	// Other forms of the repository (encargo 160).
	r.auth(store.MemberCollaborator, "POST /api/apps/{app}/gitops/promover/{ambiente}", s.promoverEnGit)
	r.auth(store.MemberGuest, "GET /api/apps/{app}/gitops/desvio-ramas", s.desvioRamas)
}
