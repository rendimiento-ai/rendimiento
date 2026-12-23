package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The target of the CI caches' maintenance when nothing is set: it starts
// under 20 % free and goes on until 25 %, over the 15 % under which a node
// takes no test with a cache.
const (
	CachesMetaDefault    = 25
	CachesDisparoDefault = 20
)

// AjusteCaches is the CI caches' maintenance, set on the Infrastructure
// page. It starts off: nothing is removed by itself until a person turns
// it on.
type AjusteCaches struct {
	Encendido bool `json:"encendido"`
	// MetaPct is the share of its disk a node gets back to, and DisparoPct
	// the one under which a cleaning starts: the room between them keeps one
	// from starting right after another.
	MetaPct    int `json:"metaPct"`
	DisparoPct int `json:"disparoPct"`
	// TopeGiB is the most the CI caches of a node, and each BuildKit
	// daemon's own, may take, however free the disk is; nil: no limit.
	TopeGiB *int       `json:"topeGiB"`
	Por     string     `json:"por,omitempty"`
	At      *time.Time `json:"at,omitempty"`
}

// Tope is the limit in bytes, 0 for none.
func (a AjusteCaches) Tope() int64 {
	if a.TopeGiB == nil {
		return 0
	}
	return int64(*a.TopeGiB) << 30
}

// GetAjusteCaches is the maintenance's setting.
func (s *Store) GetAjusteCaches(ctx context.Context) (AjusteCaches, error) {
	a := AjusteCaches{MetaPct: CachesMetaDefault, DisparoPct: CachesDisparoDefault}
	var raw []byte
	err := s.pool.QueryRow(ctx, `SELECT value FROM platform_settings WHERE key = 'caches-ci'`).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, nil
	}
	if err != nil {
		return AjusteCaches{}, err
	}
	return a, json.Unmarshal(raw, &a)
}

// SaveAjusteCaches keeps the maintenance's setting.
func (s *Store) SaveAjusteCaches(ctx context.Context, a AjusteCaches, by string) error {
	now := time.Now().UTC()
	a.Por, a.At = by, &now
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO platform_settings (key, value, updated_by, updated_at) VALUES ('caches-ci', $1, $2, now())
		ON CONFLICT (key) DO UPDATE SET value = $1, updated_by = $2, updated_at = now()`, raw, by)
	return err
}

// MedidaCI is the last measure of a node's caches (Clave nodo/<node>) or of
// a BuildKit daemon's (buildkit/<daemon>): Datos is the measure, MedidaAt
// when, and Error why the last try did not measure.
type MedidaCI struct {
	Clave     string
	Nodo      string
	Datos     json.RawMessage
	MedidaAt  *time.Time
	IntentoAt time.Time
	Error     string
}

// MedidasCaches are the last measures, by clave.
func (s *Store) MedidasCaches(ctx context.Context) ([]MedidaCI, error) {
	rows, err := s.pool.Query(ctx, `SELECT clave, nodo, datos, medida_at, intento_at, error FROM ci_caches_medidas ORDER BY clave`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[MedidaCI])
}

// GuardarMedidaCaches keeps a measure; with problema, only that it was tried.
func (s *Store) GuardarMedidaCaches(ctx context.Context, clave, nodo string, datos any, at time.Time, problema string) error {
	if problema != "" {
		_, err := s.pool.Exec(ctx, `INSERT INTO ci_caches_medidas (clave, nodo, intento_at, error) VALUES ($1, $2, $3, $4)
			ON CONFLICT (clave) DO UPDATE SET nodo = $2, intento_at = $3, error = $4`, clave, nodo, at, problema)
		return err
	}
	raw, err := json.Marshal(datos)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO ci_caches_medidas (clave, nodo, datos, medida_at, intento_at) VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (clave) DO UPDATE SET nodo = $2, datos = $3, medida_at = $4, intento_at = $4, error = ''`, clave, nodo, raw, at)
	return err
}

// What a task does, and how it goes.
const (
	CachesMedir   = "medir"
	CachesLimpiar = "limpiar"

	CachesPedida       = "pedida"
	CachesEnCurso      = "en-curso"
	CachesHecha        = "hecha"
	CachesFallo        = "fallo"
	CachesInterrumpida = "interrumpida"
)

// TareaCaches is a measure or a cleaning asked on a node: Caches the ones
// to remove (as they were when they were looked at), Resultado how it went.
// With Demonio, it is of that BuildKit daemon's cache, and Caches the prune
// (pipeline.PodaBuildkit).
type TareaCaches struct {
	ID          int64           `json:"id"`
	Nodo        string          `json:"nodo"`
	Que         string          `json:"que"`
	Sola        bool            `json:"sola"`
	Por         string          `json:"por"`
	Caches      json.RawMessage `json:"-"`
	MetaBytes   int64           `json:"metaBytes"`
	Estado      string          `json:"estado"`
	Resultado   json.RawMessage `json:"resultado"`
	Error       string          `json:"error,omitempty"`
	PedidaAt    time.Time       `json:"pedidaAt"`
	TerminadaAt *time.Time      `json:"terminadaAt"`
	Demonio     string          `json:"demonio,omitempty"`
}

const tareaCols = `id, nodo, que, sola, por, caches, meta_bytes, estado, resultado, error, pedida_at, terminada_at, demonio`

// ErrTareaCachesAbierta is a node that already has one asked or going.
var ErrTareaCachesAbierta = errors.New("a cleaning or a measure of that node is already going")

// PedirTareaCaches asks for a measure or a cleaning (t.Estado: pedida, or
// en-curso for the process that is about to do it).
func (s *Store) PedirTareaCaches(ctx context.Context, t TareaCaches) (TareaCaches, error) {
	if len(t.Caches) == 0 {
		t.Caches = json.RawMessage("[]")
	}
	rows, _ := s.pool.Query(ctx, `INSERT INTO ci_caches_tareas (nodo, que, sola, por, caches, meta_bytes, estado, demonio) VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+tareaCols,
		t.Nodo, t.Que, t.Sola, t.Por, t.Caches, t.MetaBytes, t.Estado, t.Demonio)
	out, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[TareaCaches])
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return t, ErrTareaCachesAbierta
	}
	return out, err
}

// TomarTareaCaches takes the oldest one asked; ErrNotFound when none is.
func (s *Store) TomarTareaCaches(ctx context.Context) (TareaCaches, error) {
	rows, _ := s.pool.Query(ctx, `UPDATE ci_caches_tareas SET estado = 'en-curso' WHERE id = (
		SELECT id FROM ci_caches_tareas WHERE estado = 'pedida' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING `+tareaCols)
	t, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[TareaCaches])
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// TerminarTareaCaches keeps how one ended.
func (s *Store) TerminarTareaCaches(ctx context.Context, id int64, estado string, resultado any, problema string) error {
	var raw []byte
	if resultado != nil {
		var err error
		if raw, err = json.Marshal(resultado); err != nil {
			return err
		}
	}
	_, err := s.pool.Exec(ctx, `UPDATE ci_caches_tareas SET estado = $2, resultado = $3, error = $4, terminada_at = now() WHERE id = $1`, id, estado, raw, problema)
	return err
}

// InterrumpirTareasCaches ends the ones an earlier process left going, and
// forgets those of more than 90 days. Only the owner of the run queue calls
// it.
func (s *Store) InterrumpirTareasCaches(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM ci_caches_tareas WHERE pedida_at < now() - interval '90 days' AND estado NOT IN ('pedida', 'en-curso')`); err != nil {
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE ci_caches_tareas SET estado = 'interrumpida', terminada_at = now() WHERE estado = 'en-curso'`)
	return err
}

// TareasCaches are the last ones, newest first.
func (s *Store) TareasCaches(ctx context.Context, n int) ([]TareaCaches, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+tareaCols+` FROM ci_caches_tareas ORDER BY id DESC LIMIT $1`, n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TareaCaches])
}

// PasoDeApp is a step of an app that ran lately.
type PasoDeApp struct{ App, Paso string }

// PasosConCache are the tests and tasks of every app's runs since when: what
// tells whose a cache is, by its name.
func (s *Store) PasosConCache(ctx context.Context, desde time.Time) ([]PasoDeApp, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT a.name, st.step_id FROM steps st JOIN runs r ON r.id = st.run_id JOIN apps a ON a.id = r.app_id
		WHERE r.created_at >= $1 AND st.kind IN ('test', 'task') ORDER BY 1, 2`, desde)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PasoDeApp])
}
