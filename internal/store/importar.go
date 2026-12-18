package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/importar"
)

// ---- Updating without internet (encargo 122, decisión 271) ----

// MaxParteImportar is the largest piece of an upload: under the ingress's
// limit on a request's body.
const MaxParteImportar = 16 << 20

// MaxPartesImportar bounds an upload (16 MB × 256 = 4 GB: a version's
// images for two architectures are a few hundred MB).
const MaxPartesImportar = 256

// ImportacionVieja is how long an import may stay «importando» before it
// counts as interrupted (the pod that read it stopped).
const ImportacionVieja = time.Hour

// importacionesListadas bounds the list on the Environment page.
const importacionesListadas = 20

// ErrImportacionEnCurso is an upload while another uploaded package is
// still waiting or being read.
var ErrImportacionEnCurso = errors.New("a package is still being imported; wait for it to finish")

// ErrPartesImportar is an import asked for with pieces missing.
var ErrPartesImportar = errors.New("the upload is incomplete: pieces are missing; upload the package again")

const columnasImportacion = `id, origen, archivo, por, estado, error, imagen, resumen, creada_at, hecha_at`

func scanImportacion(row pgx.Row) (*importar.Importacion, error) {
	var imp importar.Importacion
	var resumen []byte
	var hecha *time.Time
	if err := row.Scan(&imp.ID, &imp.Origen, &imp.Archivo, &imp.Por, &imp.Estado, &imp.Error, &imp.Imagen, &resumen, &imp.Creada, &hecha); err != nil {
		return nil, err
	}
	if hecha != nil {
		imp.Hecha = *hecha
	}
	if len(resumen) > 0 {
		imp.Resumen = &importar.Resumen{}
		if err := json.Unmarshal(resumen, imp.Resumen); err != nil {
			return nil, err
		}
	}
	return &imp, nil
}

func listarImportaciones(ctx context.Context, s *Store, q string, args ...any) ([]importar.Importacion, error) {
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []importar.Importacion{}
	for rows.Next() {
		imp, err := scanImportacion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *imp)
	}
	return out, rows.Err()
}

// Importaciones are the newest imports, in any state.
func (s *Store) Importaciones(ctx context.Context) ([]importar.Importacion, error) {
	return listarImportaciones(ctx, s, `SELECT `+columnasImportacion+` FROM importaciones ORDER BY id DESC LIMIT $1`, importacionesListadas)
}

// VersionesImportadas are the imports that are ready (offered to update),
// newest first.
func (s *Store) VersionesImportadas(ctx context.Context) ([]importar.Importacion, error) {
	return listarImportaciones(ctx, s, `SELECT `+columnasImportacion+` FROM importaciones WHERE estado = 'lista' AND imagen <> '' ORDER BY id DESC LIMIT $1`, importacionesListadas)
}

// Importacion is one import.
func (s *Store) Importacion(ctx context.Context, id int64) (*importar.Importacion, error) {
	imp, err := scanImportacion(s.pool.QueryRow(ctx, `SELECT `+columnasImportacion+` FROM importaciones WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return imp, err
}

// subidaEnCurso says whether an uploaded package waits or is being read.
func subidaEnCurso(ctx context.Context, tx pgx.Tx) (bool, error) {
	var n int
	err := tx.QueryRow(ctx, `SELECT count(*) FROM importaciones WHERE origen = 'subida' AND estado IN ('pendiente', 'importando')`).Scan(&n)
	return n > 0, err
}

// GuardarParteImportacion keeps piece n of an upload; piece 0 starts a new
// upload (an earlier one not yet asked to import is dropped).
func (s *Store) GuardarParteImportacion(ctx context.Context, n int, datos []byte) error {
	if n < 0 || n >= MaxPartesImportar {
		return fmt.Errorf("piece %d: an upload has at most %d pieces", n, MaxPartesImportar)
	}
	if len(datos) == 0 || len(datos) > MaxParteImportar {
		return fmt.Errorf("piece %d: a piece has 1 byte to %d MB", n, MaxParteImportar>>20)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// One upload at a time: the lock keeps two from mixing their pieces.
		if _, err := tx.Exec(ctx, `LOCK TABLE importar_partes IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		if ocupada, err := subidaEnCurso(ctx, tx); err != nil {
			return err
		} else if ocupada {
			return ErrImportacionEnCurso
		}
		if n == 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM importar_partes`); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO importar_partes (n, datos) VALUES ($1, $2)
			ON CONFLICT (n) DO UPDATE SET datos = EXCLUDED.datos`, n, datos)
		return err
	})
}

// PedirImportacion asks for the uploaded pieces (0 to partes-1, all of
// them) to be imported: the control service does it (TomarImportacion).
func (s *Store) PedirImportacion(ctx context.Context, por string, partes int) (int64, error) {
	var id int64
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE importar_partes IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		if ocupada, err := subidaEnCurso(ctx, tx); err != nil {
			return err
		} else if ocupada {
			return ErrImportacionEnCurso
		}
		var n, maxN int
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(max(n), -1) FROM importar_partes`).Scan(&n, &maxN); err != nil {
			return err
		}
		if partes < 1 || n != partes || maxN != partes-1 {
			return ErrPartesImportar
		}
		return tx.QueryRow(ctx, `INSERT INTO importaciones (origen, por) VALUES ('subida', $1) RETURNING id`, por).Scan(&id)
	})
	return id, err
}

// ImportacionDeCarpeta records a package found in the folder, once for each
// name, size and time: true when it is new and now waits.
func (s *Store) ImportacionDeCarpeta(ctx context.Context, archivo string, tam int64, mod time.Time) (bool, error) {
	tag, err := s.pool.Exec(ctx, `INSERT INTO importaciones (origen, archivo, tam, modificado) VALUES ('carpeta', $1, $2, $3)
		ON CONFLICT (archivo, tam, modificado) WHERE origen = 'carpeta' DO NOTHING`, archivo, tam, mod.UTC().Truncate(time.Microsecond))
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// TomarImportacion takes the oldest import waiting (ok false when none
// waits). An import left «importando» for ImportacionVieja is marked failed
// first.
func (s *Store) TomarImportacion(ctx context.Context) (*importar.Importacion, bool, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE importaciones SET estado = 'fallo', error = $1, actualizada_at = now()
		WHERE estado = 'importando' AND actualizada_at < $2`, "the import was interrupted (the platform restarted); import the package again", time.Now().Add(-ImportacionVieja)); err != nil {
		return nil, false, err
	}
	imp, err := scanImportacion(s.pool.QueryRow(ctx, `UPDATE importaciones SET estado = 'importando', actualizada_at = now()
		WHERE id = (SELECT id FROM importaciones WHERE estado = 'pendiente' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING `+columnasImportacion))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return imp, true, nil
}

// PartesImportacion reads the uploaded package, its pieces in order.
func (s *Store) PartesImportacion(ctx context.Context) io.Reader {
	return &lectorPiezas{ctx: ctx, pieza: func(ctx context.Context, n int) ([]byte, error) {
		var datos []byte
		err := s.pool.QueryRow(ctx, `SELECT datos FROM importar_partes WHERE n = $1`, n).Scan(&datos)
		return datos, err
	}}
}

// lectorPiezas reads pieces 0, 1, … until one is missing.
type lectorPiezas struct {
	ctx   context.Context
	pieza func(ctx context.Context, n int) ([]byte, error)
	n     int
	cur   []byte
	fin   bool
}

func (l *lectorPiezas) Read(p []byte) (int, error) {
	for {
		if len(l.cur) > 0 {
			n := copy(p, l.cur)
			l.cur = l.cur[n:]
			return n, nil
		}
		if l.fin {
			return 0, io.EOF
		}
		datos, err := l.pieza(l.ctx, l.n)
		if errors.Is(err, pgx.ErrNoRows) {
			l.fin = true
			continue
		}
		if err != nil {
			return 0, err
		}
		l.n++
		l.cur = datos
	}
}

func resumenJSON(r *importar.Resumen) ([]byte, string, error) {
	if r == nil {
		return nil, "", nil
	}
	raw, err := json.Marshal(r)
	return raw, r.Version.Version, err
}

// TerminarImportacion records an import that is ready, and drops the
// upload's pieces.
func (s *Store) TerminarImportacion(ctx context.Context, id int64, imagen string, r *importar.Resumen) error {
	raw, version, err := resumenJSON(r)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var origen string
		if err := tx.QueryRow(ctx, `UPDATE importaciones SET estado = 'lista', error = '', imagen = $2, version = $3, resumen = $4, hecha_at = now(), actualizada_at = now()
			WHERE id = $1 RETURNING origen`, id, imagen, version, raw).Scan(&origen); err != nil {
			return err
		}
		if origen == importar.Subida {
			_, err := tx.Exec(ctx, `DELETE FROM importar_partes`)
			return err
		}
		return nil
	})
}

// FalloImportacion records why an import failed (with what was read of the
// package, if anything), and drops the upload's pieces.
func (s *Store) FalloImportacion(ctx context.Context, id int64, porque string, r *importar.Resumen) error {
	if rs := []rune(porque); len(rs) > 500 {
		porque = string(rs[:500]) + "…"
	}
	raw, version, err := resumenJSON(r)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var origen string
		if err := tx.QueryRow(ctx, `UPDATE importaciones SET estado = 'fallo', error = $2, version = $3, resumen = $4, hecha_at = now(), actualizada_at = now()
			WHERE id = $1 RETURNING origen`, id, porque, version, raw).Scan(&origen); err != nil {
			return err
		}
		if origen == importar.Subida {
			_, err := tx.Exec(ctx, `DELETE FROM importar_partes`)
			return err
		}
		return nil
	})
}

var _ importar.Store = (*Store)(nil)
