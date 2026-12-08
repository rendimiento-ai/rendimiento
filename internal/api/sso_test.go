package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
	"github.com/rendimiento-ai/rendimiento/internal/sso"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// oidcDePrueba is an OpenID Connect provider (a Keycloak, for the
// platform): it signs ID tokens with an RSA key for whoever it is told
// signs in.
type oidcDePrueba struct {
	srv    *httptest.Server
	key    *rsa.PrivateKey
	mu     sync.Mutex
	nonce  string
	codes  map[string]string // code -> PKCE challenge
	claims map[string]any    // who signs in next
}

func newOIDCDePrueba(t *testing.T) *oidcDePrueba {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &oidcDePrueba{key: key, codes: map[string]string{}}
	enc := base64.RawURLEncoding
	mux := http.NewServeMux()
	mux.HandleFunc("/realms/casa/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"issuer": p.issuer(), "authorization_endpoint": p.issuer() + "/auth",
			"token_endpoint": p.issuer() + "/token", "jwks_uri": p.issuer() + "/certs"})
	})
	mux.HandleFunc("/realms/casa/certs", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kty": "RSA", "kid": "k1", "use": "sig",
			"n": enc.EncodeToString(key.N.Bytes()), "e": enc.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	})
	mux.HandleFunc("/realms/casa/token", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		_ = r.ParseForm()
		id, secret, _ := r.BasicAuth()
		challenge, ok := p.codes[r.Form.Get("code")]
		delete(p.codes, r.Form.Get("code"))
		if id != "rendimiento" || secret != "secreto-del-cliente" || !ok || sso.Challenge(r.Form.Get("code_verifier")) != challenge {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		claims := map[string]any{"iss": p.issuer(), "aud": "rendimiento", "nonce": p.nonce, "exp": time.Now().Add(time.Minute).Unix()}
		for k, v := range p.claims {
			claims[k] = v
		}
		h, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": "k1"})
		b, _ := json.Marshal(claims)
		signed := enc.EncodeToString(h) + "." + enc.EncodeToString(b)
		d := sha256.Sum256([]byte(signed))
		sig, _ := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, d[:])
		_ = json.NewEncoder(w).Encode(map[string]string{"id_token": signed + "." + enc.EncodeToString(sig), "access_token": "at"})
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *oidcDePrueba) issuer() string { return p.srv.URL + "/realms/casa" }

// signIn is the browser's trip: to rendimiento, to the provider (who signs
// in as claims), and back. It answers the callback's answer.
func (p *oidcDePrueba) signIn(t *testing.T, e *testEnv, start string, claims map[string]any, cookies ...*http.Cookie) *http.Response {
	t.Helper()
	method := "GET"
	if strings.HasPrefix(start, "/api/me/") {
		method = "POST"
	}
	res, body := gitlabCall(t, e, method, start, "", cookies...)
	to := res.Header.Get("Location")
	if method == "POST" {
		var out struct {
			AuthorizeURL string `json:"authorizeUrl"`
		}
		_ = json.Unmarshal([]byte(body), &out)
		to = out.AuthorizeURL
	}
	u, err := url.Parse(to)
	if err != nil || !strings.HasPrefix(to, p.issuer()+"/auth") {
		t.Fatalf("to the provider: %d %s %s", res.StatusCode, to, body)
	}
	q := u.Query()
	if q.Get("redirect_uri") != e.s.BaseURL+sso.CallbackPath || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("authorize: %s", to)
	}
	var state *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == oidcStateCookie {
			state = c
		}
	}
	if state == nil || !state.HttpOnly {
		t.Fatal("no state cookie")
	}
	p.mu.Lock()
	p.nonce, p.claims = q.Get("nonce"), claims
	p.codes["codigo"] = q.Get("code_challenge")
	p.mu.Unlock()
	r, _ := gitlabCall(t, e, "GET", sso.CallbackPath+"?state="+url.QueryEscape(q.Get("state"))+"&code=codigo", "", append([]*http.Cookie{state}, cookies...)...)
	return r
}

func ssoEnv(t *testing.T) *testEnv {
	e := newEnv(t, true)
	e.s.SSO = NewSSOSignIn(SSOSecrets{Client: e.kube, Namespace: "rendimiento-system"})
	return e
}

// An administrator of the platform connects a Keycloak: it is checked and
// kept, its secret never answered; another organization's administrator
// cannot connect one; the welcome page offers it.
func TestSSOConnections(t *testing.T) {
	e := ssoEnv(t)
	kc := newOIDCDePrueba(t)
	me := e.session(t, "p0dxD")
	add := func(body string, who *http.Cookie) (*http.Response, string) {
		return gitlabCall(t, e, "POST", "/api/sso", body, who)
	}
	for name, body := range map[string]string{
		"no kind":             `{"kind":"saml"}`,
		"http on internet":    `{"kind":"oidc","oidc":{"issuer":"http://sso.example.com/realms/casa","clientId":"rendimiento"},"secret":"x","domain":"sso.example.lan"}`,
		"no secret":           `{"kind":"oidc","oidc":{"issuer":"` + kc.issuer() + `","clientId":"rendimiento"},"domain":"sso.example.lan"}`,
		"no client":           `{"kind":"oidc","oidc":{"issuer":"` + kc.issuer() + `"},"secret":"x","domain":"sso.example.lan"}`,
		"bad role":            `{"kind":"oidc","oidc":{"issuer":"` + kc.issuer() + `","clientId":"rendimiento"},"secret":"x","domain":"sso.example.lan","groupRoles":[{"group":"a","role":"owner"}]}`,
		"filter without user": `{"kind":"ldap","ldap":{"url":"ldap://ldap.example.lan","baseDn":"dc=example,dc=lan","userFilter":"(uid=ana)"}}`,
	} {
		if r, b := add(body, me); r.StatusCode != 400 {
			t.Errorf("%s: %d %s", name, r.StatusCode, b)
		}
	}
	if r, _ := add(`{"kind":"oidc","oidc":{"issuer":"`+kc.issuer()+`","clientId":"rendimiento"},"secret":"x","domain":"bitbucket.org"}`, me); r.StatusCode != 409 {
		t.Errorf("a forja's domain: %d", r.StatusCode)
	}
	res, body := add(`{"kind":"oidc","name":"Casa","oidc":{"issuer":"`+kc.issuer()+`","clientId":"rendimiento"},"secret":"secreto-del-cliente","domain":"sso.example.lan","groupRoles":[{"group":"casa-admins","role":"admin"}]}`, me)
	if res.StatusCode != 201 {
		t.Fatalf("add: %d %s", res.StatusCode, body)
	}
	if r, _ := add(`{"kind":"ldap","ldap":{"url":"ldap://ldap.example.lan","baseDn":"dc=example,dc=lan"},"domain":"SSO.example.lan"}`, me); r.StatusCode != 409 {
		t.Errorf("the same domain twice: %d", r.StatusCode)
	}
	_, body = gitlabCall(t, e, "GET", "/api/sso", "", me)
	if strings.Contains(body, "secreto-del-cliente") || !strings.Contains(body, `"hasSecret":true`) || !strings.Contains(body, `"canEdit":true`) ||
		!strings.Contains(body, `"redirectUri":"https://rendimiento.example/api/auth/oidc/callback"`) {
		t.Fatalf("list: %s", body)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/setup/status", ""); !strings.Contains(b, `{"forja":"oidc","host":"Casa","id":1}`) {
		t.Fatalf("sign-in options: %s", b)
	}
	if _, b := gitlabCall(t, e, "POST", "/api/sso/1/probar", "", me); !strings.Contains(b, `"ok":true`) {
		t.Fatalf("test: %s", b)
	}

	// Another organization's administrator sees theirs and changes nothing.
	if _, err := e.store.CreateOrg(t.Context(), "otra", "Otra", "beto"); err != nil {
		t.Fatal(err)
	}
	beto := e.session(t, "beto")
	if r, _ := add(`{"kind":"oidc","oidc":{"issuer":"`+kc.issuer()+`","clientId":"x"},"secret":"x","domain":"otra.example.lan"}`, beto); r.StatusCode != 403 {
		t.Fatalf("another organization connecting: %d", r.StatusCode)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/sso", "", beto); strings.Contains(b, "Casa") || !strings.Contains(b, `"canEdit":false`) {
		t.Fatalf("another organization's list: %s", b)
	}
	if r, _ := gitlabCall(t, e, "DELETE", "/api/sso/1", "", beto); r.StatusCode != 403 {
		t.Fatalf("another organization deleting: %d", r.StatusCode)
	}
	// An empty secret keeps the one there.
	if r, b := gitlabCall(t, e, "PUT", "/api/sso/1", `{"name":"Casa","oidc":{"issuer":"`+kc.issuer()+`","clientId":"rendimiento"},"domain":"sso.example.lan"}`, me); r.StatusCode != 200 {
		t.Fatalf("change: %d %s", r.StatusCode, b)
	}
	if sec, _ := e.s.SSO.Keys.Load(t.Context(), 1); sec != "secreto-del-cliente" {
		t.Fatalf("the secret after a change: %q", sec)
	}
}

// Encargo 113's test: with a Keycloak, Ana signs in by OIDC; her group
// makes her an administrator; she approves a production request and is
// recorded by her name. Someone in no group gets no session; a new account
// that says Ana's username is not Ana. The connection cannot go while
// Ana signs in only with it.
func TestSSOOIDCSignIn(t *testing.T) {
	e := ssoEnv(t)
	ctx := context.Background()
	d := &destinoDeAcuerdo{}
	e.s.Platform.Destino = d
	kc := newOIDCDePrueba(t)
	me := e.session(t, "p0dxD")
	if r, b := gitlabCall(t, e, "POST", "/api/sso", `{"kind":"oidc","name":"Casa","oidc":{"issuer":"`+kc.issuer()+`","clientId":"rendimiento"},"secret":"secreto-del-cliente","domain":"sso.example.lan","groupRoles":[{"group":"casa-admins","role":"admin"},{"group":"familia","role":"guest"}]}`, me); r.StatusCode != 201 {
		t.Fatalf("add: %d %s", r.StatusCode, b)
	}

	// Nobody's group: no session, «What's coming».
	r := kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-0", "preferred_username": "nadie", "groups": []string{"otros"}})
	if r.StatusCode != 302 || r.Header.Get("Location") != "/pronto?sin-acceso" || cookieOf(r, sessionCookie) != nil {
		t.Fatalf("no group: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	// A tampered state is refused.
	if r, _ := gitlabCall(t, e, "GET", sso.CallbackPath+"?state=otro&code=codigo", ""); r.StatusCode != 400 {
		t.Fatalf("no state: %d", r.StatusCode)
	}

	r = kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-ana", "preferred_username": "ana", "name": "Ana López", "groups": []string{"casa-admins"}})
	ana := cookieOf(r, sessionCookie)
	if r.StatusCode != 302 || r.Header.Get("Location") != "/" || ana == nil {
		t.Fatalf("Ana signs in: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if _, b := gitlabCall(t, e, "GET", "/api/me", "", ana); !strings.Contains(b, `"login":"ana@sso.example.lan"`) {
		t.Fatalf("me: %s", b)
	}
	if role, _ := e.store.MemberRole(ctx, store.DefaultOrg, "ana@sso.example.lan"); role != store.MemberAdmin {
		t.Fatalf("the group's role: %q", role)
	}

	// Ana approves a rollback an agent asked for: it is recorded as hers.
	sp := spec.Spec{Services: []spec.Service{{Name: "web", Port: 8080}}}
	sp.Default()
	app := &store.App{Name: "propinas", Repo: "p0dxD/propinas", DefaultBranch: "main", Spec: sp, OrgID: store.DefaultOrg}
	if err := e.store.CreateApp(ctx, app); err != nil {
		t.Fatal(err)
	}
	for n := int64(1); n <= 2; n++ {
		if err := e.store.CreateRelease(ctx, &store.Release{AppID: app.ID, Number: n, SHA: fmt.Sprintf("sha%d", n), Images: map[string]string{"web": fmt.Sprintf("web@sha256:%d", n)}, Spec: sp}); err != nil {
			t.Fatal(err)
		}
	}
	pedida, err := e.s.Platform.PedirReversion(ctx, app, 1, "la versión 2 rompió el pago", store.AgentKey{ID: 7, Name: "diagnosticador", OrgID: store.DefaultOrg})
	if err != nil {
		t.Fatal(err)
	}
	res, body := gitlabCall(t, e, "POST", fmt.Sprintf("/api/aprobaciones/%d/decidir", pedida.ID), `{"aprobar":true}`, ana)
	var hecha store.Aprobacion
	if res.StatusCode != 200 || json.Unmarshal([]byte(body), &hecha) != nil || hecha.DecididaPor != "ana@sso.example.lan" || len(d.aplicadas) != 1 {
		t.Fatalf("approve: %d %s", res.StatusCode, body)
	}

	// Her account is now linked to her name: another account saying
	// «ana» (a username given again) is not her.
	r = kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-otra", "preferred_username": "ana", "groups": []string{"casa-admins"}})
	if r.StatusCode != 409 || cookieOf(r, sessionCookie) != nil {
		t.Fatalf("another account as ana: %d", r.StatusCode)
	}
	// Out of the group, the role it gave goes (an invitation would stay).
	r = kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-ana", "preferred_username": "ana", "groups": []string{"familia"}})
	if cookieOf(r, sessionCookie) == nil {
		t.Fatalf("Ana again: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if role, _ := e.store.MemberRole(ctx, store.DefaultOrg, "ana@sso.example.lan"); role != store.MemberGuest {
		t.Fatalf("after leaving the admins' group: %q", role)
	}

	// p0dxD links their Keycloak account; signing in with it is p0dxD.
	r = kc.signIn(t, e, "/api/me/identities/oidc/1", map[string]any{"sub": "s-p0", "preferred_username": "pablo"}, me)
	if r.StatusCode != 302 || r.Header.Get("Location") != "/cuentas" {
		t.Fatalf("link: %d", r.StatusCode)
	}
	r = kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-p0", "preferred_username": "pablo"})
	if _, b := gitlabCall(t, e, "GET", "/api/me", "", cookieOf(r, sessionCookie)); !strings.Contains(b, `"login":"p0dxD"`) {
		t.Fatalf("signed in as: %s", b)
	}

	// Ana is a member who signs in only with this connection.
	if err := e.store.SetMember(ctx, store.DefaultOrg, "ana@sso.example.lan", store.MemberAdmin, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	if r, b := gitlabCall(t, e, "DELETE", "/api/sso/1", "", me); r.StatusCode != 409 {
		t.Fatalf("deleting her only way in: %d %s", r.StatusCode, b)
	}
}

// dirDePrueba is a directory (an OpenLDAP, for the platform): its service
// account, people with passwords, and their groups.
type dirDePrueba struct {
	people map[string]string   // uid -> password
	groups map[string][]string // uid -> groups' DNs
}

type connDePrueba struct {
	d     *dirDePrueba
	bound bool
}

func (c *connDePrueba) StartTLS(*tls.Config) error { return nil }
func (c *connDePrueba) Close() error               { return nil }

func (c *connDePrueba) Bind(dn, password string) error {
	if dn == "cn=rendimiento,dc=example,dc=lan" && password == "servicio" {
		c.bound = true
		return nil
	}
	uid := strings.TrimSuffix(strings.TrimPrefix(dn, "uid="), ",ou=people,dc=example,dc=lan")
	if pw, ok := c.d.people[uid]; ok && password != "" && pw == password {
		return nil
	}
	return &sso.LDAPError{Code: 49, Message: "invalid credentials"}
}

func (c *connDePrueba) Search(req sso.SearchRequest) ([]sso.Entry, error) {
	if !c.bound {
		return nil, &sso.LDAPError{Code: 50}
	}
	uid, ok := strings.CutPrefix(req.Filter, "(uid=")
	if !ok {
		return []sso.Entry{{DN: req.BaseDN}}, nil // the test's search of the base
	}
	uid = strings.TrimSuffix(uid, ")")
	if _, ok := c.d.people[uid]; !ok {
		return nil, nil
	}
	return []sso.Entry{{DN: "uid=" + uid + ",ou=people,dc=example,dc=lan", Attributes: map[string][]string{"uid": {uid}, "cn": {uid}, "memberof": c.d.groups[uid]}}}, nil
}

// With an OpenLDAP, Beto signs in with his password and his group makes him
// a collaborator; a wrong password is refused, and after five the account
// waits; the password is never kept.
func TestSSOLDAPSignIn(t *testing.T) {
	e := ssoEnv(t)
	ctx := context.Background()
	dir := &dirDePrueba{people: map[string]string{"beto": "clave-de-beto"}, groups: map[string][]string{"beto": {"cn=desarrollo,ou=groups,dc=example,dc=lan"}}}
	e.s.SSO.Directory.Dial = func(context.Context, string, *tls.Config) (sso.Conn, error) { return &connDePrueba{d: dir}, nil }
	me := e.session(t, "p0dxD")
	if r, b := gitlabCall(t, e, "POST", "/api/sso", `{"kind":"ldap","name":"Directorio","ldap":{"url":"ldap://openldap.ldap.svc","bindDn":"cn=rendimiento,dc=example,dc=lan","baseDn":"dc=example,dc=lan"},"domain":"ldap.example.lan","groupRoles":[{"group":"desarrollo","role":"collaborator"}]}`, me); r.StatusCode != 400 {
		t.Fatalf("without the service password: %d %s", r.StatusCode, b)
	}
	if r, b := gitlabCall(t, e, "POST", "/api/sso", `{"kind":"ldap","name":"Directorio","ldap":{"url":"ldap://openldap.ldap.svc","bindDn":"cn=rendimiento,dc=example,dc=lan","baseDn":"dc=example,dc=lan"},"secret":"servicio","domain":"ldap.example.lan","groupRoles":[{"group":"desarrollo","role":"collaborator"}]}`, me); r.StatusCode != 201 {
		t.Fatalf("add: %d %s", r.StatusCode, b)
	}
	if _, b := gitlabCall(t, e, "POST", "/api/sso/1/probar", "", me); !strings.Contains(b, `"ok":true`) {
		t.Fatalf("test: %s", b)
	}
	post := func(body string, ct string) (*http.Response, string) {
		return e.do(t, "POST", "/api/auth/ldap/1", body, nil, map[string]string{"Content-Type": ct})
	}
	if r, _ := post(`{"username":"beto","password":"clave-de-beto"}`, "text/plain"); r.StatusCode != 415 {
		t.Fatalf("not JSON: %d", r.StatusCode)
	}
	if r, _ := post(`{"username":"beto","password":""}`, "application/json"); r.StatusCode != 401 {
		t.Fatalf("empty password: %d", r.StatusCode)
	}
	r, body := post(`{"username":"beto","password":"clave-de-beto"}`, "application/json")
	beto := cookieOf(r, sessionCookie)
	if r.StatusCode != 200 || beto == nil || !strings.Contains(body, `"to":"/"`) {
		t.Fatalf("Beto signs in: %d %s", r.StatusCode, body)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/me", "", beto); !strings.Contains(b, `"login":"beto@ldap.example.lan"`) {
		t.Fatalf("me: %s", b)
	}
	if role, _ := e.store.MemberRole(ctx, store.DefaultOrg, "beto@ldap.example.lan"); role != store.MemberCollaborator {
		t.Fatalf("the group's role: %q", role)
	}
	// Five wrong passwords (signing in forgot the empty one), then the
	// account waits, even with the right one.
	for i := 0; i < 5; i++ {
		if r, _ := post(`{"username":"beto","password":"otra"}`, "application/json"); r.StatusCode != 401 {
			t.Fatalf("wrong password %d: %d", i, r.StatusCode)
		}
	}
	if r, _ := post(`{"username":"beto","password":"clave-de-beto"}`, "application/json"); r.StatusCode != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("after five wrong passwords: %d", r.StatusCode)
	}
	// Someone else is not held back by Beto's account.
	if r, _ := post(`{"username":"nadie","password":"x"}`, "application/json"); r.StatusCode != 401 {
		t.Fatalf("another account: %d", r.StatusCode)
	}
	// The password is nowhere in the database.
	c, err := e.store.SSOConnection(ctx, 1)
	kept, _ := json.Marshal(c)
	if err != nil || strings.Contains(string(kept), "servicio") || strings.Contains(string(kept), "clave-de-beto") {
		t.Fatalf("a password in the database: %s %v", kept, err)
	}
}

// A directory that asks for a second factor: the first time, Beto sets up
// his app (a QR code, a code to confirm it, ten recovery codes shown once);
// then the password alone opens nothing, a code works once, a recovery code
// once; an administrator removes his app and he sets up another.
func TestSSOLDAPSecondFactor(t *testing.T) {
	e := ssoEnv(t)
	ctx := context.Background()
	dir := &dirDePrueba{people: map[string]string{"beto": "clave-de-beto"}, groups: map[string][]string{"beto": {"cn=desarrollo,ou=groups,dc=example,dc=lan"}}}
	e.s.SSO.Directory.Dial = func(context.Context, string, *tls.Config) (sso.Conn, error) { return &connDePrueba{d: dir}, nil }
	me := e.session(t, "p0dxD")
	conn := func(factor string) string {
		return `{"kind":"ldap","name":"Directorio","ldap":{"url":"ldap://openldap.ldap.svc","bindDn":"cn=rendimiento,dc=example,dc=lan","baseDn":"dc=example,dc=lan","secondFactor":"` + factor + `"},"secret":"servicio","domain":"ldap.example.lan","groupRoles":[{"group":"desarrollo","role":"collaborator"}]}`
	}
	if r, b := gitlabCall(t, e, "POST", "/api/sso", conn("mucho"), me); r.StatusCode != 400 {
		t.Fatalf("a second factor that is not one: %d %s", r.StatusCode, b)
	}
	if r, b := gitlabCall(t, e, "POST", "/api/sso", conn("all"), me); r.StatusCode != 201 {
		t.Fatalf("add: %d %s", r.StatusCode, b)
	}
	post := func(path, body string) (*http.Response, string) {
		return e.do(t, "POST", path, body, nil, map[string]string{"Content-Type": "application/json"})
	}
	type step struct {
		Factor        string   `json:"factor"`
		Step          string   `json:"step"`
		Key           string   `json:"key"`
		QR            []string `json:"qr"`
		Account       string   `json:"account"`
		To            string   `json:"to"`
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	password := func() step {
		t.Helper()
		r, b := post("/api/auth/ldap/1", `{"username":"beto","password":"clave-de-beto"}`)
		var s step
		if r.StatusCode != 200 || cookieOf(r, sessionCookie) != nil || json.Unmarshal([]byte(b), &s) != nil || s.Step == "" {
			t.Fatalf("the password: %d %s", r.StatusCode, b)
		}
		return s
	}
	code := func(st, c string) (*http.Response, step) {
		t.Helper()
		r, b := post("/api/auth/ldap/1/factor", `{"step":"`+st+`","code":"`+c+`"}`)
		var s step
		_ = json.Unmarshal([]byte(b), &s)
		return r, s
	}
	wrong := func(right string) string {
		if right == "000000" {
			return "111111"
		}
		return "000000"
	}

	// Setting up the app.
	s := password()
	if s.Factor != "setup" || len(s.Key) != 32 || len(s.QR) < 21 || s.Account != "beto@ldap.example.lan" {
		t.Fatalf("setup: %+v", s)
	}
	now := sso.TOTPCode(s.Key, time.Now())
	if r, _ := code(s.Step, wrong(now)); r.StatusCode != 401 {
		t.Fatalf("a wrong code: %d", r.StatusCode)
	}
	if r, _ := code("otro", now); r.StatusCode != 400 {
		t.Fatalf("a step that is not one: %d", r.StatusCode)
	}
	r, done := code(s.Step, now)
	beto := cookieOf(r, sessionCookie)
	if r.StatusCode != 200 || beto == nil || done.To != "/" || len(done.RecoveryCodes) != 10 {
		t.Fatalf("set up: %d %+v", r.StatusCode, done)
	}
	if r, _ := code(s.Step, now); r.StatusCode != 400 {
		t.Fatalf("a step used twice: %d", r.StatusCode)
	}
	factors, err := e.store.SSOFactorsOf(ctx, "beto@ldap.example.lan")
	if err != nil || len(factors) != 1 || factors[0].RecoveryLeft != 10 {
		t.Fatalf("kept: %+v %v", factors, err)
	}
	if key, err := e.s.SSO.Keys.LoadFactor(ctx, 1, factors[0].Account); err != nil || key != s.Key {
		t.Fatalf("the app's key is not kept with the secrets: %v", err)
	}
	if kept, _ := json.Marshal(factors); strings.Contains(string(kept), s.Key) || strings.Contains(string(kept), done.RecoveryCodes[0]) {
		t.Fatalf("a secret in the database: %s", kept)
	}

	// Signing in again: the code already used does not work; a recovery
	// code does, once.
	c := password()
	if c.Factor != "code" || c.Key != "" || c.QR != nil {
		t.Fatalf("code: %+v", c)
	}
	if r, _ := code(c.Step, now); r.StatusCode != 401 {
		t.Fatalf("the same code twice: %d", r.StatusCode)
	}
	if r, d := code(c.Step, strings.ToLower(done.RecoveryCodes[3])); r.StatusCode != 200 || d.To != "/" || cookieOf(r, sessionCookie) == nil {
		t.Fatalf("a recovery code: %d %+v", r.StatusCode, d)
	}
	c = password()
	if r, _ := code(c.Step, done.RecoveryCodes[3]); r.StatusCode != 401 {
		t.Fatalf("a recovery code twice: %d", r.StatusCode)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/me/factors", "", beto); !strings.Contains(b, `"recoveryLeft":9`) || !strings.Contains(b, `"name":"Directorio"`) {
		t.Fatalf("his factors: %s", b)
	}

	// New recovery codes, with a code of his app.
	if r, _ := gitlabCall(t, e, "POST", "/api/me/factors/1/recovery", `{"code":"`+wrong(now)+`"}`, beto); r.StatusCode != 401 {
		t.Fatalf("new codes with a wrong one: %d", r.StatusCode)
	}
	next := sso.TOTPCode(s.Key, time.Now().Add(sso.TOTPStep))
	r, b := gitlabCall(t, e, "POST", "/api/me/factors/1/recovery", `{"code":"`+next+`"}`, beto)
	if r.StatusCode != 200 || strings.Count(b, "-") != 10 {
		t.Fatalf("new codes: %d %s", r.StatusCode, b)
	}

	// Wrong codes count on his account, and the right password does not
	// clear them: after five, even the right code waits.
	for i := 0; i < 4; i++ {
		if r, _ := code(password().Step, wrong(now)); r.StatusCode != 401 {
			t.Fatalf("wrong code %d: %d", i, r.StatusCode)
		}
	}
	if r, _ := code(password().Step, sso.TOTPCode(s.Key, time.Now())); r.StatusCode != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("after five wrong codes: %d", r.StatusCode)
	}

	// He lost his phone: an administrator removes his app.
	if _, b := gitlabCall(t, e, "GET", "/api/sso/factors", "", me); !strings.Contains(b, `"login":"beto@ldap.example.lan"`) {
		t.Fatalf("the organization's: %s", b)
	}
	if r, _ := gitlabCall(t, e, "DELETE", "/api/sso/1/factors/nadie@ldap.example.lan", "", me); r.StatusCode != 404 {
		t.Fatalf("nobody's: %d", r.StatusCode)
	}
	if r, b := gitlabCall(t, e, "DELETE", "/api/sso/1/factors/beto@ldap.example.lan", "", me); r.StatusCode != 204 {
		t.Fatalf("remove: %d %s", r.StatusCode, b)
	}
	if key, _ := e.s.SSO.Keys.LoadFactor(ctx, 1, factors[0].Account); key != "" {
		t.Fatal("the removed app's key is still kept")
	}
	if s := password(); s.Factor != "setup" || s.Key == "" {
		t.Fatalf("after removing it: %+v", s)
	}

	// Only administrators: Beto is a collaborator, so the password is enough.
	if r, b := gitlabCall(t, e, "PUT", "/api/sso/1", strings.Replace(conn("admins"), `"secret":"servicio",`, "", 1), me); r.StatusCode != 200 {
		t.Fatalf("change: %d %s", r.StatusCode, b)
	}
	r, b = post("/api/auth/ldap/1", `{"username":"beto","password":"clave-de-beto"}`)
	if r.StatusCode != 200 || !strings.Contains(b, `"to":"/"`) || cookieOf(r, sessionCookie) == nil {
		t.Fatalf("a collaborator, only administrators asked: %d %s", r.StatusCode, b)
	}
}

// A Keycloak that must have asked for a second factor: a token without one
// is refused, one whose amr says otp is let in.
func TestSSOOIDCRequiresSecondFactor(t *testing.T) {
	e := ssoEnv(t)
	kc := newOIDCDePrueba(t)
	me := e.session(t, "p0dxD")
	if r, b := gitlabCall(t, e, "POST", "/api/sso", `{"kind":"oidc","name":"Casa","oidc":{"issuer":"`+kc.issuer()+`","clientId":"rendimiento","requireMfa":true},"secret":"secreto-del-cliente","domain":"sso.example.lan","groupRoles":[{"group":"casa-admins","role":"admin"}]}`, me); r.StatusCode != 201 {
		t.Fatalf("add: %d %s", r.StatusCode, b)
	}
	r := kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-ana", "preferred_username": "ana", "groups": []string{"casa-admins"}, "amr": []string{"pwd"}})
	if r.StatusCode != 302 || r.Header.Get("Location") != "/entrar?sin-factor=1" || cookieOf(r, sessionCookie) != nil {
		t.Fatalf("a password alone: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	r = kc.signIn(t, e, "/api/auth/oidc/1", map[string]any{"sub": "s-ana", "preferred_username": "ana", "groups": []string{"casa-admins"}, "amr": []string{"pwd", "otp"}})
	if r.StatusCode != 302 || r.Header.Get("Location") != "/" || cookieOf(r, sessionCookie) == nil {
		t.Fatalf("with her code: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
}
