// Package forgejo is the forja of a Forgejo or a Gitea of one's own,
// through their REST API (v1, which the two share). Forgejo fits in a
// small cluster (a Raspberry Pi's), where a GitLab of one's own asks for
// several gigabytes: with it, rendimiento keeps an app's code at home, and
// the mode «nothing external» (NADA_EXTERNO=1) still has a forja to sign
// in with.
//
// A person connects a Forgejo once, from the Environment page: its address
// and an OAuth2 application of theirs (its client id and secret). They
// authorize it on Forgejo, and rendimiento keeps the tokens it got and acts
// with them, refreshing them as they expire (every hour by default). On
// each app it creates from there, rendimiento adds the repository's webhook
// with a secret of the connection's: Forgejo signs each delivery with it
// (HMAC-SHA256, in X-Forgejo-Signature; Gitea's X-Gitea-Signature is the
// same).
//
// Inside rendimiento, a Forgejo app's InstallationID is its connection's id
// and its Repo starts with the connection's address without the scheme:
// git.example.lan/owner/repo. A GitLab's repositories are written the same
// way, so which forja a repository is on is told by the connections' hosts
// (Holds), never by the name alone.
package forgejo

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rendimiento-ai/rendimiento/internal/forja"
)

// Name is the forja's short name, as apps.forja says it (a Gitea is
// "forgejo" too: they speak the same API).
const Name = forja.Forgejo

// The scopes rendimiento asks for. A Forgejo or a Gitea that does not
// grant OAuth2 scopes of its own (the default) gives the token every
// permission of the account; one that does gives these: the repositories'
// code, branches, statuses, webhooks and pull requests, their comments,
// and who the account is. Signing in asks only for who the account is.
const (
	ScopeConnect = "write:repository write:issue read:user"
	ScopeSignIn  = "read:user"
)

// Secret is what a connection keeps out of the database: the OAuth2
// application's secret, the webhooks' secret, and the tokens rendimiento
// acts with.
type Secret struct {
	ClientSecret  string    `json:"client_secret"`
	WebhookSecret string    `json:"webhook_secret"`
	AccessToken   string    `json:"access_token,omitempty"`
	RefreshToken  string    `json:"refresh_token,omitempty"`
	Expires       time.Time `json:"expires,omitempty"`
}

// Keys keeps each connection's Secret: in a Kubernetes Secret, or sealed
// in the Caja (see api.ForgejoSecrets and secretos.Forgejo).
type Keys interface {
	// Load is the connection's secret, nil when it has none.
	Load(ctx context.Context, id int64) (*Secret, error)
	// Save creates or replaces it.
	Save(ctx context.Context, id int64, s *Secret) error
}

// Connection is one Forgejo rendimiento works with (a row of
// forgejo_connections, store.ForgejoConnection).
type Connection struct {
	ID       int64
	BaseURL  string // https://git.example.lan
	ClientID string // the OAuth2 application's client id
	Username string // who rendimiento acts as ("" until authorized)
}

// Connections is where the connections are listed (the store): a
// connection that is not there is ErrNotConnected.
type Connections interface {
	ForgejoConnection(ctx context.Context, id int64) (*Connection, error)
	ForgejoConnections(ctx context.Context) ([]*Connection, error)
}

// TokenLocker, when the Connections has it (the store's does, with a
// Postgres advisory lock), holds a connection's token refresh for one
// process at a time: Forgejo may replace the refresh token on each use, so
// two refreshing at once would clash.
type TokenLocker interface {
	LockToken(ctx context.Context, id int64) (release func(), err error)
}

// ErrNotConnected is a Forgejo app without its connection.
var ErrNotConnected = errors.New("Forgejo is not connected yet: connect it on the Environment page")

// Forja is Forgejo's forja, for every connection.
type Forja struct {
	Connections Connections
	Keys        Keys
	// BaseURL is rendimiento's own address: Forgejo sends people back to
	// BaseURL + CallbackPath, and webhooks to BaseURL + WebhookPath.
	BaseURL string
	HTTP    *http.Client

	mu sync.Mutex
	// secrets caches each connection's secret, so a token is not read
	// from Kubernetes on every call.
	secrets map[int64]*Secret
}

// CallbackPath is where Forgejo sends people back after authorizing (the
// OAuth2 application's redirect URI), and WebhookPath where it delivers.
const (
	CallbackPath = "/api/forjas/forgejo/callback"
	WebhookPath  = "/api/webhooks/forgejo"
)

var _ forja.Forja = (*Forja)(nil)

// Name is the forja's short name.
func (f *Forja) Name() string { return Name }

// Ready is nil once a Forgejo is connected.
func (f *Forja) Ready() error {
	if f == nil || f.Connections == nil {
		return ErrNotConnected
	}
	list, err := f.Connections.ForgejoConnections(context.Background())
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return ErrNotConnected
	}
	return nil
}

// Allows: a Forgejo is connected on purpose, and only its repositories
// that an administrator made apps of are built, so every account counts.
func (f *Forja) Allows(string) bool { return true }

// Holds says whether repo (git.example.lan/owner/repo) is on one of the
// Forgejos connected here: the platform asks it to tell a Forgejo's
// repository from a GitLab's, which are written alike.
func (f *Forja) Holds(ctx context.Context, repo string) bool {
	if f == nil || f.Connections == nil {
		return false
	}
	list, err := f.Connections.ForgejoConnections(ctx)
	if err != nil {
		return false
	}
	for _, c := range list {
		if strings.HasPrefix(strings.ToLower(repo), strings.ToLower(Host(c.BaseURL))+"/") {
			return true
		}
	}
	return false
}

// client is the HTTP client (30 seconds at most per request by default).
func (f *Forja) client() *http.Client {
	if f.HTTP != nil {
		return f.HTTP
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// Host is the connection's address without its scheme, the start of its
// apps' Repo: "git.example.lan", "codeberg.org", "example.com:3000/git".
func Host(baseURL string) string {
	u, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil || u.Host == "" {
		return strings.TrimRight(baseURL, "/")
	}
	return strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
}

// NormalizeURL checks a Forgejo's address and writes it one way:
// https://git.example.lan, without a trailing slash. Plain http is only
// for an address on this network (a name without dots, .lan, .local,
// .internal, .home.arpa, localhost or an IP), where there may be no
// certificate; a Forgejo in the same cluster is
// http://forgejo-http.forgejo.svc.cluster.local:3000.
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("a Forgejo's address is missing, like https://git.example.lan")
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q is not a Forgejo address like https://git.example.lan", raw)
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !local(u.Hostname()) {
			return "", fmt.Errorf("%s: a Forgejo on the internet is reached with https", raw)
		}
	default:
		return "", fmt.Errorf("%q is not a Forgejo address like https://git.example.lan", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/"), nil
}

// local says whether a host name is on this network.
func local(host string) bool {
	host = strings.ToLower(host)
	if host == "localhost" || !strings.Contains(host, ".") || strings.Count(host, ":") > 1 {
		return true
	}
	for _, s := range []string{".lan", ".local", ".internal", ".home.arpa"} {
		if strings.HasSuffix(host, s) {
			return true
		}
	}
	return strings.Trim(host, "0123456789.") == ""
}

// connection is a connection and its secret.
func (f *Forja) connection(ctx context.Context, id int64) (*Connection, *Secret, error) {
	if f == nil || f.Connections == nil {
		return nil, nil, ErrNotConnected
	}
	c, err := f.Connections.ForgejoConnection(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	sec, err := f.secret(ctx, id, false)
	if err != nil {
		return nil, nil, err
	}
	return c, sec, nil
}

// secret is the connection's secret, cached; fresh reads it again.
func (f *Forja) secret(ctx context.Context, id int64, fresh bool) (*Secret, error) {
	f.mu.Lock()
	cached := f.secrets[id]
	f.mu.Unlock()
	if cached != nil && !fresh {
		return cached, nil
	}
	if f.Keys == nil {
		return nil, ErrNotConnected
	}
	sec, err := f.Keys.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	if sec == nil {
		return nil, ErrNotConnected
	}
	f.remember(id, sec)
	return sec, nil
}

// remember caches a connection's secret.
func (f *Forja) remember(id int64, sec *Secret) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cache(id, sec)
}

// cache is remember with f.mu already held.
func (f *Forja) cache(id int64, sec *Secret) {
	if f.secrets == nil {
		f.secrets = map[int64]*Secret{}
	}
	f.secrets[id] = sec
}

// Forget drops a connection's cached secret (it was connected again or
// removed).
func (f *Forja) Forget(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.secrets, id)
}

// fullName is the repository's owner/name on its Forgejo: repo without the
// connection's address.
func fullName(c *Connection, repo string) string {
	host := Host(c.BaseURL) + "/"
	if len(repo) >= len(host) && strings.EqualFold(repo[:len(host)], host) {
		return repo[len(host):]
	}
	return repo
}

// RepoOf is an app's Repo for a repository (owner/name) of the connection.
func RepoOf(c *Connection, name string) string {
	return Host(c.BaseURL) + "/" + strings.Trim(name, "/")
}

// CloneURL is where build pods clone a Forgejo app's repository from.
func (f *Forja) CloneURL(ctx context.Context, installation int64, repo string) (string, error) {
	if f == nil || f.Connections == nil {
		return "", ErrNotConnected
	}
	c, err := f.Connections.ForgejoConnection(ctx, installation)
	if err != nil {
		return "", err
	}
	return strings.TrimRight(c.BaseURL, "/") + "/" + fullName(c, repo) + ".git", nil
}
