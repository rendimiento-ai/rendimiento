package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo/forgejotest"
	"github.com/rendimiento-ai/rendimiento/internal/store"
)

// An operator connects a Forgejo and authorizes it; its webhooks are heard
// only when its secret signed them; the wizard lists its repositories; a
// person links their Forgejo account and signs in with it as themselves.
func TestForgejoConnection(t *testing.T) {
	e := newEnv(t, true)
	fj := forgejotest.New()
	t.Cleanup(fj.Close)
	fj.User = "operadora"
	fj.AddRepo("tienda/catalogo", map[string]string{"go.mod": "module catalogo\n"})
	e.s.Forgejo = &forgejo.Forja{Connections: ForgejoStore{Store: e.store}, Keys: ForgejoSecrets{Client: e.kube, Namespace: "rendimiento-system"}, BaseURL: e.s.BaseURL}
	me := e.session(t, "p0dxD")

	if r, _ := gitlabCall(t, e, "POST", "/api/forjas/forgejo", `{"baseUrl":"http://git.example.com","clientId":"cliente","clientSecret":"secreto"}`, me); r.StatusCode != 400 {
		t.Fatalf("plain http on the internet: %d", r.StatusCode)
	}
	if r, _ := gitlabCall(t, e, "POST", "/api/forjas/forgejo", `{"baseUrl":"`+fj.URL+`","clientId":"cliente"}`, me); r.StatusCode != 400 {
		t.Fatalf("without its secret: %d", r.StatusCode)
	}
	res, body := gitlabCall(t, e, "POST", "/api/forjas/forgejo", `{"baseUrl":"`+fj.URL+`","clientId":"cliente","clientSecret":"secreto"}`, me)
	if res.StatusCode != 201 {
		t.Fatalf("connect: %d %s", res.StatusCode, body)
	}
	var out struct {
		Connection   store.ForgejoConnection `json:"connection"`
		AuthorizeURL string                  `json:"authorizeUrl"`
	}
	_ = json.Unmarshal([]byte(body), &out)
	if u, _ := url.Parse(out.AuthorizeURL); u == nil || u.Path != "/login/oauth/authorize" || u.Query().Get("scope") != forgejo.ScopeConnect || u.Query().Get("client_id") != "cliente" {
		t.Fatalf("authorize URL: %s", out.AuthorizeURL)
	}
	if strings.Contains(body, "secreto") {
		t.Fatal("the application's secret is never answered")
	}
	ck, state := stateOf(t, res)
	if r, _ := gitlabCall(t, e, "GET", forgejo.CallbackPath+"?state=otro&code=codigo", "", ck, me); r.StatusCode != 400 {
		t.Fatalf("another state: %d", r.StatusCode)
	}
	if r, b := gitlabCall(t, e, "GET", forgejo.CallbackPath+"?state="+state+"&code=codigo", "", ck, me); r.StatusCode != 302 || r.Header.Get("Location") != "/environment#forjas" {
		t.Fatalf("authorized: %d %s", r.StatusCode, b)
	}
	if c, _ := e.store.ForgejoConnection(t.Context(), out.Connection.ID); c.Username != "operadora" {
		t.Fatalf("who rendimiento acts as: %+v", c)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/forjas", "", me); !strings.Contains(b, `"forgejo":[{`) || !strings.Contains(b, `"authorized":true`) || strings.Contains(b, "acceso-") {
		t.Fatalf("forjas: %s", b)
	}

	// Webhooks: only what the connection's secret signed is heard.
	push := `{"ref":"refs/heads/main","after":"abc","repository":{"full_name":"tienda/catalogo"}}`
	deliver := func(sig string) int {
		req, _ := http.NewRequest("POST", e.srv.URL+forgejo.WebhookPath, strings.NewReader(push))
		req.Header.Set("X-Forgejo-Signature", sig)
		req.Header.Set("X-Forgejo-Event", "push")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if code := deliver(forgejo.Sign("otro", []byte(push))); code != 401 {
		t.Fatalf("another secret: %d", code)
	}
	sec, _ := e.s.Forgejo.Keys.Load(t.Context(), out.Connection.ID)
	if code := deliver(forgejo.Sign(sec.WebhookSecret, []byte(push))); code != 200 {
		t.Fatalf("its secret: %d", code)
	}

	// The wizard's repositories, with their Forgejo's address in front.
	host := forgejo.Host(fj.URL)
	if _, b := gitlabCall(t, e, "GET", "/api/forjas/forgejo/1/repos", "", me); !strings.Contains(b, `"repo":"`+host+`/tienda/catalogo"`) {
		t.Fatalf("repos: %s", b)
	}

	// Ana links her Forgejo account and signs in with it as herself.
	fj.User = "ana"
	if err := e.store.SetMember(t.Context(), store.DefaultOrg, "ana-gh", store.MemberGuest, "p0dxD"); err != nil {
		t.Fatal(err)
	}
	ana := e.session(t, "ana-gh")
	res, _ = gitlabCall(t, e, "POST", "/api/me/identities/forgejo/1", "", ana)
	ck, state = stateOf(t, res)
	if r, b := gitlabCall(t, e, "GET", forgejo.CallbackPath+"?state="+state+"&code=codigo", "", ck, ana); r.StatusCode != 302 || r.Header.Get("Location") != "/cuentas" {
		t.Fatalf("linked: %d %s", r.StatusCode, b)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/me/identities", "", ana); !strings.Contains(b, `"forgejo":[{"id":1,"host":"`+host+`"}]`) || !strings.Contains(b, `"username":"ana"`) {
		t.Fatalf("identities: %s", b)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/setup/status", ""); strings.Contains(b, "signIn") && !strings.Contains(b, `"forja":"forgejo"`) {
		t.Fatalf("sign-in options: %s", b)
	}
	res, _ = gitlabCall(t, e, "GET", "/api/auth/forgejo/1", "")
	ck, state = stateOf(t, res)
	r, _ := gitlabCall(t, e, "GET", forgejo.CallbackPath+"?state="+state+"&code=codigo", "", ck)
	sess := cookieOf(r, sessionCookie)
	if r.StatusCode != 302 || sess == nil {
		t.Fatalf("sign in with Forgejo: %d", r.StatusCode)
	}
	if _, b := gitlabCall(t, e, "GET", "/api/me", "", sess); !strings.Contains(b, `"login":"ana-gh"`) {
		t.Fatalf("signed in as: %s", b)
	}
}
