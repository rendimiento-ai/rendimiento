package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/osv"
)

// ---- The mirror of OSV at home (encargo 169, Seguridad 4) ----

// MaxParteOSV is the largest piece of an upload: under the ingress's
// limit on a request's body.
const MaxParteOSV = 16 << 20

// MaxPartesOSV bounds an upload (16 MB × 128 = 2 GB; npm's dump is about
// 225 MB).
const MaxPartesOSV = 128

// CargaOSVVieja is how long a load may stay «cargando» before it counts as
// interrupted (the pod that read it stopped).
const CargaOSVVieja = time.Hour

// VolcadosOSV are the mirror's dumps, in any state, by ecosystem.
func (s *Store) VolcadosOSV(ctx context.Context) ([]osv.Volcado, error) {
	rows, err := s.pool.Query(ctx, `SELECT ecosistema, fecha, cargado_at, por, avisos, estado, error FROM osv_volcados ORDER BY ecosistema`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []osv.Volcado{}
	for rows.Next() {
		var v osv.Volcado
		var fecha, cargado *time.Time
		if err := rows.Scan(&v.Ecosistema, &fecha, &cargado, &v.Por, &v.Avisos, &v.Estado, &v.Error); err != nil {
			return nil, err
		}
		if fecha != nil {
			v.Fecha = *fecha
		}
		if cargado != nil {
			v.Cargado = *cargado
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// RegistrosOSV are the advisories of each package asked (by its
// osv.NombreClave) of one ecosystem.
func (s *Store) RegistrosOSV(ctx context.Context, eco string, claves []string) (map[string][]osv.Registro, error) {
	out := map[string][]osv.Registro{}
	if len(claves) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT paquete, registro FROM osv_avisos WHERE ecosistema = $1 AND paquete = ANY($2) ORDER BY paquete, id`, eco, claves)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var clave string
		var raw []byte
		if err := rows.Scan(&clave, &raw); err != nil {
			return nil, err
		}
		var r osv.Registro
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, err
		}
		out[clave] = append(out[clave], r)
	}
	return out, rows.Err()
}

// RegistroOSV is every package's row of one advisory.
func (s *Store) RegistroOSV(ctx context.Context, id string) ([]osv.Fila, error) {
	rows, err := s.pool.Query(ctx, `SELECT ecosistema, paquete, registro FROM osv_avisos WHERE id = $1 ORDER BY ecosistema, paquete`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []osv.Fila
	for rows.Next() {
		var f osv.Fila
		var raw []byte
		if err := rows.Scan(&f.Ecosistema, &f.Clave, &raw); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &f.Registro); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// GuardarParteOSV keeps piece n of an upload of eco's dump; piece 0 starts
// a new upload (an earlier one not yet asked to load is dropped).
func (s *Store) GuardarParteOSV(ctx context.Context, eco string, n int, datos []byte) error {
	if n < 0 || n >= MaxPartesOSV {
		return fmt.Errorf("piece %d: an upload has at most %d pieces", n, MaxPartesOSV)
	}
	if len(datos) == 0 || len(datos) > MaxParteOSV {
		return fmt.Errorf("piece %d: a piece has 1 byte to %d MB", n, MaxParteOSV>>20)
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var estado string
		err := tx.QueryRow(ctx, `SELECT estado FROM osv_volcados WHERE ecosistema = $1`, eco).Scan(&estado)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if estado == osv.VolcadoPendiente || estado == osv.VolcadoCargando {
			return ErrCargaOSVEnCurso
		}
		if n == 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM osv_partes WHERE ecosistema = $1`, eco); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO osv_partes (ecosistema, n, datos) VALUES ($1, $2, $3)
			ON CONFLICT (ecosistema, n) DO UPDATE SET datos = EXCLUDED.datos`, eco, n, datos)
		return err
	})
}

// ErrCargaOSVEnCurso is an upload of an ecosystem whose dump is still
// being read.
var ErrCargaOSVEnCurso = errors.New("a dump of this ecosystem is still being loaded; wait for it to finish")

// ErrPartesOSV is a load asked for with pieces missing.
var ErrPartesOSV = errors.New("the upload is incomplete: pieces are missing; upload the file again")

// PedirCargaOSV asks for the uploaded pieces (0 to partes-1, all of them)
// to be read as eco's dump: the control service does it (TomarCargaOSV).
func (s *Store) PedirCargaOSV(ctx context.Context, eco, por string, partes int) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var n, maxN int
		if err := tx.QueryRow(ctx, `SELECT count(*), COALESCE(max(n), -1) FROM osv_partes WHERE ecosistema = $1`, eco).Scan(&n, &maxN); err != nil {
			return err
		}
		if partes < 1 || n != partes || maxN != partes-1 {
			return ErrPartesOSV
		}
		tag, err := tx.Exec(ctx, `INSERT INTO osv_volcados (ecosistema, estado, error, subido_por, actualizado_at) VALUES ($1, 'pendiente', '', $2, now())
			ON CONFLICT (ecosistema) DO UPDATE SET estado = 'pendiente', error = '', subido_por = $2, actualizado_at = now()
			WHERE osv_volcados.estado NOT IN ('pendiente', 'cargando')`, eco, por)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrCargaOSVEnCurso
		}
		return nil
	})
}

// TomarCargaOSV takes the oldest upload waiting to be read: its ecosystem
// and who uploaded it (ok false when none waits). A load left «cargando»
// for CargaOSVVieja is marked failed first.
func (s *Store) TomarCargaOSV(ctx context.Context) (eco, por string, ok bool, err error) {
	if _, err := s.pool.Exec(ctx, `UPDATE osv_volcados SET estado = 'fallo', error = $1, actualizado_at = now()
		WHERE estado = 'cargando' AND actualizado_at < $2`, "the load was interrupted (the platform restarted); upload the file again", time.Now().Add(-CargaOSVVieja)); err != nil {
		return "", "", false, err
	}
	err = s.pool.QueryRow(ctx, `UPDATE osv_volcados SET estado = 'cargando', actualizado_at = now()
		WHERE ecosistema = (SELECT ecosistema FROM osv_volcados WHERE estado = 'pendiente' ORDER BY actualizado_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING ecosistema, subido_por`).Scan(&eco, &por)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, nil
	}
	return eco, por, err == nil, err
}

// PartesOSV reads the uploaded pieces of eco's dump in order, one at a
// time: the file as it was uploaded.
func (s *Store) PartesOSV(ctx context.Context, eco string) io.Reader {
	return &lectorPartes{ctx: ctx, s: s, eco: eco}
}

type lectorPartes struct {
	ctx context.Context
	s   *Store
	eco string
	n   int
	cur *bytes.Reader
	fin bool
}

func (l *lectorPartes) Read(p []byte) (int, error) {
	for {
		if l.cur != nil && l.cur.Len() > 0 {
			return l.cur.Read(p)
		}
		if l.fin {
			return 0, io.EOF
		}
		var datos []byte
		err := l.s.pool.QueryRow(l.ctx, `SELECT datos FROM osv_partes WHERE ecosistema = $1 AND n = $2`, l.eco, l.n).Scan(&datos)
		if errors.Is(err, pgx.ErrNoRows) {
			l.fin = true
			continue
		}
		if err != nil {
			return 0, err
		}
		l.n++
		l.cur = bytes.NewReader(datos)
	}
}

// filasPorCopia is how many rows go in one COPY while a dump is loaded.
const filasPorCopia = 2000

// CargarVolcadoOSV replaces eco's advisories with those leer passes (in
// one transaction: until it commits the mirror answers with the previous
// dump), records the dump's date, and deletes the upload's pieces. When
// leer fails, nothing changes but the state, which says why.
func (s *Store) CargarVolcadoOSV(ctx context.Context, eco, por string, leer func(fila func(osv.Fila) error) (time.Time, int, error)) (osv.Volcado, error) {
	v := osv.Volcado{Ecosistema: eco, Por: por, Estado: osv.VolcadoListo}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM osv_avisos WHERE ecosistema = $1`, eco); err != nil {
			return err
		}
		var lote [][]any
		vaciar := func() error {
			if len(lote) == 0 {
				return nil
			}
			_, err := tx.CopyFrom(ctx, pgx.Identifier{"osv_avisos"}, []string{"ecosistema", "paquete", "id", "registro"}, pgx.CopyFromRows(lote))
			lote = lote[:0]
			return err
		}
		fecha, avisos, err := leer(func(f osv.Fila) error {
			raw, err := json.Marshal(f.Registro)
			if err != nil {
				return err
			}
			lote = append(lote, []any{eco, f.Clave, f.Registro.ID, string(raw)})
			if len(lote) >= filasPorCopia {
				return vaciar()
			}
			return nil
		})
		if err != nil {
			return err
		}
		if err := vaciar(); err != nil {
			return err
		}
		v.Fecha, v.Avisos = fecha, avisos
		v.Cargado = time.Now()
		_, err = tx.Exec(ctx, `INSERT INTO osv_volcados (ecosistema, fecha, cargado_at, por, avisos, estado, error, actualizado_at)
			VALUES ($1, $2, $3, $4, $5, 'listo', '', now())
			ON CONFLICT (ecosistema) DO UPDATE SET fecha = $2, cargado_at = $3, por = $4, avisos = $5, estado = 'listo', error = '', actualizado_at = now()`,
			eco, fecha, v.Cargado, por, avisos)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM osv_partes WHERE ecosistema = $1`, eco)
		return err
	})
	if err != nil {
		return v, err
	}
	return v, nil
}

// FalloCargaOSV records why eco's upload could not be loaded and drops its
// pieces; the dump in use, if any, stays.
func (s *Store) FalloCargaOSV(ctx context.Context, eco, porque string) error {
	if r := []rune(porque); len(r) > 500 {
		porque = string(r[:500]) + "…"
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE osv_volcados SET estado = 'fallo', error = $2, actualizado_at = now() WHERE ecosistema = $1`, eco, porque); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM osv_partes WHERE ecosistema = $1`, eco)
		return err
	})
}

// BorrarVolcadoOSV takes eco's dump out of the mirror: its versions are no
// longer looked at, and the reviews say so.
func (s *Store) BorrarVolcadoOSV(ctx context.Context, eco string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var estado string
		err := tx.QueryRow(ctx, `SELECT estado FROM osv_volcados WHERE ecosistema = $1 FOR UPDATE`, eco).Scan(&estado)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if estado == osv.VolcadoCargando {
			return ErrCargaOSVEnCurso
		}
		for _, q := range []string{`DELETE FROM osv_avisos WHERE ecosistema = $1`, `DELETE FROM osv_partes WHERE ecosistema = $1`, `DELETE FROM osv_volcados WHERE ecosistema = $1`} {
			if _, err := tx.Exec(ctx, q, eco); err != nil {
				return err
			}
		}
		return nil
	})
}
