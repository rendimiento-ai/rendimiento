package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---- Runs that wait for a base image (Ruta 204) ----

// ImagenQueFalta is a base image with no version for an architecture.
type ImagenQueFalta struct {
	Imagen string `json:"imagen"`
	Arch   string `json:"arch"`
}

// EsperaImagen is a run that waits for its base images, and since when.
type EsperaImagen struct {
	RunID    int64
	Imagenes []ImagenQueFalta
	Desde    time.Time
}

// EsperarImagen keeps that a run waits for its base images. One that
// waited already keeps since when; desde is for a new one.
func (s *Store) EsperarImagen(ctx context.Context, e EsperaImagen) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO esperas_imagen_base (run_id, imagenes, desde) VALUES ($1, $2, $3)
		ON CONFLICT (run_id) DO UPDATE SET imagenes = EXCLUDED.imagenes`, e.RunID, e.Imagenes, e.Desde)
	return err
}

// EsperasDeImagen are the runs that wait for a base image, oldest first.
func (s *Store) EsperasDeImagen(ctx context.Context) ([]EsperaImagen, error) {
	rows, err := s.pool.Query(ctx, `SELECT run_id, imagenes, desde FROM esperas_imagen_base ORDER BY desde, run_id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (EsperaImagen, error) {
		var e EsperaImagen
		err := r.Scan(&e.RunID, &e.Imagenes, &e.Desde)
		return e, err
	})
}

// DejarDeEsperarImagen forgets that a run waits, and says whether it did:
// of two processes that look at once, one goes on with it.
func (s *Store) DejarDeEsperarImagen(ctx context.Context, runID int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM esperas_imagen_base WHERE run_id = $1`, runID)
	return tag.RowsAffected() > 0, err
}
