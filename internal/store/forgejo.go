package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ForgejoConnection is one Forgejo or Gitea of one's own rendimiento works
// with (migration 0087). Its OAuth2 application's secret and its tokens
// are kept elsewhere (api.ForgejoSecrets).
type ForgejoConnection struct {
	ID        int64     `json:"id"`
	BaseURL   string    `json:"baseUrl"`  // https://git.example.lan
	ClientID  string    `json:"clientId"` // the OAuth2 application's client id
	Username  string    `json:"username"` // who rendimiento acts as ("" until authorized)
	AddedBy   string    `json:"addedBy"`
	CreatedAt time.Time `json:"createdAt"`
}

const forgejoCols = `id, base_url, client_id, username, added_by, created_at`

func scanForgejo(row pgx.Row) (*ForgejoConnection, error) {
	var c ForgejoConnection
	if err := row.Scan(&c.ID, &c.BaseURL, &c.ClientID, &c.Username, &c.AddedBy, &c.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// AddForgejoConnection keeps a new Forgejo, or the same address again with
// a new application (it is reconnected, keeping its id).
func (s *Store) AddForgejoConnection(ctx context.Context, baseURL, clientID, by string) (*ForgejoConnection, error) {
	return scanForgejo(s.pool.QueryRow(ctx, `INSERT INTO forgejo_connections (base_url, client_id, added_by) VALUES ($1, $2, $3)
		ON CONFLICT (lower(base_url)) DO UPDATE SET client_id = EXCLUDED.client_id, added_by = EXCLUDED.added_by
		RETURNING `+forgejoCols, baseURL, clientID, by))
}

// ForgejoConnection is one connection, or ErrNotFound.
func (s *Store) ForgejoConnection(ctx context.Context, id int64) (*ForgejoConnection, error) {
	return scanForgejo(s.pool.QueryRow(ctx, `SELECT `+forgejoCols+` FROM forgejo_connections WHERE id = $1`, id))
}

// ForgejoConnections lists every connection, the oldest first.
func (s *Store) ForgejoConnections(ctx context.Context) ([]*ForgejoConnection, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+forgejoCols+` FROM forgejo_connections ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ForgejoConnection{}
	for rows.Next() {
		c, err := scanForgejo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetForgejoUsername records who rendimiento acts as on the connection,
// once a person authorized it.
func (s *Store) SetForgejoUsername(ctx context.Context, id int64, username string) error {
	_, err := s.pool.Exec(ctx, `UPDATE forgejo_connections SET username = $2 WHERE id = $1`, id, username)
	return err
}

// DeleteForgejoConnection forgets a connection; its apps, if any, stay and
// cannot build until it is connected again.
func (s *Store) DeleteForgejoConnection(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM forgejo_connections WHERE id = $1`, id)
	return err
}
