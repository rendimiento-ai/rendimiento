package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/rendimiento-ai/rendimiento/internal/bitbucket"
	"github.com/rendimiento-ai/rendimiento/internal/i18n"
	"github.com/rendimiento-ai/rendimiento/internal/sso"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// Signing in without a forja (encargo 113): an organization connects an
// OpenID Connect provider (Keycloak, Authentik, Authelia, Zitadel, Dex, a
// Google Workspace) or a directory (OpenLDAP, Active Directory, FreeIPA),
// and its people sign in with it. The provider's groups can give roles in
// the organization, besides invitations. Only the platform's
// administrators connect one (a provider's address is reached from inside
// the cluster); each organization's administrators see theirs.
//
// An account signs in as the person it is linked to (forge_identities, as
// a GitLab's), or, linked to no one, as username@domain, the domain being
// the connection's. The first time someone signs in and is a member, the
// account is linked to that name: a different account that later says the
// same username is refused.

// SSOSignIn is what signs people in with the connections.
type SSOSignIn struct {
	OIDC      *sso.OIDC
	Directory *sso.Directory
	// Keys keeps each connection's secret (SSOSecrets or secretos.SSO).
	Keys sso.Keys
	// The limits on wrong passwords given to a directory: per address the
	// tries come from, and per account tried.
	PorIP, PorCuenta *sso.Limite
	// steps are the people between their password and their app's code.
	steps ssoSteps
}

// NewSSOSignIn is an SSOSignIn with its usual limits: 20 wrong passwords
// per address and 5 per account every 15 minutes.
func NewSSOSignIn(keys sso.Keys) *SSOSignIn {
	return &SSOSignIn{
		OIDC:      &sso.OIDC{},
		Directory: &sso.Directory{},
		Keys:      keys,
		PorIP:     &sso.Limite{Max: 20, Window: 15 * time.Minute},
		PorCuenta: &sso.Limite{Max: 5, Window: 15 * time.Minute},
	}
}

// SSOSecrets keeps each connection's secret in a Kubernetes Secret of its
// own (rendimiento-sso-<id>), as ForgejoSecrets keeps a Forgejo's.
type SSOSecrets struct {
	Client    client.Client
	Namespace string
}

func ssoSecretName(id int64) string { return fmt.Sprintf("rendimiento-sso-%d", id) }

// Load is the connection's secret, "" when it has none.
func (g SSOSecrets) Load(ctx context.Context, id int64) (string, error) {
	var sec corev1.Secret
	err := g.Client.Get(ctx, client.ObjectKey{Namespace: g.Namespace, Name: ssoSecretName(id)}, &sec)
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(sec.Data[credentialsKey]), nil
}

// Save creates or replaces it.
func (g SSOSecrets) Save(ctx context.Context, id int64, secret string) error {
	sec := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: ssoSecretName(id), Namespace: g.Namespace, Labels: map[string]string{"app.kubernetes.io/managed-by": "rendimiento"}},
		Data:       map[string][]byte{credentialsKey: []byte(secret)},
	}
	err := g.Client.Create(ctx, sec)
	if apierrors.IsAlreadyExists(err) {
		var old corev1.Secret
		if err := g.Client.Get(ctx, client.ObjectKeyFromObject(sec), &old); err != nil {
			return err
		}
		old.Data = sec.Data
		return g.Client.Update(ctx, &old)
	}
	return err
}

// Delete forgets it, and the people's app keys with it.
func (g SSOSecrets) Delete(ctx context.Context, id int64) error {
	for _, name := range []string{ssoSecretName(id), ssoFactorsName(id)} {
		err := g.Client.Delete(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: g.Namespace}})
		if err != nil && !apierrors.IsNotFound(err) {
			return err
		}
	}
	return nil
}

// ssoReady answers 503 when this platform cannot sign in with connections.
func (s *Server) ssoReady(w http.ResponseWriter) bool {
	if s.SSO == nil || s.SSO.Keys == nil {
		httpError(w, http.StatusServiceUnavailable, i18n.M("signing in with OIDC or LDAP is not set up on this platform"))
		return false
	}
	return true
}

// SSOAddress is a connection's provider's address: the issuer, or the
// directory's URL («What leaves here» lists it).
func SSOAddress(c *store.SSOConnection) string { return ssoAddress(c) }

// ssoAddress is the provider's address: the issuer, or the directory's URL.
func ssoAddress(c *store.SSOConnection) string {
	switch c.Kind {
	case sso.KindOIDC:
		var cfg sso.OIDCConfig
		_ = json.Unmarshal(c.Config, &cfg)
		return cfg.Issuer
	case sso.KindLDAP:
		var cfg sso.LDAPConfig
		_ = json.Unmarshal(c.Config, &cfg)
		return cfg.URL
	}
	return ""
}

// ssoID is the mode «nothing external»'s name for a provider.
func ssoID(address string) string { return "login-" + hostOf(address) }

// dentroSSO answers 403 when the mode «nothing external» refuses the
// connection's provider; false means the answer was written.
func (s *Server) dentroSSO(w http.ResponseWriter, r *http.Request, c *store.SSOConnection) bool {
	a := ssoAddress(c)
	return s.dentro(w, r, ssoID(a), a, "")
}

// ssoConnection is the connection {id} of the URL, of kind (any when "");
// nil means the answer was written.
func (s *Server) ssoConnection(w http.ResponseWriter, r *http.Request, kind string) *store.SSOConnection {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad connection id")
		return nil
	}
	c, err := s.Store.SSOConnection(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && kind != "" && c.Kind != kind) {
		httpError(w, http.StatusNotFound, i18n.M("no such sign-in connection"))
		return nil
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	return c
}

func toSSORoles(in []store.GroupRole) []sso.GroupRole {
	out := make([]sso.GroupRole, 0, len(in))
	for _, g := range in {
		out = append(out, sso.GroupRole{Group: g.Group, Role: g.Role})
	}
	return out
}

func toStoreRoles(in []sso.GroupRole) []store.GroupRole {
	out := make([]store.GroupRole, 0, len(in))
	for _, g := range in {
		out = append(out, store.GroupRole{Group: g.Group, Role: g.Role})
	}
	return out
}

// ---- signing in ----

// The cookie that carries, through the provider's page, what the person
// went there for: "<state>|<what>|<connection>|<nonce>|<verifier>", what
// being login or link.
const oidcStateCookie = "oidc_state"

func (s *Server) sendToProvider(w http.ResponseWriter, r *http.Request, c *store.SSOConnection, what string) (string, bool) {
	var cfg sso.OIDCConfig
	if err := json.Unmarshal(c.Config, &cfg); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return "", false
	}
	st := sso.Start{State: randomToken(), Nonce: randomToken(), Verifier: randomToken()}
	to, err := s.SSO.OIDC.AuthorizeURL(r.Context(), cfg, s.BaseURL+sso.CallbackPath, st)
	if err != nil {
		s.Log.Warn("OIDC provider unreachable", "id", c.ID, "err", err)
		httpError(w, http.StatusBadGateway, i18n.M("the sign-in provider cannot be reached: %s", err.Error()))
		return "", false
	}
	http.SetCookie(w, &http.Cookie{Name: oidcStateCookie, Value: strings.Join([]string{st.State, what, strconv.FormatInt(c.ID, 10), st.Nonce, st.Verifier}, "|"),
		Path: "/api", MaxAge: 600, HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode})
	return to, true
}

// oidcLogin is GET /api/auth/oidc/{id}: «Sign in with <provider>».
func (s *Server) oidcLogin(w http.ResponseWriter, r *http.Request) {
	if !s.ssoReady(w) {
		return
	}
	c := s.ssoConnection(w, r, sso.KindOIDC)
	if c == nil || !s.dentroSSO(w, r, c) {
		return
	}
	if to, ok := s.sendToProvider(w, r, c, "login"); ok {
		http.Redirect(w, r, to, http.StatusFound)
	}
}

// linkOIDC is POST /api/me/identities/oidc/{id}: the person links their
// account at the provider to themselves; the answer says where to sign in.
func (s *Server) linkOIDC(w http.ResponseWriter, r *http.Request, login string) {
	if !s.ssoReady(w) || !s.mayLink(w, r, login) {
		return
	}
	c := s.ssoConnection(w, r, sso.KindOIDC)
	if c == nil || !s.ssoOfTheOrg(w, r, c) || !s.dentroSSO(w, r, c) {
		return
	}
	if to, ok := s.sendToProvider(w, r, c, "link"); ok {
		writeJSON(w, map[string]string{"authorizeUrl": to})
	}
}

func (s *Server) mayLink(w http.ResponseWriter, r *http.Request, login string) bool {
	if store.IsDemoLogin(login) {
		httpError(w, http.StatusForbidden, i18n.M("a demo link's guest links no accounts"))
		return false
	}
	return true
}

// ssoOfTheOrg answers 404 for a connection of another organization.
func (s *Server) ssoOfTheOrg(w http.ResponseWriter, r *http.Request, c *store.SSOConnection) bool {
	if c.OrgID != orgOf(r) {
		httpError(w, http.StatusNotFound, i18n.M("no such sign-in connection"))
		return false
	}
	return true
}

// oidcCallback is where every provider sends people back: the state is
// checked against the cookie, the code traded for the ID token (checked:
// signature, issuer, audience, time, nonce), and then what they went for
// is done.
func (s *Server) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if !s.ssoReady(w) {
		return
	}
	ck, err := r.Cookie(oidcStateCookie)
	parts := []string{}
	if err == nil {
		parts = strings.Split(ck.Value, "|")
	}
	if len(parts) != 5 || subtle.ConstantTimeCompare([]byte(parts[0]), []byte(r.URL.Query().Get("state"))) != 1 {
		httpError(w, http.StatusBadRequest, "login state mismatch; try again")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: oidcStateCookie, Value: "", Path: "/api", MaxAge: -1})
	what := parts[1]
	if r.URL.Query().Get("error") != "" {
		// The person said no, or the provider refused them.
		http.Redirect(w, r, map[bool]string{true: "/cuentas", false: "/"}[what == "link"], http.StatusFound)
		return
	}
	id, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil {
		httpError(w, http.StatusBadRequest, "bad connection id")
		return
	}
	c, err := s.Store.SSOConnection(r.Context(), id)
	if err != nil || c.Kind != sso.KindOIDC {
		httpError(w, http.StatusNotFound, i18n.M("no such sign-in connection"))
		return
	}
	if !s.dentroSSO(w, r, c) {
		return
	}
	var cfg sso.OIDCConfig
	if err := json.Unmarshal(c.Config, &cfg); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	secret, err := s.SSO.Keys.Load(r.Context(), c.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	person, err := s.SSO.OIDC.Finish(r.Context(), cfg, secret, r.URL.Query().Get("code"), s.BaseURL+sso.CallbackPath,
		sso.Start{State: parts[0], Nonce: parts[3], Verifier: parts[4]})
	if err != nil {
		s.Log.Warn("OIDC sign-in failed", "id", c.ID, "issuer", cfg.Issuer, "err", err)
		httpError(w, http.StatusBadGateway, i18n.M("the sign-in provider did not accept the sign-in: %s", err.Error()))
		return
	}
	if cfg.RequireMFA && !cfg.UsedSecondFactor(person) {
		// The provider let them in with a password alone: this connection
		// wants it to have asked for a second factor.
		s.Log.Warn("OIDC sign-in refused: no second factor", "id", c.ID, "amr", person.AMR, "acr", person.ACR)
		http.Redirect(w, r, map[bool]string{true: "/cuentas", false: "/entrar"}[what == "link"]+"?sin-factor="+strconv.FormatInt(c.ID, 10), http.StatusFound)
		return
	}
	switch what {
	case "login":
		if to, ok := s.ssoSignIn(w, r, c, person); ok {
			http.Redirect(w, r, to, http.StatusFound)
		}
	case "link":
		if s.ssoLink(w, r, c, person) {
			http.Redirect(w, r, "/cuentas", http.StatusFound)
		}
	default:
		httpError(w, http.StatusBadRequest, "login state mismatch; try again")
	}
}

// ssoSignIn opens a session for the person a provider proved: as whoever
// their account is linked to, or as username@domain. Their groups set the
// membership they give; a member's account is then linked to that name.
// It answers where the browser goes; false means the answer was written.
func (s *Server) ssoSignIn(w http.ResponseWriter, r *http.Request, c *store.SSOConnection, p *sso.Person) (string, bool) {
	ctx := r.Context()
	address := ssoAddress(c)
	login, err := s.Store.IdentityLogin(ctx, c.Kind, address, p.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return "", false
	}
	linked := login != ""
	if !linked {
		login = sso.Login(p.Username, c.Domain)
		// The name was someone else's account at this provider (a username
		// given again to another person): not them.
		ids, err := s.Store.Identities(ctx, login)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return "", false
		}
		for _, i := range ids {
			if i.Forja == c.Kind && i.BaseURL == address && i.ExternalID != p.ID {
				s.Log.Warn("SSO sign-in refused: the name belongs to another account", "login", login, "id", c.ID)
				httpError(w, http.StatusConflict, i18n.M("%s belongs to another account at this provider; an administrator of the organization can sort it out", login))
				return "", false
			}
		}
	}
	role := sso.RoleFor(p.Groups, toSSORoles(c.GroupRoles))
	now, err := s.Store.SyncGroupRole(ctx, c, login, role)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return "", false
	}
	s.Log.Info("SSO sign-in", "login", login, "id", c.ID, "groupRole", role, "role", now)
	// The groups the provider says, for the permission rules about a group
	// (encargo 125): what an agent's key may do follows who made it.
	if err := s.Store.GuardarGrupos(ctx, c.OrgID, login, p.Groups); err != nil {
		s.Log.Warn("SSO sign-in: groups not kept", "login", login, "err", err)
	}
	if !linked {
		if member, err := s.Store.IsMemberAnywhere(ctx, login); err == nil && member {
			err := s.Store.LinkIdentity(ctx, store.Identity{Login: login, Forja: c.Kind, BaseURL: address, ExternalID: p.ID, Username: p.Username})
			if err != nil && !errors.Is(err, store.ErrIdentityTaken) {
				httpError(w, http.StatusInternalServerError, err.Error())
				return "", false
			}
		}
	}
	return s.startSession(w, r, login, "/")
}

// ssoLink ties the account a provider proved to who is signed in; false
// means the answer was written.
func (s *Server) ssoLink(w http.ResponseWriter, r *http.Request, c *store.SSOConnection, p *sso.Person) bool {
	login, ok := s.sessionLogin(r)
	if !ok {
		httpError(w, http.StatusUnauthorized, "session expired; sign in again")
		return false
	}
	err := s.Store.LinkIdentity(r.Context(), store.Identity{Login: login, Forja: c.Kind, BaseURL: ssoAddress(c), ExternalID: p.ID, Username: p.Username})
	if errors.Is(err, store.ErrIdentityTaken) {
		httpError(w, http.StatusConflict, i18n.M("that account is already linked to another person"))
		return false
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	s.Log.Info("account linked", "login", login, "sso", p.Username, "id", c.ID)
	return true
}

// ldapPassword reads a username and password from the page's form (JSON
// only: a form of another site cannot send it) and asks the directory, with
// the limits on wrong passwords. nil means the answer was written; cuenta
// is the limits' key of the account, whose count the caller clears once the
// whole sign-in worked (a right password alone does not clear it when an
// app's code comes next: else the code could be guessed five at a time).
func (s *Server) ldapPassword(w http.ResponseWriter, r *http.Request) (c *store.SSOConnection, p *sso.Person, cuenta string) {
	if !s.ssoReady(w) {
		return nil, nil, ""
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		httpError(w, http.StatusUnsupportedMediaType, "send JSON")
		return nil, nil, ""
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) {
		return nil, nil, ""
	}
	c = s.ssoConnection(w, r, sso.KindLDAP)
	if c == nil || !s.dentroSSO(w, r, c) {
		return nil, nil, ""
	}
	ip := remitente(r)
	cuenta = strconv.FormatInt(c.ID, 10) + "|" + strings.ToLower(strings.TrimSpace(req.Username))
	if !s.tooMany(w, ip, cuenta, "password") {
		return nil, nil, ""
	}
	var cfg sso.LDAPConfig
	if err := json.Unmarshal(c.Config, &cfg); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil, nil, ""
	}
	bind, err := s.SSO.Keys.Load(r.Context(), c.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil, nil, ""
	}
	p, err = s.SSO.Directory.SignIn(r.Context(), cfg, bind, req.Username, req.Password)
	if errors.Is(err, sso.ErrBadCredentials) {
		s.SSO.PorIP.Fail(ip)
		s.SSO.PorCuenta.Fail(cuenta)
		s.Log.Warn("LDAP sign-in: wrong username or password", "id", c.ID, "from", ip)
		httpError(w, http.StatusUnauthorized, i18n.M("wrong username or password"))
		return nil, nil, ""
	}
	if err != nil {
		s.Log.Warn("LDAP sign-in failed", "id", c.ID, "err", err)
		httpError(w, http.StatusBadGateway, i18n.M("the directory could not be asked: %s", err.Error()))
		return nil, nil, ""
	}
	return c, p, cuenta
}

// ldapLogin is POST /api/auth/ldap/{id}: {username, password}; the answer
// is {to}, where the browser goes, or, when the directory asks for a second
// factor, the step to send its code with (secondFactor, ldapFactor).
func (s *Server) ldapLogin(w http.ResponseWriter, r *http.Request) {
	c, p, cuenta := s.ldapPassword(w, r)
	if c == nil || s.secondFactor(w, r, c, p, "login", "", cuenta) {
		return
	}
	s.SSO.PorCuenta.Forget(cuenta)
	if to, ok := s.ssoSignIn(w, r, c, p); ok {
		writeJSON(w, map[string]string{"to": to})
	}
}

// linkLDAP is POST /api/me/identities/ldap/{id}: the person proves their
// account in the directory with its password, and it is linked to them.
func (s *Server) linkLDAP(w http.ResponseWriter, r *http.Request, login string) {
	if !s.mayLink(w, r, login) {
		return
	}
	c, p, cuenta := s.ldapPassword(w, r)
	if c == nil || !s.ssoOfTheOrg(w, r, c) || s.secondFactor(w, r, c, p, "link", login, cuenta) {
		return
	}
	s.SSO.PorCuenta.Forget(cuenta)
	if s.ssoLink(w, r, c, p) {
		w.WriteHeader(http.StatusNoContent)
	}
}

// ---- the organization's connections ----

type ssoView struct {
	*store.SSOConnection
	Address   string `json:"address"`
	HasSecret bool   `json:"hasSecret"`
}

// listSSO is GET /api/sso: the organization's connections, whether the
// person may change them, and the address to register at a provider.
func (s *Server) listSSO(w http.ResponseWriter, r *http.Request, login string) {
	list, err := s.Store.SSOConnections(r.Context(), orgOf(r))
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := []ssoView{}
	for _, c := range list {
		v := ssoView{SSOConnection: c, Address: ssoAddress(c)}
		if s.SSO != nil && s.SSO.Keys != nil {
			sec, err := s.SSO.Keys.Load(r.Context(), c.ID)
			v.HasSecret = err == nil && sec != ""
		}
		out = append(out, v)
	}
	writeJSON(w, map[string]any{
		"connections": out,
		"ready":       s.SSO != nil && s.SSO.Keys != nil,
		"canEdit":     s.platformWide(r, login) && !store.IsDemoLogin(login),
		"redirectUri": s.BaseURL + sso.CallbackPath,
	})
}

// ssoRequest is what an administrator writes to add or change a connection.
type ssoRequest struct {
	Kind       string          `json:"kind"`
	Name       string          `json:"name"`
	Domain     string          `json:"domain"`
	OIDC       *sso.OIDCConfig `json:"oidc"`
	LDAP       *sso.LDAPConfig `json:"ldap"`
	Secret     string          `json:"secret"`
	GroupRoles []sso.GroupRole `json:"groupRoles"`
}

var claimName = regexp.MustCompile(`^[A-Za-z0-9_:./-]{1,100}$`)
var attrName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,99}$`)

// mayEditSSO answers 403 unless the person administers the platform:
// a connection's address is reached from inside the cluster.
func (s *Server) mayEditSSO(w http.ResponseWriter, r *http.Request, login string) bool {
	if !s.platformWide(r, login) || store.IsDemoLogin(login) {
		httpError(w, http.StatusForbidden, i18n.M("only the platform's administrators connect sign-in providers"))
		return false
	}
	return true
}

// checkSSO reads and checks a connection from the request; nil means the
// answer was written. old is the connection being changed (nil for a new
// one).
func (s *Server) checkSSO(w http.ResponseWriter, r *http.Request, req ssoRequest, old *store.SSOConnection) *store.SSOConnection {
	c := &store.SSOConnection{OrgID: orgOf(r), Kind: req.Kind}
	if old != nil {
		c.ID, c.OrgID, c.Kind = old.ID, old.OrgID, old.Kind
	}
	var address string
	var cfg any
	switch c.Kind {
	case sso.KindOIDC:
		if req.OIDC == nil {
			httpError(w, http.StatusBadRequest, i18n.M("the provider's settings are missing"))
			return nil
		}
		o := *req.OIDC
		issuer, err := sso.NormalizeIssuer(o.Issuer)
		if err != nil {
			httpError(w, http.StatusBadRequest, i18n.M("%s is not a provider address like https://sso.example.lan/realms/casa", o.Issuer))
			return nil
		}
		o.Issuer = issuer
		o.ClientID = strings.TrimSpace(o.ClientID)
		if o.ClientID == "" || len(o.ClientID) > 200 || strings.ContainsAny(o.ClientID, " \t\n") {
			httpError(w, http.StatusBadRequest, i18n.M("the client id is missing"))
			return nil
		}
		scopes := []string{}
		for _, sc := range o.Scopes {
			if sc = strings.TrimSpace(sc); sc == "" {
				continue
			}
			if !claimName.MatchString(sc) || len(scopes) >= 10 {
				httpError(w, http.StatusBadRequest, i18n.M("%s is not a scope", sc))
				return nil
			}
			scopes = append(scopes, sc)
		}
		o.Scopes = scopes
		for _, claim := range []*string{&o.GroupsClaim, &o.UsernameClaim, &o.MFAAcr} {
			*claim = strings.TrimSpace(*claim)
			if *claim != "" && !claimName.MatchString(*claim) {
				httpError(w, http.StatusBadRequest, i18n.M("%s is not a claim's name", *claim))
				return nil
			}
		}
		address, cfg = issuer, o
	case sso.KindLDAP:
		if req.LDAP == nil {
			httpError(w, http.StatusBadRequest, i18n.M("the directory's settings are missing"))
			return nil
		}
		l := *req.LDAP
		u, err := sso.NormalizeLDAPURL(l.URL, l.StartTLS)
		if err != nil {
			httpError(w, http.StatusBadRequest, err.Error())
			return nil
		}
		l.URL = u
		for _, a := range []*string{&l.UsernameAttr, &l.NameAttr, &l.EmailAttr, &l.GroupNameAttr} {
			*a = strings.TrimSpace(*a)
			if *a != "" && !attrName.MatchString(*a) {
				httpError(w, http.StatusBadRequest, i18n.M("%s is not an attribute's name", *a))
				return nil
			}
		}
		if l.SecondFactor != sso.FactorOff && l.SecondFactor != sso.FactorAll && l.SecondFactor != sso.FactorAdmins {
			httpError(w, http.StatusBadRequest, i18n.M("the second factor is all, admins or empty"))
			return nil
		}
		if err := sso.CheckLDAP(l); err != nil {
			httpError(w, http.StatusBadRequest, err.Error())
			return nil
		}
		address, cfg = u, l
	default:
		httpError(w, http.StatusBadRequest, i18n.M("a sign-in connection is oidc or ldap"))
		return nil
	}
	if !s.dentro(w, r, ssoID(address), address, "") {
		return nil
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	}
	c.Config = raw
	c.Name = strings.TrimSpace(req.Name)
	if c.Name == "" {
		c.Name = hostOf(address)
	}
	if len(c.Name) > 100 {
		httpError(w, http.StatusBadRequest, i18n.M("the name is at most 100 characters"))
		return nil
	}
	c.Domain = sso.Domain(req.Domain, address)
	if c.Domain == "" {
		httpError(w, http.StatusBadRequest, i18n.M("%s is not a domain like sso.example.lan", req.Domain))
		return nil
	}
	if taken, err := s.forjaDomain(r.Context(), c.Domain); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return nil
	} else if taken {
		httpError(w, http.StatusConflict, i18n.M("%s is a forja's: people of a forja sign in as name@%s. Write another domain", c.Domain, c.Domain))
		return nil
	}
	roles, err := sso.CheckRoles(req.GroupRoles)
	if err != nil {
		httpError(w, http.StatusBadRequest, err.Error())
		return nil
	}
	c.GroupRoles = toStoreRoles(roles)
	return c
}

// forjaDomain says whether logins at domain are a forja's (a GitLab's, a
// Forgejo's, Bitbucket's or GitHub's): a connection may not make them.
func (s *Server) forjaDomain(ctx context.Context, domain string) (bool, error) {
	if domain == bitbucket.Host || domain == "github.com" {
		return true, nil
	}
	gl, err := s.Store.GitLabConnections(ctx)
	if err != nil {
		return false, err
	}
	for _, c := range gl {
		if strings.EqualFold(hostOf(GitLabAddress(c.BaseURL)), domain) {
			return true, nil
		}
	}
	fj, err := s.Store.ForgejoConnections(ctx)
	if err != nil {
		return false, err
	}
	for _, c := range fj {
		if strings.EqualFold(hostOf(c.BaseURL), domain) {
			return true, nil
		}
	}
	return false, nil
}

// keepSSOSecret saves the secret written, or keeps the one there; a
// client's secret is required, a directory's when it binds as an account.
// false means the answer was written.
func (s *Server) keepSSOSecret(w http.ResponseWriter, r *http.Request, c *store.SSOConnection, secret string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		old, err := s.SSO.Keys.Load(r.Context(), c.ID)
		if err != nil {
			httpError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		secret = old
	}
	if secret == "" {
		if ssoNeedsSecret(c) {
			httpError(w, http.StatusBadRequest, i18n.M("the client's secret or the service account's password is missing"))
			return false
		}
		return true
	}
	if err := s.SSO.Keys.Save(r.Context(), c.ID, secret); err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	return true
}

// ssoNeedsSecret says whether a connection cannot work without a secret:
// every OpenID Connect client, and a directory searched with a service
// account.
func ssoNeedsSecret(c *store.SSOConnection) bool {
	if c.Kind == sso.KindLDAP {
		var l sso.LDAPConfig
		_ = json.Unmarshal(c.Config, &l)
		return l.BindDN != ""
	}
	return c.Kind == sso.KindOIDC
}

// addSSO is POST /api/sso: connect a provider or a directory to the
// organization.
func (s *Server) addSSO(w http.ResponseWriter, r *http.Request, login string) {
	if !s.ssoReady(w) || !s.mayEditSSO(w, r, login) {
		return
	}
	var req ssoRequest
	if !readJSON(w, r, &req) {
		return
	}
	c := s.checkSSO(w, r, req, nil)
	if c == nil {
		return
	}
	// Checked before the connection is kept, so a refused one takes no id.
	if strings.TrimSpace(req.Secret) == "" && ssoNeedsSecret(c) {
		httpError(w, http.StatusBadRequest, i18n.M("the client's secret or the service account's password is missing"))
		return
	}
	c.AddedBy = login
	saved, err := s.Store.AddSSOConnection(r.Context(), *c)
	if errors.Is(err, store.ErrDomainTaken) {
		httpError(w, http.StatusConflict, i18n.M("another sign-in connection already makes logins at %s", c.Domain))
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !s.keepSSOSecret(w, r, saved, req.Secret) {
		_ = s.Store.DeleteSSOConnection(r.Context(), saved.ID)
		return
	}
	s.Log.Info("sign-in connection added", "id", saved.ID, "kind", saved.Kind, "org", saved.OrgID, "by", login)
	writeJSONStatus(w, http.StatusCreated, ssoView{SSOConnection: saved, Address: ssoAddress(saved), HasSecret: strings.TrimSpace(req.Secret) != ""})
}

// putSSO is PUT /api/sso/{id}: change a connection (an empty secret keeps
// the one there).
func (s *Server) putSSO(w http.ResponseWriter, r *http.Request, login string) {
	if !s.ssoReady(w) || !s.mayEditSSO(w, r, login) {
		return
	}
	old := s.ssoConnection(w, r, "")
	if old == nil || !s.ssoOfTheOrg(w, r, old) {
		return
	}
	var req ssoRequest
	if !readJSON(w, r, &req) {
		return
	}
	c := s.checkSSO(w, r, req, old)
	if c == nil {
		return
	}
	if !s.keepSSOSecret(w, r, c, req.Secret) {
		return
	}
	saved, err := s.Store.UpdateSSOConnection(r.Context(), *c)
	if errors.Is(err, store.ErrDomainTaken) {
		httpError(w, http.StatusConflict, i18n.M("another sign-in connection already makes logins at %s", c.Domain))
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.SSO.OIDC.Forget(ssoAddress(old))
	s.SSO.OIDC.Forget(ssoAddress(saved))
	s.Log.Info("sign-in connection changed", "id", saved.ID, "by", login)
	writeJSON(w, ssoView{SSOConnection: saved, Address: ssoAddress(saved), HasSecret: true})
}

// deleteSSO is DELETE /api/sso/{id}: forget a connection. The memberships
// its groups gave go with it; it is refused while an administrator signs
// in only with it.
func (s *Server) deleteSSO(w http.ResponseWriter, r *http.Request, login string) {
	if !s.mayEditSSO(w, r, login) {
		return
	}
	c := s.ssoConnection(w, r, "")
	if c == nil || !s.ssoOfTheOrg(w, r, c) {
		return
	}
	if !s.lastForjaOfAnAdmin(w, r, ssoSin(c.ID)) {
		return
	}
	factors, err := s.Store.SSOFactorsAt(r.Context(), c.ID)
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	err = s.Store.DeleteSSOConnection(r.Context(), c.ID)
	if errors.Is(err, store.ErrLastAdmin) {
		httpError(w, http.StatusConflict, i18n.M("the organization's last administrator came in by this connection's groups: make someone else administrator first"))
		return
	}
	if err != nil {
		httpError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if s.SSO != nil {
		if s.SSO.Keys != nil {
			for _, f := range factors {
				if err := s.SSO.Keys.DeleteFactor(r.Context(), c.ID, f.Account); err != nil {
					s.Log.Warn("an app's key not deleted", "id", c.ID, "err", err)
				}
			}
			if err := s.SSO.Keys.Delete(r.Context(), c.ID); err != nil {
				s.Log.Warn("sign-in connection's secret not deleted", "id", c.ID, "err", err)
			}
		}
		s.SSO.OIDC.Forget(ssoAddress(c))
	}
	s.Log.Info("sign-in connection removed", "id", c.ID, "by", login)
	w.WriteHeader(http.StatusNoContent)
}

// ssoSin is a connection's name for forjasDeEntrada's sin.
func ssoSin(id int64) string { return "sso/" + strconv.FormatInt(id, 10) }

// probarSSO is POST /api/sso/{id}/probar: does the connection work? The
// provider's configuration is read again (OIDC), or the directory searched
// as the service account (LDAP). The answer is {ok, error}.
func (s *Server) probarSSO(w http.ResponseWriter, r *http.Request, _ string) {
	if !s.ssoReady(w) {
		return
	}
	c := s.ssoConnection(w, r, "")
	if c == nil || !s.ssoOfTheOrg(w, r, c) || !s.dentroSSO(w, r, c) {
		return
	}
	var err error
	switch c.Kind {
	case sso.KindOIDC:
		var cfg sso.OIDCConfig
		if err = json.Unmarshal(c.Config, &cfg); err == nil {
			s.SSO.OIDC.Forget(cfg.Issuer)
			_, err = s.SSO.OIDC.Discover(r.Context(), cfg.Issuer)
		}
	case sso.KindLDAP:
		var cfg sso.LDAPConfig
		if err = json.Unmarshal(c.Config, &cfg); err == nil {
			var bind string
			if bind, err = s.SSO.Keys.Load(r.Context(), c.ID); err == nil {
				err = s.SSO.Directory.Check(r.Context(), cfg, bind)
			}
		}
	}
	if err != nil {
		writeJSON(w, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ssoSignInOptions are the connections the welcome page offers, for
// setupStatus: {forja: oidc|ldap, id, host: its name}.
func (s *Server) ssoSignInOptions(ctx context.Context) []map[string]any {
	out := []map[string]any{}
	if s.SSO == nil {
		return out
	}
	list, err := s.Store.SSOConnections(ctx, 0)
	if err != nil {
		return out
	}
	for _, c := range list {
		a := ssoAddress(c)
		if s.fuera(ctx, ssoID(a), a, "") != nil {
			continue // the mode «nothing external» refuses it
		}
		out = append(out, map[string]any{"forja": c.Kind, "id": c.ID, "host": c.Name})
	}
	return out
}
