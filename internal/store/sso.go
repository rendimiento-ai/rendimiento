package store

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// SSOConnection is an OpenID Connect provider or a directory (LDAP) an
// organization signs in with (encargo 113, migration 0088). Its secret (the
// client's, or the directory's service password) is not here but with the
// platform's other secrets.
type SSOConnection struct {
	ID     int64  `json:"id"`
	OrgID  int64  `json:"orgId"`
	Kind   string `json:"kind"` // oidc or ldap
	Name   string `json:"name"`
	Domain string `json:"domain"`
	// Config is the kind's settings (sso.OIDCConfig or sso.LDAPConfig).
	Config     json.RawMessage `json:"config"`
	GroupRoles []GroupRole     `json:"groupRoles"`
	AddedBy    string          `json:"addedBy"`
	CreatedAt  time.Time       `json:"createdAt"`
}

// GroupRole ties a provider's group to a role in the connection's
// organization (sso.GroupRole).
type GroupRole struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}

// ErrDomainTaken: another connection already makes logins at that domain.
var ErrDomainTaken = errors.New("another sign-in connection already uses that domain")

const ssoCols = `id, org_id, kind, name, domain, config, group_roles, added_by, created_at`

func scanSSO(row pgx.Row) (*SSOConnection, error) {
	var c SSOConnection
	var roles []byte
	if err := row.Scan(&c.ID, &c.OrgID, &c.Kind, &c.Name, &c.Domain, &c.Config, &roles, &c.AddedBy, &c.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.GroupRoles = []GroupRole{}
	if len(roles) > 0 {
		if err := json.Unmarshal(roles, &c.GroupRoles); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

func domainTaken(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ErrDomainTaken
	}
	return err
}

// AddSSOConnection keeps a new connection.
func (s *Store) AddSSOConnection(ctx context.Context, c SSOConnection) (*SSOConnection, error) {
	roles, err := json.Marshal(nonNilRoles(c.GroupRoles))
	if err != nil {
		return nil, err
	}
	out, err := scanSSO(s.pool.QueryRow(ctx, `INSERT INTO sso_connections (org_id, kind, name, domain, config, group_roles, added_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+ssoCols, c.OrgID, c.Kind, c.Name, strings.ToLower(c.Domain), []byte(c.Config), roles, c.AddedBy))
	return out, domainTaken(err)
}

// UpdateSSOConnection changes a connection's name, domain, settings and
// group roles (not its organization or kind).
func (s *Store) UpdateSSOConnection(ctx context.Context, c SSOConnection) (*SSOConnection, error) {
	roles, err := json.Marshal(nonNilRoles(c.GroupRoles))
	if err != nil {
		return nil, err
	}
	out, err := scanSSO(s.pool.QueryRow(ctx, `UPDATE sso_connections SET name = $2, domain = $3, config = $4, group_roles = $5
		WHERE id = $1 RETURNING `+ssoCols, c.ID, c.Name, strings.ToLower(c.Domain), []byte(c.Config), roles))
	return out, domainTaken(err)
}

func nonNilRoles(r []GroupRole) []GroupRole {
	if r == nil {
		return []GroupRole{}
	}
	return r
}

// SSOConnection is one connection, or ErrNotFound.
func (s *Store) SSOConnection(ctx context.Context, id int64) (*SSOConnection, error) {
	return scanSSO(s.pool.QueryRow(ctx, `SELECT `+ssoCols+` FROM sso_connections WHERE id = $1`, id))
}

// SSOConnections lists an organization's connections (every one when orgID
// is 0), the oldest first.
func (s *Store) SSOConnections(ctx context.Context, orgID int64) ([]*SSOConnection, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+ssoCols+` FROM sso_connections WHERE $1 = 0 OR org_id = $1 ORDER BY id`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*SSOConnection{}
	for rows.Next() {
		c, err := scanSSO(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteSSOConnection forgets a connection. The memberships its groups
// gave go with it (sessions of people only those gave stop working); the
// accounts people linked stay, and work again if it is connected again.
func (s *Store) DeleteSSOConnection(ctx context.Context, id int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var org int64
	if err := tx.QueryRow(ctx, `DELETE FROM sso_connections WHERE id = $1 RETURNING org_id`, id).Scan(&org); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT login FROM org_members WHERE org_id = $1 AND added_by = $2`, org, SSOAddedBy(id))
	if err != nil {
		return err
	}
	logins, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, l := range logins {
		if err := lastAdmin(ctx, tx, org, l); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_members WHERE org_id = $1 AND lower(login) = lower($2)`, org, l); err != nil {
			return err
		}
		if err := forgetAppMembers(ctx, tx, org, l); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// SSOAddedBy is what a membership a connection's groups gave says in
// added_by: the groups keep it up to date at each sign-in, and invitations
// (any other added_by) are never touched by them.
func SSOAddedBy(id int64) string { return "sso:" + strconv.FormatInt(id, 10) }

// SyncGroupRole sets the membership the connection's groups give login in
// its organization, at a sign-in: role "" means its groups give none. An
// invitation (a membership added by a person) stays as it is: the groups
// only add, change and take away the memberships they gave. It answers the
// role login has now in the organization ("" when none).
func (s *Store) SyncGroupRole(ctx context.Context, c *SSOConnection, login, role string) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	by := SSOAddedBy(c.ID)
	var cur, curBy string
	err = tx.QueryRow(ctx, `SELECT role, added_by FROM org_members WHERE org_id = $1 AND lower(login) = lower($2) FOR UPDATE`, c.OrgID, login).Scan(&cur, &curBy)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if role == "" {
			return "", nil
		}
		if _, err := tx.Exec(ctx, `INSERT INTO org_members (org_id, login, role, added_by) VALUES ($1, $2, $3, $4)`, c.OrgID, login, role, by); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	case curBy != by || cur == role:
		// An invitation, or nothing changed.
		return cur, nil
	case role == "":
		// The groups no longer give a role: the membership they gave goes,
		// unless it is the organization's last administrator.
		if err := lastAdmin(ctx, tx, c.OrgID, login); err != nil {
			return cur, nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM org_members WHERE org_id = $1 AND lower(login) = lower($2)`, c.OrgID, login); err != nil {
			return "", err
		}
		if err := forgetAppMembers(ctx, tx, c.OrgID, login); err != nil {
			return "", err
		}
	default:
		if role != MemberAdmin {
			if err := lastAdmin(ctx, tx, c.OrgID, login); err != nil {
				return cur, nil
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE org_members SET role = $3 WHERE org_id = $1 AND lower(login) = lower($2)`, c.OrgID, login, role); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return role, nil
}
