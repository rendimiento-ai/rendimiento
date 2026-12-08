package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
)

// SSOFactor is one person's authenticator app at a directory connection
// (migration 0090): the second factor asked after the password. The app's
// key is kept with the platform's secrets, not here; of the recovery codes
// only their hashes are.
type SSOFactor struct {
	ConnectionID int64 `json:"connectionId"`
	// Account is the person's account at the directory (their DN).
	Account string `json:"-"`
	Login   string `json:"login"`
	// LastStep is the step of the last app code taken.
	LastStep int64    `json:"-"`
	Recovery []string `json:"-"`
	// RecoveryLeft is how many recovery codes are still unused.
	RecoveryLeft int       `json:"recoveryLeft"`
	CreatedAt    time.Time `json:"createdAt"`
}

const factorCols = `connection_id, account, login, last_step, recovery, created_at`

func scanFactors(rows pgx.Rows) ([]SSOFactor, error) {
	defer rows.Close()
	out := []SSOFactor{}
	for rows.Next() {
		var f SSOFactor
		var rec []byte
		if err := rows.Scan(&f.ConnectionID, &f.Account, &f.Login, &f.LastStep, &rec, &f.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(rec, &f.Recovery); err != nil {
			return nil, err
		}
		f.RecoveryLeft = len(f.Recovery)
		out = append(out, f)
	}
	return out, rows.Err()
}

// SSOFactor is the person's app at the connection (ErrNotFound when they
// have none yet).
func (s *Store) SSOFactor(ctx context.Context, connection int64, account string) (*SSOFactor, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+factorCols+` FROM sso_factors WHERE connection_id = $1 AND account = $2`, connection, account)
	if err != nil {
		return nil, err
	}
	list, err := scanFactors(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// SaveSSOFactor keeps a person's newly set-up app (replacing one they had)
// with the step of the code that confirmed it and their recovery codes'
// hashes.
func (s *Store) SaveSSOFactor(ctx context.Context, f SSOFactor) error {
	rec, err := json.Marshal(nonNilList(f.Recovery))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO sso_factors (connection_id, account, login, last_step, recovery) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (connection_id, account) DO UPDATE SET login = EXCLUDED.login, last_step = EXCLUDED.last_step, recovery = EXCLUDED.recovery, created_at = now()`,
		f.ConnectionID, f.Account, f.Login, f.LastStep, rec)
	return err
}

func nonNilList(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// TakeSSOStep records that the app's code of a step was used: false when a
// code of that step or a later one already was (the same code twice).
func (s *Store) TakeSSOStep(ctx context.Context, connection int64, account string, step int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE sso_factors SET last_step = $3 WHERE connection_id = $1 AND account = $2 AND last_step < $3`, connection, account, step)
	return tag.RowsAffected() == 1, err
}

// UseSSORecovery spends a recovery code by its hash: false when it is not
// one of the person's unused ones.
func (s *Store) UseSSORecovery(ctx context.Context, connection int64, account, hash string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE sso_factors SET recovery = recovery - $3::text
		WHERE connection_id = $1 AND account = $2 AND recovery @> jsonb_build_array($3::text)`, connection, account, hash)
	return tag.RowsAffected() == 1, err
}

// SetSSORecovery replaces a person's recovery codes (new ones were made).
func (s *Store) SetSSORecovery(ctx context.Context, connection int64, account string, hashes []string) error {
	rec, err := json.Marshal(nonNilList(hashes))
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE sso_factors SET recovery = $3 WHERE connection_id = $1 AND account = $2`, connection, account, rec)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// DeleteSSOFactor forgets a person's app: the next time they sign in they
// set up one again.
func (s *Store) DeleteSSOFactor(ctx context.Context, connection int64, account string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM sso_factors WHERE connection_id = $1 AND account = $2`, connection, account)
	return err
}

// SSOFactorsOf are the apps a person set up, at any connection.
func (s *Store) SSOFactorsOf(ctx context.Context, login string) ([]SSOFactor, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+factorCols+` FROM sso_factors WHERE lower(login) = lower($1) ORDER BY connection_id`, login)
	if err != nil {
		return nil, err
	}
	return scanFactors(rows)
}

// SSOFactorsAt are the apps set up at a connection.
func (s *Store) SSOFactorsAt(ctx context.Context, connection int64) ([]SSOFactor, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+factorCols+` FROM sso_factors WHERE connection_id = $1 ORDER BY lower(login)`, connection)
	if err != nil {
		return nil, err
	}
	return scanFactors(rows)
}
