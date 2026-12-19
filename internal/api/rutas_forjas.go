package api

import (
	"github.com/rendimiento-ai/rendimiento/internal/bitbucket"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/gitlab"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// rutasForjas registers the routes of forjas: the apps' forjas, GitHub,
// GitLab, Bitbucket and Forgejo.
func (s *Server) rutasForjas(r *rutas) {
	// Public endpoints.
	r.publica("POST /api/webhooks/github", s.webhook)
	r.publica("POST "+gitlab.WebhookPath, s.gitlabWebhook)
	r.publica("GET "+gitlab.CallbackPath, s.gitlabCallback)
	r.publica("GET /api/auth/gitlab/{id}", s.gitlabLogin)
	r.publica("POST "+bitbucket.WebhookPath, s.bitbucketWebhook)
	r.publica("GET "+bitbucket.CallbackPath, s.bitbucketCallback)
	r.publica("GET /api/auth/bitbucket/{id}", s.bitbucketLogin)
	r.publica("POST "+forgejo.WebhookPath, s.forgejoWebhook)
	r.publica("GET "+forgejo.CallbackPath, s.forgejoCallback)
	r.publica("GET /api/auth/forgejo/{id}", s.forgejoLogin)
	// Where the apps' code lives: GitHub and the GitLabs connected here.
	r.plat(store.MemberGuest, "GET /api/forjas", s.listForjas)
	r.plat(store.MemberAdmin, "POST /api/forjas/gitlab", s.connectGitLab)
	r.plat(store.MemberAdmin, "POST /api/forjas/gitlab/{id}/authorize", s.reauthorizeGitLab)
	r.plat(store.MemberAdmin, "DELETE /api/forjas/gitlab/{id}", s.deleteGitLab)
	r.plat(store.MemberAdmin, "GET /api/forjas/gitlab/{id}/acceso", s.forjaAcceso(gitlab.Name))
	r.auth(store.MemberAdmin, "GET /api/forjas/gitlab/{id}/projects", s.gitlabProjects)
	r.plat(store.MemberAdmin, "POST /api/forjas/bitbucket", s.connectBitbucket)
	r.plat(store.MemberAdmin, "POST /api/forjas/bitbucket/{id}/authorize", s.reauthorizeBitbucket)
	r.plat(store.MemberAdmin, "DELETE /api/forjas/bitbucket/{id}", s.deleteBitbucket)
	r.plat(store.MemberAdmin, "GET /api/forjas/bitbucket/{id}/acceso", s.forjaAcceso(bitbucket.Name))
	r.auth(store.MemberAdmin, "GET /api/forjas/bitbucket/{id}/repos", s.bitbucketRepos)
	r.plat(store.MemberAdmin, "POST /api/forjas/forgejo", s.connectForgejo)
	r.plat(store.MemberAdmin, "POST /api/forjas/forgejo/{id}/authorize", s.reauthorizeForgejo)
	r.plat(store.MemberAdmin, "DELETE /api/forjas/forgejo/{id}", s.deleteForgejo)
	r.plat(store.MemberAdmin, "GET /api/forjas/forgejo/{id}/acceso", s.forjaAcceso(forgejo.Name))
	r.auth(store.MemberAdmin, "GET /api/forjas/forgejo/{id}/repos", s.forgejoRepos)
	r.auth(store.MemberAdmin, "GET /api/installations", s.installations)
	r.auth(store.MemberAdmin, "GET /api/installations/{id}/repos", s.repos)
	r.auth(store.MemberAdmin, "POST /api/installations/{id}/connect", s.connectInstallation)
	r.auth(store.MemberAdmin, "DELETE /api/installations/{id}", s.disconnectInstallation)
	r.plat(store.MemberAdmin, "GET /api/org-installations", s.orgInstallations)
	r.plat(store.MemberAdmin, "PUT /api/org-installations/{id}", s.giveInstallation)
	r.plat(store.MemberAdmin, "DELETE /api/org-installations/{id}", s.takeInstallation)
}
