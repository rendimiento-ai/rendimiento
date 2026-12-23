package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/usable"
)

// How hard an app's pages are to use in its copies (previews.usability,
// Ruta 294).

// usabilidadDias is how long a look and its pictures are kept.
const usabilidadDias = 30

// Mirada is one look at an app's pages in a copy: of a pull request (Pull),
// or of the release run RunID made of the default branch (0).
type Mirada struct {
	ID    int64
	Pull  int
	RunID int64
	SHA   string
	Pages []usable.Page // none when it could not be made
	Note  string        // why not
	At    time.Time
	// Pictures are the pages that have one, as «<width> <path>».
	Pictures []string
}

// SaveMirada records a look, in place of the earlier ones: a pull request
// keeps only its last (its pictures weigh), and the default branch one for
// each release.
func (s *Store) SaveMirada(ctx context.Context, appID int64, m Mirada) error {
	if m.Pages == nil {
		m.Pages = []usable.Page{}
	}
	pages, err := json.Marshal(m.Pages)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once committed
	if _, err := tx.Exec(ctx, `DELETE FROM usabilidad WHERE app_id = $1 AND (at < now() - make_interval(days => $4) OR (pull = $2 AND (pull <> 0 OR run_id = $3)))`,
		appID, m.Pull, m.RunID, usabilidadDias); err != nil {
		return err
	}
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO usabilidad (app_id, pull, run_id, sha, pages, note) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		appID, m.Pull, m.RunID, m.SHA, pages, m.Note).Scan(&id); err != nil {
		return err
	}
	for _, p := range m.Pages {
		if len(p.Picture) == 0 || m.Pull == 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO usabilidad_capturas (look_id, path, width, jpg) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, id, p.Path, p.Width, p.Picture); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// UltimaMirada is the last look at pull request number's copy (0: the
// default branch's) when it ran run; nil when there is none.
func (s *Store) UltimaMirada(ctx context.Context, appID int64, pull int, run int64) (*Mirada, error) {
	var m Mirada
	var pages []byte
	err := s.pool.QueryRow(ctx, `SELECT id, pull, run_id, sha, pages, note, at,
			ARRAY(SELECT width || ' ' || path FROM usabilidad_capturas WHERE look_id = usabilidad.id)
		FROM usabilidad WHERE app_id = $1 AND pull = $2 AND run_id = $3 ORDER BY id DESC LIMIT 1`, appID, pull, run).
		Scan(&m.ID, &m.Pull, &m.RunID, &m.SHA, &pages, &m.Note, &m.At, &m.Pictures)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &m, json.Unmarshal(pages, &m.Pages)
}

// Captura is the picture (JPEG) of a page of a look at one of the app's
// pull requests' copies.
func (s *Store) Captura(ctx context.Context, appID int64, pull int, look int64, path string, width int) ([]byte, error) {
	var jpg []byte
	err := s.pool.QueryRow(ctx, `SELECT c.jpg FROM usabilidad_capturas c JOIN usabilidad u ON u.id = c.look_id
		WHERE u.app_id = $1 AND u.pull = $2 AND u.id = $3 AND c.path = $4 AND c.width = $5`, appID, pull, look, path, width).Scan(&jpg)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return jpg, err
}
