package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// nextNumber is the next version number of app $1, shared by production's
// releases and the environments before it (encargo 158): #78 in pruebas
// and #78 in production are the same version.
const nextNumber = `(SELECT GREATEST(
	(SELECT COALESCE(MAX(number), 0) FROM releases WHERE app_id = $1),
	(SELECT COALESCE(MAX(number), 0) FROM ambiente_versiones WHERE app_id = $1)) + 1)`

// EnvironmentVersion is a version an environment before production got:
// deployed there by a run (the first environment) or promoted from the
// one before (encargo 158). Production's versions are releases.
type EnvironmentVersion struct {
	ID       int64             `json:"id"`
	AppID    int64             `json:"appId"`
	Ambiente string            `json:"ambiente"`
	Number   int64             `json:"number"`
	RunID    *int64            `json:"runId,omitempty"`
	SHA      string            `json:"sha"`
	Images   map[string]string `json:"images"`
	// Spec is the app's spec as it came (production's), not the
	// environment's copy of it: promoting carries it on as it was.
	Spec        spec.Spec `json:"spec"`
	PromovidaDe string    `json:"promovidaDe,omitempty"`
	CreatedBy   string    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
}

// ErrAlreadyNewer is returned when a version is promoted to where it, or a
// newer one, already ran: going back there is a rollback, not a promotion.
var ErrAlreadyNewer = errors.New("that version or a newer one already ran there")

const envVersionCols = `id, app_id, ambiente, number, run_id, sha, images, spec, promovida_de, created_by, created_at`

func scanEnvVersion(row pgx.Row) (*EnvironmentVersion, error) {
	var v EnvironmentVersion
	var images, sp []byte
	err := row.Scan(&v.ID, &v.AppID, &v.Ambiente, &v.Number, &v.RunID, &v.SHA, &images, &sp, &v.PromovidaDe, &v.CreatedBy, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(images, &v.Images); err != nil {
		return nil, err
	}
	return &v, json.Unmarshal(sp, &v.Spec)
}

// CreateEnvironmentVersion records a version a run deployed to an
// environment before production, with the next shared number.
func (s *Store) CreateEnvironmentVersion(ctx context.Context, v *EnvironmentVersion) error {
	images, sp, err := marshalVersion(v.Images, v.Spec)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM apps WHERE id = $1 FOR UPDATE`, v.AppID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO ambiente_versiones (app_id, ambiente, number, run_id, sha, images, spec, created_by)
			VALUES ($1, $2, `+nextNumber+`, $3, $4, $5, $6, $7)
			RETURNING id, number, created_at`,
			v.AppID, v.Ambiente, v.RunID, v.SHA, images, sp, v.CreatedBy).Scan(&v.ID, &v.Number, &v.CreatedAt)
	})
}

// PromoteEnvironmentVersion records a version promoted to the next
// environment before production, keeping its number. ErrAlreadyNewer when
// that environment already ran it or a newer one.
func (s *Store) PromoteEnvironmentVersion(ctx context.Context, from *EnvironmentVersion, to, by string) (*EnvironmentVersion, error) {
	images, sp, err := marshalVersion(from.Images, from.Spec)
	if err != nil {
		return nil, err
	}
	v := &EnvironmentVersion{AppID: from.AppID, Ambiente: to, Number: from.Number, RunID: from.RunID, SHA: from.SHA,
		Images: from.Images, Spec: from.Spec, PromovidaDe: from.Ambiente, CreatedBy: by}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM apps WHERE id = $1 FOR UPDATE`, v.AppID); err != nil {
			return err
		}
		var newest int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(number), 0) FROM ambiente_versiones WHERE app_id = $1 AND ambiente = $2`, v.AppID, to).Scan(&newest); err != nil {
			return err
		}
		if newest >= v.Number {
			return ErrAlreadyNewer
		}
		return tx.QueryRow(ctx, `INSERT INTO ambiente_versiones (app_id, ambiente, number, run_id, sha, images, spec, promovida_de, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id, created_at`,
			v.AppID, to, v.Number, v.RunID, v.SHA, images, sp, v.PromovidaDe, by).Scan(&v.ID, &v.CreatedAt)
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

// PromoteToProduction records a production release of a version from the
// last environment before it, with the same number, images and spec.
// ErrAlreadyNewer when production already ran that number or a newer one
// (then it is a rollback).
func (s *Store) PromoteToProduction(ctx context.Context, from *EnvironmentVersion) (*Release, error) {
	images, sp, err := marshalVersion(from.Images, from.Spec)
	if err != nil {
		return nil, err
	}
	r := &Release{AppID: from.AppID, Number: from.Number, RunID: from.RunID, SHA: from.SHA, Images: from.Images, Spec: from.Spec, PromovidaDe: from.Ambiente}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM apps WHERE id = $1 FOR UPDATE`, r.AppID); err != nil {
			return err
		}
		var newest int64
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(number), 0) FROM releases WHERE app_id = $1`, r.AppID).Scan(&newest); err != nil {
			return err
		}
		if newest >= r.Number {
			return ErrAlreadyNewer
		}
		return tx.QueryRow(ctx, `INSERT INTO releases (app_id, number, run_id, sha, images, spec, promovida_de)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at, verify_status`,
			r.AppID, r.Number, r.RunID, r.SHA, images, sp, r.PromovidaDe).Scan(&r.ID, &r.CreatedAt, &r.VerifyStatus)
	})
	if err != nil {
		return nil, err
	}
	return r, nil
}

// GetEnvironmentVersion returns the version number an environment got, or
// ErrNotFound.
func (s *Store) GetEnvironmentVersion(ctx context.Context, appID int64, ambiente string, number int64) (*EnvironmentVersion, error) {
	return scanEnvVersion(s.pool.QueryRow(ctx, `SELECT `+envVersionCols+` FROM ambiente_versiones
		WHERE app_id = $1 AND ambiente = $2 AND number = $3`, appID, ambiente, number))
}

// LatestEnvironmentVersions returns the newest version of each environment
// before production that ever got one, by environment.
func (s *Store) LatestEnvironmentVersions(ctx context.Context, appID int64) (map[string]*EnvironmentVersion, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT ON (ambiente) `+envVersionCols+` FROM ambiente_versiones
		WHERE app_id = $1 ORDER BY ambiente, number DESC`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]*EnvironmentVersion{}
	for rows.Next() {
		v, err := scanEnvVersion(rows)
		if err != nil {
			return nil, err
		}
		out[v.Ambiente] = v
	}
	return out, rows.Err()
}

// ListEnvironmentVersions returns an environment's most recent versions,
// newest first.
func (s *Store) ListEnvironmentVersions(ctx context.Context, appID int64, ambiente string, limit int) ([]*EnvironmentVersion, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+envVersionCols+` FROM ambiente_versiones
		WHERE app_id = $1 AND ambiente = $2 ORDER BY number DESC LIMIT $3`, appID, ambiente, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*EnvironmentVersion
	for rows.Next() {
		v, err := scanEnvVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func marshalVersion(images map[string]string, sp spec.Spec) ([]byte, []byte, error) {
	if images == nil {
		images = map[string]string{}
	}
	i, err := json.Marshal(images)
	if err != nil {
		return nil, nil, fmt.Errorf("images: %w", err)
	}
	b, err := json.Marshal(sp)
	if err != nil {
		return nil, nil, fmt.Errorf("spec: %w", err)
	}
	return i, b, nil
}

// SetEnvironmentVersionSpec changes the spec of a version that runs in an
// environment before production, keeping its number and the images
// rendimiento built: a change of settings made in the configuration
// repository (Git manda, encargo 159). images are its images with the
// ready-made ones the new spec names (encargo 161). Production makes a new
// release instead.
func (s *Store) SetEnvironmentVersionSpec(ctx context.Context, id int64, images map[string]string, sp spec.Spec) error {
	imgs, data, err := marshalVersion(images, sp)
	if err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE ambiente_versiones SET images = $2, spec = $3 WHERE id = $1`, id, imgs, data)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
