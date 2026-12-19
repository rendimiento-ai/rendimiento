package api

import (
	"github.com/rendimiento-ai/rendimiento/internal/sso"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// rutasAcceso registers the routes of acceso: signing in, members,
// organizations and agents' keys.
func (s *Server) rutasAcceso(r *rutas) {
	// Signing in without a forja (internal/api/sso.go).
	r.publica("GET "+sso.CallbackPath, s.oidcCallback)
	r.publica("GET /api/auth/oidc/{id}", s.oidcLogin)
	r.publica("POST /api/auth/ldap/{id}", s.ldapLogin)
	r.publica("POST /api/auth/ldap/{id}/factor", s.ldapFactor)
	r.publica("GET /api/auth/login", s.login)
	r.publica("GET /api/auth/callback", s.callback)
	r.publica("POST /api/auth/logout", s.logout)
	r.publica("GET /demo/{code}", s.openDemo)
	r.auth(store.MemberGuest, "GET /api/me", s.me)
	// The person's accounts on other forjas, linked to them (internal/api/forjas.go).
	r.auth(store.MemberGuest, "GET /api/me/identities", s.myIdentities)
	r.auth(store.MemberGuest, "POST /api/me/identities/gitlab/{id}", s.linkGitLab)
	r.auth(store.MemberGuest, "POST /api/me/identities/bitbucket/{id}", s.linkBitbucket)
	r.auth(store.MemberGuest, "POST /api/me/identities/forgejo/{id}", s.linkForgejo)
	r.auth(store.MemberGuest, "POST /api/me/identities/oidc/{id}", s.linkOIDC)
	r.auth(store.MemberGuest, "POST /api/me/identities/ldap/{id}", s.linkLDAP)
	// The organization's sign-in connections (internal/api/sso.go).
	r.auth(store.MemberAdmin, "GET /api/sso", s.listSSO)
	r.auth(store.MemberAdmin, "POST /api/sso", s.addSSO)
	r.auth(store.MemberAdmin, "PUT /api/sso/{id}", s.putSSO)
	r.auth(store.MemberAdmin, "DELETE /api/sso/{id}", s.deleteSSO)
	r.auth(store.MemberAdmin, "POST /api/sso/{id}/probar", s.probarSSO)
	r.auth(store.MemberAdmin, "GET /api/sso/factors", s.orgFactors)
	r.auth(store.MemberAdmin, "DELETE /api/sso/{id}/factors/{login}", s.removeFactor)
	r.auth(store.MemberGuest, "GET /api/me/factors", s.myFactors)
	r.auth(store.MemberGuest, "POST /api/me/factors/{id}/recovery", s.newRecoveryCodes)
	r.auth(store.MemberGuest, "POST /api/me/factors/{id}/remove", s.removeMyFactor)
	r.auth(store.MemberGuest, "DELETE /api/me/identities", s.unlinkIdentity)
	r.auth(store.MemberGuest, "GET /api/orgs", s.listOrgs)
	r.plat(store.MemberAdmin, "POST /api/orgs", s.createOrg)
	r.auth(store.MemberGuest, "POST /api/orgs/{id}/switch", s.switchOrg)
	r.auth(store.MemberGuest, "GET /api/members", s.listMembers)
	r.auth(store.MemberAdmin, "PUT /api/members/{login}", s.putMember)
	r.auth(store.MemberAdmin, "DELETE /api/members/{login}", s.deleteMember)
	r.auth(store.MemberAdmin, "GET /api/demo-links", s.listDemoLinks)
	r.auth(store.MemberAdmin, "POST /api/demo-links", s.createDemoLink)
	r.auth(store.MemberAdmin, "DELETE /api/demo-links/{id}", s.deleteDemoLink)
	r.auth(store.MemberAdmin, "GET /api/agent-keys", s.listAgentKeys)
	r.auth(store.MemberAdmin, "POST /api/agent-keys", s.createAgentKey)
	r.auth(store.MemberAdmin, "DELETE /api/agent-keys/{id}", s.revokeAgentKey)
	r.auth(store.MemberAdmin, "PUT /api/agent-keys/{id}/modelo", s.putAgentKeyModelo)
	// Who enters an app: its list, kept by the organization's administrators.
	r.auth(store.MemberAdmin, "GET /api/apps/{app}/members", s.getAppMembers)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/members", s.putAppList)
	r.auth(store.MemberAdmin, "PUT /api/apps/{app}/members/{login}", s.putAppMember)
	r.auth(store.MemberAdmin, "DELETE /api/apps/{app}/members/{login}", s.deleteAppMember)
}
