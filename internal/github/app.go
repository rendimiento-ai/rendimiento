// Package github talks to GitHub as a GitHub App: short-lived installation
// tokens instead of personal access tokens, webhooks delivered for every
// installed repo, check runs for CI status and PRs for onboarding.
package github

import (
	"bytes"
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// Credentials are produced once by the manifest flow and stored in a Kubernetes Secret.
type Credentials struct {
	AppID         int64  `json:"id"`
	Slug          string `json:"slug"`
	PrivateKey    string `json:"pem"`
	WebhookSecret string `json:"webhook_secret"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	HTMLURL       string `json:"html_url"`
}

// App is the GitHub App: it signs JWTs with its private key and exchanges them for installation
// tokens.
type App struct {
	creds   Credentials
	key     *rsa.PrivateKey
	BaseURL string // API base; https://api.github.com by default
	HTTP    *http.Client

	mu     sync.Mutex
	tokens map[int64]cachedToken

	// accounts, when set, are the only accounts whose installations count:
	// a public App can be installed by anyone, and those are ignored.
	accounts []string
}

// SetAccounts limits the App to installations on these accounts (user or
// organization logins, any case); none allows every installation.
func (a *App) SetAccounts(accounts []string) { a.accounts = accounts }

// Allows reports whether an installation on the account login counts.
func (a *App) Allows(login string) bool {
	if len(a.accounts) == 0 {
		return true
	}
	for _, acc := range a.accounts {
		if strings.EqualFold(acc, login) {
			return true
		}
	}
	return false
}

type cachedToken struct {
	token   string
	expires time.Time
}

// New parses the App's private key.
func New(c Credentials) (*App, error) {
	block, _ := pem.Decode([]byte(c.PrivateKey))
	if block == nil {
		return nil, errors.New("github app private key is not PEM")
	}
	var key *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		key = k
	} else if k, err2 := x509.ParsePKCS8PrivateKey(block.Bytes); err2 == nil {
		rk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("github app key is not RSA")
		}
		key = rk
	} else {
		return nil, fmt.Errorf("parse github app key: %w", err)
	}
	return &App{creds: c, key: key, tokens: map[int64]cachedToken{}}, nil
}

// Credentials returns what the App was created with.
func (a *App) Credentials() Credentials { return a.creds }

// APIBase is GitHub's API address. GITHUB_API_URL changes it, for tests of
// an installed rendimiento against a stand-in (hack/github-de-prueba.py).
var APIBase = "https://api.github.com"

// base is GitHub's API address (changed in tests).
func (a *App) base() string {
	if a.BaseURL != "" {
		return a.BaseURL
	}
	return APIBase
}

// client is the HTTP client (30 seconds at most per request by default).
func (a *App) client() *http.Client {
	if a.HTTP != nil {
		return a.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// JWT authenticates as the app itself (RS256, 9 minute lifetime).
func (a *App) JWT(now time.Time) (string, error) {
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-60 * time.Second).Unix(), // allow for clock drift
		"exp": now.Add(9 * time.Minute).Unix(),
		"iss": fmt.Sprint(a.creds.AppID),
	})
	signing := header + "." + enc.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, a.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// InstallationToken returns a cached token for the installation, refreshing
// it five minutes before expiry. Tokens are valid for one hour.
func (a *App) InstallationToken(ctx context.Context, installationID int64) (string, error) {
	return a.InstallationTokenFor(ctx, installationID, 5*time.Minute)
}

// InstallationTokenFor returns a token that stays valid for at least
// atLeast: the cached one when it has that long left, else a new one.
func (a *App) InstallationTokenFor(ctx context.Context, installationID int64, atLeast time.Duration) (string, error) {
	a.mu.Lock()
	if t, ok := a.tokens[installationID]; ok && time.Until(t.expires) > atLeast {
		a.mu.Unlock()
		return t.token, nil
	}
	a.mu.Unlock()
	jwt, err := a.JWT(time.Now())
	if err != nil {
		return "", err
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := a.do(ctx, "Bearer "+jwt, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", installationID), nil, &out); err != nil {
		return "", err
	}
	a.mu.Lock()
	a.tokens[installationID] = cachedToken{out.Token, out.ExpiresAt}
	a.mu.Unlock()
	return out.Token, nil
}

// Installation is the App installed on one account (user or organization).
type Installation struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
	} `json:"account"`
}

// Installations lists the accounts the App is installed on (those it
// allows: see SetAccounts).
func (a *App) Installations(ctx context.Context) ([]Installation, error) {
	jwt, err := a.JWT(time.Now())
	if err != nil {
		return nil, err
	}
	var all []Installation
	if err := a.do(ctx, "Bearer "+jwt, http.MethodGet, "/app/installations?per_page=100", nil, &all); err != nil {
		return nil, err
	}
	out := []Installation{}
	for _, i := range all {
		if a.Allows(i.Account.Login) {
			out = append(out, i)
		}
	}
	return out, nil
}

// Installation returns one installation the App allows, or an error.
func (a *App) Installation(ctx context.Context, id int64) (*Installation, error) {
	insts, err := a.Installations(ctx)
	if err != nil {
		return nil, err
	}
	for _, i := range insts {
		if i.ID == id {
			return &i, nil
		}
	}
	return nil, fmt.Errorf("installation %d is not one rendimiento uses", id)
}

// Client returns an API client acting as the given installation.
func (a *App) Client(installationID int64) *Client {
	return &Client{app: a, installation: installationID}
}

// do performs a JSON API call. A nil out discards the response body.
func (a *App) do(ctx context.Context, auth, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	url := path
	if !strings.HasPrefix(path, "http") {
		url = a.base() + path
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		e := &APIError{Status: resp.StatusCode, Method: method, Path: path, Body: string(msg)}
		if resp.StatusCode == http.StatusUnauthorized {
			e.Reloj = desfase(resp.Header.Get("Date"), time.Now())
		}
		return e
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// APIError is a non-2xx response from the GitHub API.
type APIError struct {
	Status       int
	Method, Path string
	Body         string
	// Reloj is how far this computer's clock is ahead of GitHub's (behind
	// when negative), on a 401 when it is over a minute: GitHub then
	// refuses the app's signature as "Bad credentials".
	Reloj time.Duration
}

// Error implements error.
func (e *APIError) Error() string {
	msg := fmt.Sprintf("github %s %s: %d %s", e.Method, e.Path, e.Status, strings.TrimSpace(e.Body))
	if e.Reloj != 0 {
		cuanto, hacia := e.Reloj, "ahead of"
		if cuanto < 0 {
			cuanto, hacia = -cuanto, "behind"
		}
		msg += fmt.Sprintf("; this computer's clock is %s %s GitHub's, so GitHub refuses its signature: set the clock right (on Windows: Settings → Time → Sync now, then wsl --shutdown) and try again", duracion(cuanto), hacia)
	}
	return msg
}

// Is makes errors.Is find forja.ErrNotFound in a 404, and forja.ErrConflict
// in a 409 (a merge whose head moved).
func (e *APIError) Is(target error) bool {
	switch target {
	case forja.ErrNotFound:
		return e.Status == http.StatusNotFound
	case forja.ErrConflict:
		return e.Status == http.StatusConflict
	}
	return false
}

// Says is the sentence GitHub gave for refusing, without the rest of its
// answer ("" when its answer has none): see forja.Says.
func (e *APIError) Says() string {
	var body struct {
		Message string `json:"message"`
		// Errors say what a "Validation Failed" was about.
		Errors []struct {
			Message string `json:"message"`
			Code    string `json:"code"`
			Field   string `json:"field"`
		} `json:"errors"`
	}
	if json.Unmarshal([]byte(e.Body), &body) != nil || body.Message == "" {
		return ""
	}
	says := strings.TrimSuffix(body.Message, ".")
	for _, er := range body.Errors {
		switch {
		case er.Message != "":
			says += ": " + strings.TrimSuffix(er.Message, ".")
		case er.Field != "":
			says += ": " + er.Field + " " + er.Code
		}
	}
	return says
}

// desfase is how far now is from a response's Date header, when over a
// minute (the signature allows for one); 0 otherwise or without a date.
func desfase(date string, now time.Time) time.Duration {
	t, err := http.ParseTime(date)
	if err != nil {
		return 0
	}
	d := now.Sub(t)
	if d < time.Minute && d > -time.Minute {
		return 0
	}
	return d
}

// duracion says a clock difference in hours and minutes ("10 h", "5 h 3 min", "4 min").
func duracion(d time.Duration) string {
	d = d.Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	}
	return fmt.Sprintf("%d h %d min", h, m)
}

// IsNotFound reports whether err is a GitHub 404.
func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// VerifyWebhook checks X-Hub-Signature-256 in constant time.
func VerifyWebhook(secret string, body []byte, signature string) bool {
	sig, ok := strings.CutPrefix(signature, "sha256=")
	if !ok || secret == "" {
		return false
	}
	want, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), want)
}

// FreshInstallationToken mints a new token (valid one hour) instead of
// reusing a cached one, for jobs that need the full hour, such as Renovate.
func (a *App) FreshInstallationToken(ctx context.Context, installationID int64) (string, error) {
	jwt, err := a.JWT(time.Now())
	if err != nil {
		return "", err
	}
	var out struct {
		Token string `json:"token"`
	}
	return out.Token, a.do(ctx, "Bearer "+jwt, http.MethodPost, fmt.Sprintf("/app/installations/%d/access_tokens", installationID), nil, &out)
}

// InstallationPermissions are what the account owner granted, e.g.
// {"contents": "write", "issues": "write"}. They lag the app's requested
// permissions until the owner accepts a change.
func (a *App) InstallationPermissions(ctx context.Context, installationID int64) (map[string]string, error) {
	jwt, err := a.JWT(time.Now())
	if err != nil {
		return nil, err
	}
	var out struct {
		Permissions map[string]string `json:"permissions"`
	}
	return out.Permissions, a.do(ctx, "Bearer "+jwt, http.MethodGet, fmt.Sprintf("/app/installations/%d", installationID), nil, &out)
}

// BotIdentity is the app's bot user, as commits and PRs show it:
// login "<slug>[bot]" and a noreply email tied to its user ID.
type BotIdentity struct {
	Login, Email string
}

// Bot returns the App's bot user, as commits and pull requests show it.
func (a *App) Bot(ctx context.Context) (*BotIdentity, error) {
	jwt, err := a.JWT(time.Now())
	if err != nil {
		return nil, err
	}
	var app struct {
		Slug string `json:"slug"`
	}
	if err := a.do(ctx, "Bearer "+jwt, http.MethodGet, "/app", nil, &app); err != nil {
		return nil, err
	}
	login := app.Slug + "[bot]"
	var user struct {
		ID int64 `json:"id"`
	}
	if err := a.do(ctx, "", http.MethodGet, "/users/"+url.PathEscape(login), nil, &user); err != nil {
		return nil, err
	}
	return &BotIdentity{Login: login, Email: fmt.Sprintf("%d+%s@users.noreply.github.com", user.ID, login)}, nil
}
