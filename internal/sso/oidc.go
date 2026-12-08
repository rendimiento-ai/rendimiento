package sso

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// OIDCConfig is what an administrator writes to connect an OpenID Connect
// provider. The client's secret is not here: it is kept with the platform's
// secrets (Keys).
type OIDCConfig struct {
	// Issuer is the provider's address, as its tokens say it
	// (https://sso.example.lan/realms/casa for Keycloak,
	// https://auth.example.lan/application/o/rendimiento/ for Authentik).
	Issuer   string `json:"issuer"`
	ClientID string `json:"clientId"`
	// Scopes are asked for besides openid, profile and email: "groups" for
	// Dex, Authelia or Zitadel, when they give groups only on request.
	Scopes []string `json:"scopes,omitempty"`
	// GroupsClaim is the claim that lists the person's groups (groups when
	// empty).
	GroupsClaim string `json:"groupsClaim,omitempty"`
	// UsernameClaim is the claim with the name people know each other by
	// (preferred_username when empty; then the email's part before the @).
	UsernameClaim string `json:"usernameClaim,omitempty"`
	// RequireMFA refuses a sign-in whose token does not say the provider
	// asked for a second factor (UsedSecondFactor).
	RequireMFA bool `json:"requireMfa,omitempty"`
	// MFAAcr is an acr level that counts as a second factor (gold in a
	// Keycloak that maps it to one), besides the amr methods.
	MFAAcr string `json:"mfaAcr,omitempty"`
}

// CallbackPath is where every OpenID Connect provider sends people back:
// the redirect URI to register at the provider is the platform's address
// and this.
const CallbackPath = "/api/auth/oidc/callback"

// NormalizeIssuer checks an issuer's address: https (or http only at home),
// no user, query or fragment. The trailing slash is kept: some providers'
// tokens carry it (Authentik), and the issuer must match them exactly.
func NormalizeIssuer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("the provider's address (issuer) is missing")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q is not an issuer like https://sso.example.lan/realms/casa", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !local(u.Hostname()) {
			return "", fmt.Errorf("%s: a provider on the internet is reached with https", raw)
		}
	default:
		return "", fmt.Errorf("%q is not an issuer like https://sso.example.lan/realms/casa", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + u.Path, nil
}

// Discovery is what a provider says about itself
// (/.well-known/openid-configuration).
type Discovery struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	UserinfoEndpoint      string   `json:"userinfo_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
	Algorithms            []string `json:"id_token_signing_alg_values_supported"`
}

// OIDC talks to the OpenID Connect providers connected: it caches what
// each says about itself and its keys for a while.
type OIDC struct {
	HTTP *http.Client
	// Now is the clock (tests move it).
	Now func() time.Time

	mu    sync.Mutex
	cache map[string]*provider
}

type provider struct {
	disc    Discovery
	keys    JWKS
	fetched time.Time // discovery and keys
	keysAt  time.Time // the last time the keys were read
}

// How long what a provider said is trusted, and how often its keys may be
// read again because a token came signed with a key not seen yet.
const (
	cacheFor     = time.Hour
	keysAtMostIn = time.Minute
)

func (o *OIDC) now() time.Time {
	if o.Now != nil {
		return o.Now()
	}
	return time.Now()
}

func (o *OIDC) client() *http.Client {
	if o.HTTP != nil {
		return o.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Forget drops what is cached of an issuer (its connection changed).
func (o *OIDC) Forget(issuer string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	delete(o.cache, issuer)
}

// Discover reads what the provider says about itself, and checks that it
// says it is the issuer it was asked as.
func (o *OIDC) Discover(ctx context.Context, issuer string) (*Discovery, error) {
	p, err := o.provider(ctx, issuer, false)
	if err != nil {
		return nil, err
	}
	d := p.disc
	return &d, nil
}

func (o *OIDC) provider(ctx context.Context, issuer string, keysAgain bool) (*provider, error) {
	o.mu.Lock()
	p := o.cache[issuer]
	o.mu.Unlock()
	now := o.now()
	if p != nil && now.Sub(p.fetched) < cacheFor && (!keysAgain || now.Sub(p.keysAt) < keysAtMostIn) {
		return p, nil
	}
	var d Discovery
	if err := o.getJSON(ctx, strings.TrimSuffix(issuer, "/")+"/.well-known/openid-configuration", "", &d); err != nil {
		return nil, fmt.Errorf("reading the provider's configuration: %w", err)
	}
	if d.Issuer != issuer {
		return nil, fmt.Errorf("the provider says its issuer is %q, not %q: write it exactly as it says", d.Issuer, issuer)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" || d.JWKSURI == "" {
		return nil, errors.New("the provider's configuration has no authorization, token or keys address")
	}
	for _, a := range []string{d.AuthorizationEndpoint, d.TokenEndpoint, d.JWKSURI, d.UserinfoEndpoint} {
		if a == "" {
			continue
		}
		if u, err := url.Parse(a); err != nil || (u.Scheme != "https" && !(u.Scheme == "http" && local(u.Hostname()))) {
			return nil, fmt.Errorf("the provider gives an address that is not https: %s", a)
		}
	}
	var keys JWKS
	if err := o.getJSON(ctx, d.JWKSURI, "", &keys); err != nil {
		return nil, fmt.Errorf("reading the provider's keys: %w", err)
	}
	p = &provider{disc: d, keys: keys, fetched: now, keysAt: now}
	o.mu.Lock()
	if o.cache == nil {
		o.cache = map[string]*provider{}
	}
	o.cache[issuer] = p
	o.mu.Unlock()
	return p, nil
}

func (o *OIDC) getJSON(ctx context.Context, address, bearer string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := o.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered HTTP %d", address, res.StatusCode)
	}
	return json.Unmarshal(body, out)
}

// Start is what a sign-in carries through the provider's page: the state
// (checked when the person comes back), the nonce (checked in the token)
// and the PKCE verifier. All three are random and kept in a cookie.
type Start struct {
	State, Nonce, Verifier string
}

// AuthorizeURL is where the browser goes to sign in at the provider.
func (o *OIDC) AuthorizeURL(ctx context.Context, cfg OIDCConfig, redirect string, st Start) (string, error) {
	p, err := o.provider(ctx, cfg.Issuer, false)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(p.disc.AuthorizationEndpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", redirect)
	q.Set("scope", strings.Join(Scopes(cfg), " "))
	q.Set("state", st.State)
	q.Set("nonce", st.Nonce)
	q.Set("code_challenge", Challenge(st.Verifier))
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Scopes are the scopes asked for: openid, profile and email, and the
// connection's own.
func Scopes(cfg OIDCConfig) []string {
	out := []string{"openid", "profile", "email"}
	for _, s := range cfg.Scopes {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		dup := false
		for _, o := range out {
			dup = dup || o == s
		}
		if !dup {
			out = append(out, s)
		}
	}
	return out
}

// Challenge is PKCE's S256 challenge of a verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// Finish trades the code the provider gave for the person's tokens, checks
// the ID token (signature, issuer, audience, time and nonce) and answers
// who signed in and in which groups.
func (o *OIDC) Finish(ctx context.Context, cfg OIDCConfig, secret, code, redirect string, st Start) (*Person, error) {
	if code == "" {
		return nil, errors.New("the provider sent no code")
	}
	p, err := o.provider(ctx, cfg.Issuer, false)
	if err != nil {
		return nil, err
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {st.Verifier}}
	post := false
	if len(p.disc.TokenAuthMethods) > 0 {
		post = true
		for _, m := range p.disc.TokenAuthMethods {
			if m == "client_secret_basic" {
				post = false
			}
		}
	}
	if post {
		form.Set("client_id", cfg.ClientID)
		form.Set("client_secret", secret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.disc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if !post {
		req.SetBasicAuth(url.QueryEscape(cfg.ClientID), url.QueryEscape(secret))
	}
	res, err := o.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("asking the provider for the token: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var tok struct {
		IDToken     string `json:"id_token"`
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &tok)
	if res.StatusCode != http.StatusOK || tok.IDToken == "" {
		if tok.Error != "" {
			return nil, fmt.Errorf("the provider refused the code: %s %s", tok.Error, tok.Description)
		}
		return nil, fmt.Errorf("the provider gave no ID token (HTTP %d)", res.StatusCode)
	}
	claims, err := o.Verify(ctx, cfg, tok.IDToken, st.Nonce)
	if err != nil {
		return nil, err
	}
	// Some providers put groups and names only in userinfo (Authelia, or a
	// Keycloak without the mapper in the ID token).
	if p.disc.UserinfoEndpoint != "" && tok.AccessToken != "" && (claims[groupsClaim(cfg)] == nil || usernameOf(cfg, claims) == "") {
		var info map[string]any
		if err := o.getJSON(ctx, p.disc.UserinfoEndpoint, tok.AccessToken, &info); err == nil && info["sub"] == claims["sub"] {
			for k, v := range info {
				if _, ok := claims[k]; !ok {
					claims[k] = v
				}
			}
		}
	}
	return personOf(cfg, claims)
}

// Verify checks an ID token: signed by one of the provider's keys with an
// asymmetric algorithm, by this issuer, for this client, not expired and
// with this sign-in's nonce. It answers the token's claims.
func (o *OIDC) Verify(ctx context.Context, cfg OIDCConfig, raw, nonce string) (map[string]any, error) {
	h, signed, payload, sig, err := parseJWS(raw)
	if err != nil {
		return nil, fmt.Errorf("the ID token cannot be read: %w", err)
	}
	if !accepted(h.Alg) {
		return nil, fmt.Errorf("the ID token is signed with %q, which is not accepted", h.Alg)
	}
	err = o.verifySignature(ctx, cfg.Issuer, h, signed, sig, false)
	if err != nil {
		// A key the provider just rotated in: read its keys again.
		err = o.verifySignature(ctx, cfg.Issuer, h, signed, sig, true)
	}
	if err != nil {
		return nil, err
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, fmt.Errorf("the ID token's claims cannot be read: %w", err)
	}
	if iss, _ := claims["iss"].(string); iss != cfg.Issuer {
		return nil, fmt.Errorf("the ID token comes from %q, not from %q", iss, cfg.Issuer)
	}
	aud := audiences(claims["aud"])
	found := false
	for _, a := range aud {
		found = found || a == cfg.ClientID
	}
	if !found {
		return nil, errors.New("the ID token is not for this client")
	}
	if azp, ok := claims["azp"].(string); ok && azp != "" && azp != cfg.ClientID {
		return nil, errors.New("the ID token was given to another client")
	} else if len(aud) > 1 && !ok {
		return nil, errors.New("the ID token is for several clients and does not say which one asked")
	}
	now := o.now()
	const leeway = time.Minute
	exp, ok := number(claims["exp"])
	if !ok || now.After(time.Unix(exp, 0).Add(leeway)) {
		return nil, errors.New("the ID token has expired")
	}
	if nbf, ok := number(claims["nbf"]); ok && now.Add(leeway).Before(time.Unix(nbf, 0)) {
		return nil, errors.New("the ID token is not valid yet")
	}
	if iat, ok := number(claims["iat"]); ok && now.Add(leeway).Before(time.Unix(iat, 0)) {
		return nil, errors.New("the ID token was issued in the future")
	}
	got, _ := claims["nonce"].(string)
	if nonce == "" || subtle.ConstantTimeCompare([]byte(got), []byte(nonce)) != 1 {
		return nil, errors.New("the ID token is not from this sign-in (nonce)")
	}
	if sub, _ := claims["sub"].(string); sub == "" {
		return nil, errors.New("the ID token does not say who signed in (sub)")
	}
	return claims, nil
}

func (o *OIDC) verifySignature(ctx context.Context, issuer string, h jwsHeader, signed, sig []byte, again bool) error {
	p, err := o.provider(ctx, issuer, again)
	if err != nil {
		return err
	}
	for _, k := range p.keys.Keys {
		if h.Kid != "" && k.Kid != h.Kid {
			continue
		}
		if verifyWith(k, h.Alg, signed, sig) == nil {
			return nil
		}
	}
	return errors.New("the ID token is not signed by any of the provider's keys")
}

func audiences(v any) []string {
	switch a := v.(type) {
	case string:
		return []string{a}
	case []any:
		out := []string{}
		for _, x := range a {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func number(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

func groupsClaim(cfg OIDCConfig) string {
	if c := strings.TrimSpace(cfg.GroupsClaim); c != "" {
		return c
	}
	return "groups"
}

// usernameOf is the claim people know each other by, made fit for a login.
func usernameOf(cfg OIDCConfig, claims map[string]any) string {
	for _, c := range []string{strings.TrimSpace(cfg.UsernameClaim), "preferred_username", "email"} {
		if c == "" {
			continue
		}
		if s, ok := claims[c].(string); ok {
			if u := Username(s); u != "" {
				return u
			}
		}
	}
	return ""
}

// personOf reads who signed in from the token's claims (and userinfo's).
func personOf(cfg OIDCConfig, claims map[string]any) (*Person, error) {
	p := &Person{}
	p.ID, _ = claims["sub"].(string)
	p.Username = usernameOf(cfg, claims)
	if p.Username == "" {
		return nil, errors.New("the provider does not say the person's username (preferred_username or email)")
	}
	p.Name, _ = claims["name"].(string)
	if amr, ok := claims["amr"].([]any); ok {
		for _, m := range amr {
			if m, ok := m.(string); ok {
				p.AMR = append(p.AMR, m)
			}
		}
	}
	p.ACR, _ = claims["acr"].(string)
	if verified, ok := claims["email_verified"].(bool); !ok || verified {
		p.Email, _ = claims["email"].(string)
	}
	switch g := claims[groupsClaim(cfg)].(type) {
	case []any:
		for _, x := range g {
			if s, ok := x.(string); ok && s != "" {
				p.Groups = append(p.Groups, strings.TrimSpace(s))
			}
		}
	case string:
		for _, s := range strings.FieldsFunc(g, func(r rune) bool { return r == ',' || r == ' ' }) {
			p.Groups = append(p.Groups, strings.TrimSpace(s))
		}
	}
	return p, nil
}
