package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/spec"
)

// ---- Provenance (encargo 117) ----
//
// Each signature the platform put on an image (or why it could not), and
// what the cluster's admission found neither signed nor released.

// FirmaImagen is one signature of the platform's on an image: a build's
// (RunID) or a release's (ReleaseID too), with the provenance it carries.
type FirmaImagen struct {
	ID         int64           `json:"id"`
	AppID      int64           `json:"appId"`
	RunID      *int64          `json:"runId,omitempty"`
	ReleaseID  *int64          `json:"releaseId,omitempty"`
	Service    string          `json:"service,omitempty"`
	Image      string          `json:"image"`
	Constancia json.RawMessage `json:"provenance,omitempty"`
	Error      string          `json:"error,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
}

// GuardarFirma writes down a signature (or the error that kept it from
// being made).
func (s *Store) GuardarFirma(ctx context.Context, f FirmaImagen) error {
	c := f.Constancia
	if len(c) == 0 {
		c = json.RawMessage("{}")
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO imagen_firmas (app_id, run_id, release_id, servicio, imagen, constancia, error)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, f.AppID, f.RunID, f.ReleaseID, f.Service, f.Image, []byte(c), f.Error)
	return err
}

// FirmasDeVersiones are the release signatures of each of these releases.
func (s *Store) FirmasDeVersiones(ctx context.Context, ids []int64) (map[int64][]FirmaImagen, error) {
	out := map[int64][]FirmaImagen{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT id, app_id, run_id, release_id, servicio, imagen, constancia, error, created_at
		FROM imagen_firmas WHERE release_id = ANY($1) ORDER BY servicio, id`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var f FirmaImagen
		var c []byte
		if err := rows.Scan(&f.ID, &f.AppID, &f.RunID, &f.ReleaseID, &f.Service, &f.Image, &c, &f.Error, &f.CreatedAt); err != nil {
			return nil, err
		}
		f.Constancia = c
		out[*f.ReleaseID] = append(out[*f.ReleaseID], f)
	}
	return out, rows.Err()
}

// ImagenesLiberadas are the images the latest releases of an app carry:
// what it built (by digest), its ready-made images, and its spec, from
// which the caller works out the rest (its databases', say). The versions
// its environments before production got count too (encargo 158): they
// run there before production has them.
func (s *Store) ImagenesLiberadas(ctx context.Context, app string, limit int) ([]map[string]string, []spec.Spec, error) {
	rows, err := s.pool.Query(ctx, `SELECT images, spec FROM (
		(SELECT r.images, r.spec, r.created_at FROM releases r JOIN apps a ON a.id = r.app_id
			WHERE a.name = $1 ORDER BY r.id DESC LIMIT $2)
		UNION ALL
		(SELECT v.images, v.spec, v.created_at FROM ambiente_versiones v JOIN apps a ON a.id = v.app_id
			WHERE a.name = $1 ORDER BY v.id DESC LIMIT $2)) x ORDER BY created_at DESC`, app, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var imgs []map[string]string
	var specs []spec.Spec
	for rows.Next() {
		var i, sp []byte
		if err := rows.Scan(&i, &sp); err != nil {
			return nil, nil, err
		}
		var m map[string]string
		var una spec.Spec
		_ = json.Unmarshal(i, &m)
		_ = json.Unmarshal(sp, &una)
		imgs, specs = append(imgs, m), append(specs, una)
	}
	return imgs, specs, rows.Err()
}

// AvisoAdmision is an image the admission found neither signed nor
// released, how often, and when last.
type AvisoAdmision struct {
	Namespace string    `json:"namespace"`
	Objeto    string    `json:"object"`
	Imagen    string    `json:"image"`
	Motivo    string    `json:"reason"`
	Rechazada bool      `json:"refused"`
	Veces     int       `json:"times"`
	CreatedAt time.Time `json:"createdAt"`
	LastAt    time.Time `json:"lastAt"`
}

// AnotarAviso writes down what the admission found: the same image in the
// same namespace counts again.
func (s *Store) AnotarAviso(ctx context.Context, a AvisoAdmision) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO admision_avisos (namespace, objeto, imagen, motivo, rechazada)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (namespace, imagen, rechazada) DO UPDATE
		SET veces = admision_avisos.veces + 1, last_at = now(), objeto = EXCLUDED.objeto, motivo = EXCLUDED.motivo`,
		a.Namespace, a.Objeto, a.Imagen, a.Motivo, a.Rechazada)
	return err
}

// AvisosAdmision are the latest of what the admission found, since a time.
func (s *Store) AvisosAdmision(ctx context.Context, since time.Time, limit int) ([]AvisoAdmision, error) {
	rows, err := s.pool.Query(ctx, `SELECT namespace, objeto, imagen, motivo, rechazada, veces, created_at, last_at
		FROM admision_avisos WHERE last_at >= $1 ORDER BY last_at DESC LIMIT $2`, since, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AvisoAdmision, error) {
		var a AvisoAdmision
		err := r.Scan(&a.Namespace, &a.Objeto, &a.Imagen, &a.Motivo, &a.Rechazada, &a.Veces, &a.CreatedAt, &a.LastAt)
		return a, err
	})
}

// EncargoDeRama is the encargo worked on a branch: the one its name says
// (…/encargo-117-…), or the one whose run is on it; 0 when none.
func (s *Store) EncargoDeRama(ctx context.Context, appID int64, branch string, numero int64) (Encargo, error) {
	return scanEncargo(s.pool.QueryRow(ctx, `SELECT `+encargoCols+encargoFrom+`
		WHERE e.status <> 'cancelled' AND (e.id = $3
			OR e.run_id IN (SELECT id FROM runs WHERE app_id = $1 AND branch = $2))
		ORDER BY (e.id = $3) DESC, e.id DESC LIMIT 1`, appID, branch, numero))
}
