package sso

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

var enc = base64.RawURLEncoding

// signer signs tokens as a provider would, with one of its keys.
type signer struct {
	alg string
	kid string
	key crypto.Signer
}

func (s signer) jwk() JWK {
	switch k := s.key.Public().(type) {
	case *rsa.PublicKey:
		return JWK{Kty: "RSA", Kid: s.kid, Use: "sig", N: enc.EncodeToString(k.N.Bytes()), E: enc.EncodeToString(big.NewInt(int64(k.E)).Bytes())}
	case *ecdsa.PublicKey:
		size := (k.Curve.Params().BitSize + 7) / 8
		return JWK{Kty: "EC", Kid: s.kid, Crv: k.Curve.Params().Name, X: enc.EncodeToString(k.X.FillBytes(make([]byte, size))), Y: enc.EncodeToString(k.Y.FillBytes(make([]byte, size)))}
	case ed25519.PublicKey:
		return JWK{Kty: "OKP", Kid: s.kid, Crv: "Ed25519", X: enc.EncodeToString(k)}
	}
	panic("unknown key")
}

func (s signer) sign(t *testing.T, claims map[string]any) string {
	t.Helper()
	h, _ := json.Marshal(map[string]any{"alg": s.alg, "kid": s.kid, "typ": "JWT"})
	p, _ := json.Marshal(claims)
	signed := enc.EncodeToString(h) + "." + enc.EncodeToString(p)
	var sig []byte
	var err error
	switch s.alg {
	case "RS256":
		d := sha256.Sum256([]byte(signed))
		sig, err = rsa.SignPKCS1v15(rand.Reader, s.key.(*rsa.PrivateKey), crypto.SHA256, d[:])
	case "PS256":
		d := sha256.Sum256([]byte(signed))
		sig, err = rsa.SignPSS(rand.Reader, s.key.(*rsa.PrivateKey), crypto.SHA256, d[:], &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	case "ES256":
		d := sha256.Sum256([]byte(signed))
		r, ss, e := ecdsa.Sign(rand.Reader, s.key.(*ecdsa.PrivateKey), d[:])
		err = e
		sig = append(r.FillBytes(make([]byte, 32)), ss.FillBytes(make([]byte, 32))...)
	case "EdDSA":
		sig = ed25519.Sign(s.key.(ed25519.PrivateKey), []byte(signed))
	}
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + enc.EncodeToString(sig)
}

func rsaSigner(t *testing.T, kid string) signer {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return signer{alg: "RS256", kid: kid, key: k}
}

func TestVerifyWithEachAlgorithm(t *testing.T) {
	r := rsaSigner(t, "r")
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	_, ed, _ := ed25519.GenerateKey(rand.Reader)
	for _, s := range []signer{r, {alg: "PS256", kid: "p", key: r.key}, {alg: "ES256", kid: "e", key: ec}, {alg: "EdDSA", kid: "d", key: ed}} {
		tok := s.sign(t, map[string]any{"sub": "1"})
		h, signed, _, sig, err := parseJWS(tok)
		if err != nil {
			t.Fatal(err)
		}
		if err := verifyWith(s.jwk(), h.Alg, signed, sig); err != nil {
			t.Errorf("%s: %v", s.alg, err)
		}
		// One byte changed in what was signed.
		bad := append([]byte{}, signed...)
		bad[len(bad)-2] ^= 1
		if verifyWith(s.jwk(), h.Alg, bad, sig) == nil {
			t.Errorf("%s: a changed token passed", s.alg)
		}
	}
	// A key may not be used for an algorithm it does not say.
	k := r.jwk()
	k.Alg = "RS512"
	tok := r.sign(t, map[string]any{"sub": "1"})
	h, signed, _, sig, _ := parseJWS(tok)
	if verifyWith(k, h.Alg, signed, sig) == nil {
		t.Error("a key for RS512 checked an RS256 signature")
	}
	// Nor an RSA key for ES256, nor a short RSA key.
	if verifyWith(r.jwk(), "ES256", signed, sig) == nil {
		t.Error("an RSA key checked ES256")
	}
	small, _ := rsa.GenerateKey(rand.Reader, 1024)
	if verifyWith(signer{alg: "RS256", key: small}.jwk(), "RS256", signed, sig) == nil {
		t.Error("a 1024-bit key was accepted")
	}
}

// fakeProvider is an OpenID Connect provider in a test.
type fakeProvider struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	signers []signer // the keys it publishes
	signAs  signer   // the key it signs with
	claims  map[string]any
	info    map[string]any
	codes   map[string]string // code -> PKCE challenge
	nonce   string
	basic   bool // whether the token request came with basic auth
	alg     string
}

func newProvider(t *testing.T) *fakeProvider {
	p := &fakeProvider{t: t, codes: map[string]string{}}
	s := rsaSigner(t, "one")
	p.signers, p.signAs = []signer{s}, s
	mux := http.NewServeMux()
	mux.HandleFunc("/realm/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(Discovery{
			Issuer: p.issuer(), AuthorizationEndpoint: p.srv.URL + "/realm/auth", TokenEndpoint: p.srv.URL + "/realm/token",
			UserinfoEndpoint: p.srv.URL + "/realm/userinfo", JWKSURI: p.srv.URL + "/realm/keys",
		})
	})
	mux.HandleFunc("/realm/keys", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		var set JWKS
		for _, s := range p.signers {
			set.Keys = append(set.Keys, s.jwk())
		}
		json.NewEncoder(w).Encode(set)
	})
	mux.HandleFunc("/realm/token", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		defer p.mu.Unlock()
		r.ParseForm()
		id, secret, ok := r.BasicAuth()
		p.basic = ok
		if !ok || id != "rendimiento" || secret != "s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_client"})
			return
		}
		want, ok := p.codes[r.Form.Get("code")]
		delete(p.codes, r.Form.Get("code"))
		if !ok || Challenge(r.Form.Get("code_verifier")) != want || r.Form.Get("redirect_uri") != "https://rendimiento.example.lan/api/auth/oidc/callback" {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		claims := map[string]any{"iss": p.issuer(), "aud": "rendimiento", "sub": "f00", "nonce": p.nonce,
			"exp": time.Now().Add(5 * time.Minute).Unix(), "iat": time.Now().Unix()}
		for k, v := range p.claims {
			claims[k] = v
		}
		json.NewEncoder(w).Encode(map[string]string{"id_token": p.signAs.sign(t, claims), "access_token": "at", "token_type": "Bearer"})
	})
	mux.HandleFunc("/realm/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(p.info)
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakeProvider) issuer() string { return p.srv.URL + "/realm" }

func (p *fakeProvider) cfg() OIDCConfig {
	return OIDCConfig{Issuer: p.issuer(), ClientID: "rendimiento"}
}

const testRedirect = "https://rendimiento.example.lan" + CallbackPath

// signIn does what a browser does: go to the provider, come back with a
// code, and the platform finishes.
func (p *fakeProvider) signIn(o *OIDC) (*Person, error) {
	st := Start{State: "st", Nonce: "n-123", Verifier: "verifier-verifier-verifier-verifier-verifier"}
	to, err := o.AuthorizeURL(context.Background(), p.cfg(), testRedirect, st)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(to)
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("nonce") != st.Nonce || q.Get("state") != st.State || q.Get("scope") != "openid profile email" {
		p.t.Fatalf("the authorization address lacks what it needs: %s", to)
	}
	p.mu.Lock()
	p.codes["code-1"] = q.Get("code_challenge")
	if p.nonce == "" {
		p.nonce = q.Get("nonce")
	}
	p.mu.Unlock()
	return o.Finish(context.Background(), p.cfg(), "s3cret", "code-1", testRedirect, st)
}

func TestOIDCSignIn(t *testing.T) {
	p := newProvider(t)
	p.claims = map[string]any{"preferred_username": "Ana.Lopez", "name": "Ana López", "email": "ana@example.lan", "groups": []string{"casa-admins", "otros"}}
	o := &OIDC{}
	who, err := p.signIn(o)
	if err != nil {
		t.Fatal(err)
	}
	if who.ID != "f00" || who.Username != "ana.lopez" || who.Name != "Ana López" || who.Email != "ana@example.lan" || len(who.Groups) != 2 {
		t.Fatalf("who: %+v", who)
	}
	if !p.basic {
		t.Error("the client's secret did not go with basic auth")
	}
	if RoleFor(who.Groups, []GroupRole{{"casa-admins", RoleAdmin}, {"otros", RoleGuest}}) != RoleAdmin {
		t.Error("the group did not give the admin role")
	}
}

func TestOIDCGroupsFromUserinfo(t *testing.T) {
	p := newProvider(t)
	p.claims = map[string]any{"preferred_username": "ana"}
	p.info = map[string]any{"sub": "f00", "groups": []string{"casa"}}
	who, err := p.signIn(&OIDC{})
	if err != nil {
		t.Fatal(err)
	}
	if len(who.Groups) != 1 || who.Groups[0] != "casa" {
		t.Fatalf("groups: %v", who.Groups)
	}
	// Userinfo for someone else is not believed.
	p.info = map[string]any{"sub": "otra", "groups": []string{"casa"}}
	p.nonce = ""
	who, err = p.signIn(&OIDC{})
	if err != nil {
		t.Fatal(err)
	}
	if len(who.Groups) != 0 {
		t.Fatalf("groups from another person's userinfo: %v", who.Groups)
	}
}

func TestOIDCRefusesBadTokens(t *testing.T) {
	cases := map[string]func(p *fakeProvider){
		"another nonce":    func(p *fakeProvider) { p.nonce = "otra" },
		"another audience": func(p *fakeProvider) { p.claims = map[string]any{"aud": "otro-cliente"} },
		"another issuer":   func(p *fakeProvider) { p.claims = map[string]any{"iss": "https://malo.example.com"} },
		"expired":          func(p *fakeProvider) { p.claims = map[string]any{"exp": time.Now().Add(-10 * time.Minute).Unix()} },
		"not yet":          func(p *fakeProvider) { p.claims = map[string]any{"nbf": time.Now().Add(10 * time.Minute).Unix()} },
		"no sub":           func(p *fakeProvider) { p.claims = map[string]any{"sub": ""} },
		"other azp":        func(p *fakeProvider) { p.claims = map[string]any{"aud": []string{"rendimiento", "x"}, "azp": "x"} },
		"several, no azp":  func(p *fakeProvider) { p.claims = map[string]any{"aud": []string{"rendimiento", "x"}} },
		"unknown key": func(p *fakeProvider) {
			p.signAs = rsaSigner(p.t, "one") // same kid, another key
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			p := newProvider(t)
			change(p)
			if p.claims == nil {
				p.claims = map[string]any{}
			}
			if _, ok := p.claims["preferred_username"]; !ok {
				p.claims["preferred_username"] = "ana"
			}
			if _, err := p.signIn(&OIDC{}); err == nil {
				t.Fatal("the sign-in passed")
			}
		})
	}
}

func TestOIDCRefusesHS256AndNone(t *testing.T) {
	p := newProvider(t)
	o := &OIDC{}
	claims := map[string]any{"iss": p.issuer(), "aud": "rendimiento", "sub": "f00", "nonce": "n", "exp": time.Now().Add(time.Minute).Unix()}
	payload, _ := json.Marshal(claims)
	for _, alg := range []string{"HS256", "none"} {
		h, _ := json.Marshal(map[string]any{"alg": alg})
		signed := enc.EncodeToString(h) + "." + enc.EncodeToString(payload)
		mac := hmac.New(sha256.New, []byte("s3cret"))
		mac.Write([]byte(signed))
		tok := signed + "." + enc.EncodeToString(mac.Sum(nil))
		if _, err := o.Verify(context.Background(), p.cfg(), tok, "n"); err == nil || !strings.Contains(err.Error(), "not accepted") {
			t.Errorf("%s: %v", alg, err)
		}
	}
}

func TestOIDCRotatedKey(t *testing.T) {
	p := newProvider(t)
	p.claims = map[string]any{"preferred_username": "ana"}
	now := time.Now()
	o := &OIDC{Now: func() time.Time { return now }}
	if _, err := p.signIn(o); err != nil {
		t.Fatal(err)
	}
	// The provider rotates: a new key, with a new kid.
	two := rsaSigner(t, "two")
	p.mu.Lock()
	p.signers, p.signAs = append(p.signers, two), two
	p.mu.Unlock()
	p.nonce = ""
	// Right away, the keys are not read again (at most once a minute)...
	if _, err := p.signIn(o); err == nil {
		t.Fatal("a token signed with a key never read passed")
	}
	// ...but a minute later they are.
	now = now.Add(2 * time.Minute)
	if _, err := p.signIn(o); err != nil {
		t.Fatalf("after the rotation: %v", err)
	}
}

func TestOIDCIssuerMustMatch(t *testing.T) {
	p := newProvider(t)
	cfg := p.cfg()
	cfg.Issuer += "/" // what the provider does not say it is
	if _, err := (&OIDC{}).Discover(context.Background(), cfg.Issuer); err == nil {
		t.Fatal("a different issuer passed")
	}
}

func TestNormalizeIssuer(t *testing.T) {
	ok := map[string]string{
		"https://SSO.example.com/realms/casa":          "https://sso.example.com/realms/casa",
		"https://auth.example.com/application/o/rend/": "https://auth.example.com/application/o/rend/",
		"http://keycloak.sso.svc:8080/realms/casa":     "http://keycloak.sso.svc:8080/realms/casa",
		"http://192.168.1.20/realms/casa":              "http://192.168.1.20/realms/casa",
	}
	for in, want := range ok {
		if got, err := NormalizeIssuer(in); err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "http://sso.example.com", "ftp://x", "https://u:p@sso.example.com", "https://sso.example.com/?a=1"} {
		if _, err := NormalizeIssuer(bad); err == nil {
			t.Errorf("%q passed", bad)
		}
	}
}

func TestPersonOf(t *testing.T) {
	cfg := OIDCConfig{GroupsClaim: "roles", UsernameClaim: "upn"}
	p, err := personOf(cfg, map[string]any{"sub": "1", "upn": "Ana@Example.com", "email": "ana@example.com", "email_verified": false, "roles": "a, b"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Username != "ana" || p.Email != "" || len(p.Groups) != 2 || p.Groups[1] != "b" {
		t.Fatalf("%+v", p)
	}
	if _, err := personOf(OIDCConfig{}, map[string]any{"sub": "1"}); err == nil {
		t.Fatal("a person with no username passed")
	}
}
