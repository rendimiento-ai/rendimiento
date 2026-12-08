package secretos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rendimiento-ai/rendimiento/internal/bitbucket"
	"github.com/rendimiento-ai/rendimiento/internal/forgejo"
	gh "github.com/rendimiento-ai/rendimiento/internal/github"
	"github.com/rendimiento-ai/rendimiento/internal/gitlab"
	"github.com/rendimiento-ai/rendimiento/internal/sso"
)

// Credenciales keeps the GitHub App's credentials in the Caja (as
// api.CredentialStore).
type Credenciales struct{ Caja *Caja }

const nombreGitHub = "github-app"

// ErrYaHay: the GitHub App's credentials are kept already; they are never
// silently replaced.
var ErrYaHay = errors.New("the GitHub App's credentials are already kept")

// Load returns the credentials, or nil before setup has run.
func (c Credenciales) Load(ctx context.Context) (*gh.Credentials, error) {
	raw, ok, err := c.Caja.Leer(ctx, nombreGitHub)
	if err != nil || !ok {
		return nil, err
	}
	var cr gh.Credentials
	if err := json.Unmarshal(raw, &cr); err != nil {
		return nil, err
	}
	return &cr, nil
}

// Save keeps the credentials the first time.
func (c Credenciales) Save(ctx context.Context, cr *gh.Credentials) error {
	if _, ok, err := c.Caja.Leer(ctx, nombreGitHub); err != nil {
		return err
	} else if ok {
		return ErrYaHay
	}
	raw, err := json.Marshal(cr)
	if err != nil {
		return err
	}
	return c.Caja.Guardar(ctx, nombreGitHub, raw)
}

// LlavesIA keeps each organization's own AI key in the Caja (as
// ia.SecretKeys does in Kubernetes); the UI only sees its last four
// characters.
type LlavesIA struct{ Caja *Caja }

func nombreIA(orgID int64) string { return fmt.Sprintf("ia-org-%d", orgID) }

// OrgKey is the organization's key ("" when it has none).
func (l LlavesIA) OrgKey(ctx context.Context, orgID int64) (string, error) {
	raw, _, err := l.Caja.Leer(ctx, nombreIA(orgID))
	return string(raw), err
}

// KeyHint is the key's last four characters ("" when none).
func (l LlavesIA) KeyHint(ctx context.Context, orgID int64) (string, error) {
	key, err := l.OrgKey(ctx, orgID)
	if err != nil || len(key) < 8 {
		return "", err
	}
	return "…" + key[len(key)-4:], nil
}

// SetOrgKey keeps the organization's key; an empty one removes it.
func (l LlavesIA) SetOrgKey(ctx context.Context, orgID int64, key string) error {
	if key == "" {
		return l.Caja.Borrar(ctx, nombreIA(orgID))
	}
	return l.Caja.Guardar(ctx, nombreIA(orgID), []byte(key))
}

// GitLab keeps each GitLab connection's secret in the Caja (as
// api.GitLabSecrets does in Kubernetes).
type GitLab struct{ Caja *Caja }

func nombreGitLab(id int64) string { return fmt.Sprintf("gitlab-%d", id) }

// Load is the connection's secret, nil when it has none.
func (g GitLab) Load(ctx context.Context, id int64) (*gitlab.Secret, error) {
	raw, ok, err := g.Caja.Leer(ctx, nombreGitLab(id))
	if err != nil || !ok {
		return nil, err
	}
	var s gitlab.Secret
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save creates or replaces it.
func (g GitLab) Save(ctx context.Context, id int64, s *gitlab.Secret) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return g.Caja.Guardar(ctx, nombreGitLab(id), raw)
}

// Bitbucket keeps each Bitbucket connection's secret in the Caja (as
// api.BitbucketSecrets does in Kubernetes).
type Bitbucket struct{ Caja *Caja }

func nombreBitbucket(id int64) string { return fmt.Sprintf("bitbucket-%d", id) }

// Load is the connection's secret, nil when it has none.
func (b Bitbucket) Load(ctx context.Context, id int64) (*bitbucket.Secret, error) {
	raw, ok, err := b.Caja.Leer(ctx, nombreBitbucket(id))
	if err != nil || !ok {
		return nil, err
	}
	var s bitbucket.Secret
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save creates or replaces it.
func (b Bitbucket) Save(ctx context.Context, id int64, s *bitbucket.Secret) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return b.Caja.Guardar(ctx, nombreBitbucket(id), raw)
}

// Forgejo keeps each Forgejo connection's secret in the Caja (as
// api.ForgejoSecrets does in Kubernetes).
type Forgejo struct{ Caja *Caja }

func nombreForgejo(id int64) string { return fmt.Sprintf("forgejo-%d", id) }

// Load is the connection's secret, nil when it has none.
func (f Forgejo) Load(ctx context.Context, id int64) (*forgejo.Secret, error) {
	raw, ok, err := f.Caja.Leer(ctx, nombreForgejo(id))
	if err != nil || !ok {
		return nil, err
	}
	var s forgejo.Secret
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// Save creates or replaces it.
func (f Forgejo) Save(ctx context.Context, id int64, s *forgejo.Secret) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return f.Caja.Guardar(ctx, nombreForgejo(id), raw)
}

// SSO keeps each sign-in connection's secret (an OpenID Connect client's
// secret, or a directory's service password) in the Caja (as
// api.SSOSecrets does in Kubernetes).
type SSO struct{ Caja *Caja }

func nombreSSO(id int64) string { return fmt.Sprintf("sso-%d", id) }

// Load is the connection's secret, "" when it has none.
func (s SSO) Load(ctx context.Context, id int64) (string, error) {
	raw, ok, err := s.Caja.Leer(ctx, nombreSSO(id))
	if err != nil || !ok {
		return "", err
	}
	return string(raw), nil
}

// Save creates or replaces it.
func (s SSO) Save(ctx context.Context, id int64, secret string) error {
	return s.Caja.Guardar(ctx, nombreSSO(id), []byte(secret))
}

// Delete forgets it.
func (s SSO) Delete(ctx context.Context, id int64) error {
	return s.Caja.Borrar(ctx, nombreSSO(id))
}

func nombreFactor(id int64, account string) string {
	return fmt.Sprintf("sso-%d-%s", id, sso.FactorName(account))
}

// LoadFactor is a person's authenticator-app key at the connection, ""
// when they have none.
func (s SSO) LoadFactor(ctx context.Context, id int64, account string) (string, error) {
	raw, ok, err := s.Caja.Leer(ctx, nombreFactor(id, account))
	if err != nil || !ok {
		return "", err
	}
	return string(raw), nil
}

// SaveFactor keeps it.
func (s SSO) SaveFactor(ctx context.Context, id int64, account, key string) error {
	return s.Caja.Guardar(ctx, nombreFactor(id, account), []byte(key))
}

// DeleteFactor forgets it.
func (s SSO) DeleteFactor(ctx context.Context, id int64, account string) error {
	return s.Caja.Borrar(ctx, nombreFactor(id, account))
}
