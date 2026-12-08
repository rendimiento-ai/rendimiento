// Package sso signs people in without a forja (encargo 113, decision 269
// point 4): with an OpenID Connect provider of one's own (Keycloak,
// Authentik, Authelia, Zitadel, Dex, or a Google Workspace) or with a
// directory (LDAP). Each organization connects its own; the groups the
// provider or the directory says a person is in can give them a role in
// that organization.
//
// The package only talks to the provider: it proves who someone is and
// which groups they are in. Where the connection is kept, which name the
// person signs in with and the session are the API's (internal/api/sso.go).
package sso

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strings"
)

// The two kinds of connection.
const (
	KindOIDC = "oidc"
	KindLDAP = "ldap"
)

// The roles a group can give, from least to most trusted (the same names as
// store.MemberGuest, MemberCollaborator and MemberAdmin; this package does
// not import the store).
const (
	RoleGuest        = "guest"
	RoleCollaborator = "collaborator"
	RoleAdmin        = "admin"
)

// rank orders roles: 0 for one that is none of them.
func rank(role string) int {
	switch role {
	case RoleGuest:
		return 1
	case RoleCollaborator:
		return 2
	case RoleAdmin:
		return 3
	}
	return 0
}

// GroupRole ties a group of the provider to a role in the organization.
type GroupRole struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}

// Person is who the provider says signed in.
type Person struct {
	// ID never changes for the account: the token's sub, or the entry's DN
	// in the directory.
	ID string
	// Username is the name they sign in with at the provider (ana).
	Username string
	Name     string
	Email    string
	Groups   []string
	// AMR and ACR are how the provider says it checked the person (an
	// OpenID Connect token's amr and acr); empty for a directory.
	AMR []string
	ACR string
}

// RoleFor is the most trusted role the person's groups give, or "" when
// none of them is tied to one. Groups compare without regard to case.
func RoleFor(groups []string, roles []GroupRole) string {
	in := map[string]bool{}
	for _, g := range groups {
		in[strings.ToLower(strings.TrimSpace(g))] = true
	}
	best := ""
	for _, gr := range roles {
		if in[strings.ToLower(strings.TrimSpace(gr.Group))] && rank(gr.Role) > rank(best) {
			best = gr.Role
		}
	}
	return best
}

// CheckRoles refuses a list of group roles with an unknown role, an empty
// group or a group twice; the answer is the list tidied (trimmed, in order
// of group).
func CheckRoles(roles []GroupRole) ([]GroupRole, error) {
	out := []GroupRole{}
	seen := map[string]bool{}
	for _, gr := range roles {
		gr.Group = strings.TrimSpace(gr.Group)
		if gr.Group == "" || len(gr.Group) > 500 {
			return nil, errors.New("a group's name is missing")
		}
		if rank(gr.Role) == 0 {
			return nil, fmt.Errorf("the role for %s must be guest, collaborator or admin", gr.Group)
		}
		k := strings.ToLower(gr.Group)
		if seen[k] {
			return nil, fmt.Errorf("the group %s is listed twice", gr.Group)
		}
		seen[k] = true
		out = append(out, gr)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Group) < strings.ToLower(out[j].Group) })
	return out, nil
}

// Username is a provider's name made fit for a login: lower case, letters,
// digits, dots, dashes and underscores; an email's part before the @. It is
// "" when nothing usable is left.
func Username(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('.')
		}
	}
	out := strings.Trim(b.String(), ".-")
	if len(out) > 64 {
		out = out[:64]
	}
	if out == "" || !(out[0] >= 'a' && out[0] <= 'z' || out[0] >= '0' && out[0] <= '9' || out[0] == '_') {
		return ""
	}
	return out
}

// Login is the name someone signs in with when their account is linked to
// no one: their username at the connection's domain (ana@sso.example.lan),
// like an unlinked GitLab or Forgejo account.
func Login(username, domain string) string {
	return username + "@" + domain
}

// Domain is the part after the @ of the logins a connection makes, from what
// an administrator wrote or, when they wrote nothing, from the provider's
// address. "" when it is not a host name.
func Domain(written, address string) string {
	d := strings.ToLower(strings.TrimSpace(written))
	if d == "" {
		if u, err := url.Parse(address); err == nil {
			d = strings.ToLower(u.Hostname())
		}
	}
	d = strings.TrimSuffix(d, ".")
	if d == "" || len(d) > 253 || net.ParseIP(d) != nil && strings.Contains(d, ":") {
		return ""
	}
	for _, label := range strings.Split(d, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return ""
			}
		}
	}
	return d
}

// local says whether a host is on this network: no dot, localhost, an
// address of a private range, or a name that only exists at home.
func local(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(host, "."))
	if h == "localhost" || !strings.Contains(h, ".") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	for _, s := range []string{".svc", ".cluster.local", ".local", ".lan", ".internal", ".home.arpa", ".localhost"} {
		if strings.HasSuffix(h, s) {
			return true
		}
	}
	return false
}

// Keys keeps each connection's secret: an OpenID Connect client's secret,
// or the directory's service password. In a Kubernetes Secret, or sealed in
// the Caja (see api.SSOSecrets and secretos.SSO). It is never answered to
// anyone: a connection's page only says whether it has one.
type Keys interface {
	// Load is the connection's secret, "" when it has none.
	Load(ctx context.Context, id int64) (string, error)
	// Save creates or replaces it.
	Save(ctx context.Context, id int64, secret string) error
	// Delete forgets it (the connection was deleted).
	Delete(ctx context.Context, id int64) error

	// The keys of people's authenticator apps (a directory's second
	// factor), kept by the connection and the person's account (their ID).
	// LoadFactor is "" when the person has none.
	LoadFactor(ctx context.Context, id int64, account string) (string, error)
	SaveFactor(ctx context.Context, id int64, account, key string) error
	DeleteFactor(ctx context.Context, id int64, account string) error
}

// FactorName is the name an account's app key is kept under: its hash, so
// a DN, which may hold anything, makes a valid name.
func FactorName(account string) string {
	sum := sha256.Sum256([]byte(account))
	return "f" + hex.EncodeToString(sum[:16])
}
