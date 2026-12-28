package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Exploratory tests of a pull request's copy (Ruta 294 and 400).

// An exploration's states, and why one ended.
const (
	ExploraCola      = "cola"
	ExploraVa        = "explorando"
	ExploraTerminada = "terminada"
	ExploraFallo     = "fallo"

	FinCompleta = "completa" // it did what was asked
	FinTiempo   = "tiempo"
	FinTope     = "tope"
	FinPersona  = "persona" // a person stopped it
	FinCopia    = "copia"   // the copy went, or changed with a push
)

// exploracionDias is how long an exploration and its pictures are kept.
const exploracionDias = 30

// ErrExplorando: the copy already has an exploration waiting or going.
var ErrExplorando = errors.New("this copy is already being explored")

// Exploracion is one exploration of a copy.
type Exploracion struct {
	ID          int64                 `json:"id"`
	AppID       int64                 `json:"-"`
	Pull        int                   `json:"pull"`
	RunID       int64                 `json:"run,omitempty"`
	SHA         string                `json:"sha,omitempty"`
	Objetivo    string                `json:"objetivo"`
	Minutos     int                   `json:"minutos"`
	TopeMicros  int64                 `json:"topeMicros"`
	GastoMicros int64                 `json:"gastoMicros"`
	Idioma      string                `json:"-"`
	Estado      string                `json:"estado"`
	Fin         string                `json:"fin,omitempty"`
	Nota        string                `json:"note,omitempty"` // translated by the API
	Funciono    []string              `json:"funciono"`
	Falto       []string              `json:"falto"`
	Detener     bool                  `json:"detener,omitempty"`
	PedidaPor   string                `json:"pedidaPor"`
	Creada      time.Time             `json:"creada"`
	Empezo      *time.Time            `json:"empezo,omitempty"`
	Termino     *time.Time            `json:"termino,omitempty"`
	Pasos       []ExploracionPaso     `json:"pasos"`
	Hallazgos   []ExploracionHallazgo `json:"hallazgos"`
}

// ExploracionPaso is one thing it did.
type ExploracionPaso struct {
	At    time.Time `json:"at"`
	Tipo  string    `json:"tipo"`
	Texto string    `json:"texto"`
}

// ExploracionHallazgo is something it found.
type ExploracionHallazgo struct {
	ID        int64     `json:"id"`
	At        time.Time `json:"at"`
	Gravedad  string    `json:"gravedad"`
	Clase     string    `json:"clase"`
	Titulo    string    `json:"titular"`
	Que       string    `json:"que"`
	Pasos     []string  `json:"pasos"`
	Veces     int       `json:"veces"`
	Ruta      string    `json:"ruta,omitempty"`
	Aparato   string    `json:"aparato,omitempty"`
	Foto      bool      `json:"foto"`
	NoEs      bool      `json:"noEs,omitempty"`
	EncargoID *int64    `json:"encargo,omitempty"`
	Por       string    `json:"por,omitempty"`
	JPG       []byte    `json:"-"`
}

const exploracionCols = `id, app_id, pull, run_id, sha, objetivo, minutos, tope_micros, gasto_micros, idioma, estado, fin, nota,
	funciono, falto, detener, pedida_por, creada, empezo, termino`

func scanExploracion(row pgx.Row) (*Exploracion, error) {
	e := Exploracion{Pasos: []ExploracionPaso{}, Hallazgos: []ExploracionHallazgo{}}
	var bien, falto []byte
	err := row.Scan(&e.ID, &e.AppID, &e.Pull, &e.RunID, &e.SHA, &e.Objetivo, &e.Minutos, &e.TopeMicros, &e.GastoMicros, &e.Idioma, &e.Estado,
		&e.Fin, &e.Nota, &bien, &falto, &e.Detener, &e.PedidaPor, &e.Creada, &e.Empezo, &e.Termino)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &e, errors.Join(json.Unmarshal(bien, &e.Funciono), json.Unmarshal(falto, &e.Falto))
}

// PedirExploracion adds one, waiting for the agent. ErrExplorando: the copy
// has one already. The copy's earlier ones, and those too old, go.
func (s *Store) PedirExploracion(ctx context.Context, e Exploracion) (*Exploracion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // a no-op once committed
	if _, err := tx.Exec(ctx, `DELETE FROM exploraciones WHERE estado IN ('terminada', 'fallo') AND (creada < now() - make_interval(days => $3)
			OR (app_id = $1 AND pull = $2 AND id NOT IN (SELECT id FROM exploraciones WHERE app_id = $1 AND pull = $2 ORDER BY id DESC LIMIT 4)))`,
		e.AppID, e.Pull, exploracionDias); err != nil {
		return nil, err
	}
	got, err := scanExploracion(tx.QueryRow(ctx, `INSERT INTO exploraciones (app_id, pull, objetivo, minutos, tope_micros, idioma, pedida_por)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+exploracionCols, e.AppID, e.Pull, e.Objetivo, e.Minutos, e.TopeMicros, e.Idioma, e.PedidaPor))
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return nil, ErrExplorando
	}
	if err != nil {
		return nil, err
	}
	return got, tx.Commit(ctx)
}

// TomarExploracion takes the one waiting the longest (ErrNotFound: none).
func (s *Store) TomarExploracion(ctx context.Context) (*Exploracion, error) {
	return scanExploracion(s.pool.QueryRow(ctx, `UPDATE exploraciones SET estado = 'explorando'
		WHERE id = (SELECT id FROM exploraciones WHERE estado = 'cola' ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING `+exploracionCols))
}

// SoltarExploraciones ends those that were going when the agents' process
// stopped: what they found stays.
func (s *Store) SoltarExploraciones(ctx context.Context, nota string) error {
	_, err := s.pool.Exec(ctx, `UPDATE exploraciones SET estado = 'fallo', nota = $1, termino = now() WHERE estado = 'explorando'`, nota)
	return err
}

// ExploracionEn says which commit of the copy it explores; its time starts.
func (s *Store) ExploracionEn(ctx context.Context, id, run int64, sha string) error {
	_, err := s.pool.Exec(ctx, `UPDATE exploraciones SET run_id = $2, sha = $3, empezo = now() WHERE id = $1`, id, run, sha)
	return err
}

// ExploracionGasto notes what it has spent, and says whether a person asked
// it to stop.
func (s *Store) ExploracionGasto(ctx context.Context, id, micros int64) (detener bool, err error) {
	err = s.pool.QueryRow(ctx, `UPDATE exploraciones SET gasto_micros = $2 WHERE id = $1 RETURNING detener`, id, micros).Scan(&detener)
	return detener, err
}

// ExploracionHizo adds something it did.
func (s *Store) ExploracionHizo(ctx context.Context, id int64, tipo, texto string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO exploracion_pasos (exploracion_id, tipo, texto) VALUES ($1, $2, $3)`, id, tipo, texto)
	return err
}

// ExploracionHallo adds something it found.
func (s *Store) ExploracionHallo(ctx context.Context, id int64, h ExploracionHallazgo) error {
	if h.Pasos == nil {
		h.Pasos = []string{}
	}
	pasos, err := json.Marshal(h.Pasos)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO exploracion_hallazgos (exploracion_id, gravedad, clase, titulo, que, pasos, veces, ruta, aparato, jpg)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, id, h.Gravedad, h.Clase, h.Titulo, h.Que, pasos, h.Veces, h.Ruta, h.Aparato, h.JPG)
	return err
}

// ExploracionAcabo ends it: how, why, and what worked and was left out.
func (s *Store) ExploracionAcabo(ctx context.Context, id int64, estado, fin, nota string, funciono, falto []string) error {
	lista := func(l []string) []byte {
		if l == nil {
			l = []string{}
		}
		b, _ := json.Marshal(l)
		return b
	}
	_, err := s.pool.Exec(ctx, `UPDATE exploraciones SET estado = $2, fin = $3, nota = $4, funciono = $5, falto = $6, termino = now()
		WHERE id = $1 AND estado = 'explorando'`, id, estado, fin, nota, lista(funciono), lista(falto))
	return err
}

// DetenerExploracion asks the one going to stop; one still waiting ends now.
func (s *Store) DetenerExploracion(ctx context.Context, appID int64, pull int, id int64) error {
	tag, err := s.pool.Exec(ctx, `UPDATE exploraciones SET detener = true,
			fin = CASE WHEN estado = 'cola' THEN 'persona' ELSE fin END,
			termino = CASE WHEN estado = 'cola' THEN now() ELSE termino END,
			estado = CASE WHEN estado = 'cola' THEN 'terminada' ELSE estado END
		WHERE id = $1 AND app_id = $2 AND pull = $3 AND estado IN ('cola', 'explorando')`, id, appID, pull)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// UltimaExploracion is the copy's last one, with what it did and found (nil:
// none yet).
func (s *Store) UltimaExploracion(ctx context.Context, appID int64, pull int) (*Exploracion, error) {
	e, err := scanExploracion(s.pool.QueryRow(ctx, `SELECT `+exploracionCols+` FROM exploraciones WHERE app_id = $1 AND pull = $2 ORDER BY id DESC LIMIT 1`, appID, pull))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `SELECT at, tipo, texto FROM exploracion_pasos WHERE exploracion_id = $1 ORDER BY id`, e.ID)
	if err != nil {
		return nil, err
	}
	if e.Pasos, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p ExploracionPaso, err error) {
		return p, r.Scan(&p.At, &p.Tipo, &p.Texto)
	}); err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `SELECT `+exploraHallazgoCols+` FROM exploracion_hallazgos WHERE exploracion_id = $1
		ORDER BY array_position(ARRAY['grave', 'molesto', 'confirmar'], gravedad), id`, e.ID)
	if err != nil {
		return nil, err
	}
	e.Hallazgos, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ExploracionHallazgo, error) { return scanExploraHallazgo(r) })
	return e, err
}

const exploraHallazgoCols = `id, at, gravedad, clase, titulo, que, pasos, veces, ruta, aparato, jpg IS NOT NULL, no_es, encargo_id, por`

func scanExploraHallazgo(row pgx.Row) (h ExploracionHallazgo, err error) {
	var pasos []byte
	if err = row.Scan(&h.ID, &h.At, &h.Gravedad, &h.Clase, &h.Titulo, &h.Que, &pasos, &h.Veces, &h.Ruta, &h.Aparato, &h.Foto, &h.NoEs, &h.EncargoID, &h.Por); err != nil {
		return h, err
	}
	return h, json.Unmarshal(pasos, &h.Pasos)
}

// deLaCopia keeps a finding to the app and pull request it was asked by.
const deLaCopia = ` AND exploracion_id IN (SELECT id FROM exploraciones WHERE app_id = $2 AND pull = $3)`

// HallazgoDeExploracion is one of the copy's findings, by its number.
func (s *Store) HallazgoDeExploracion(ctx context.Context, appID int64, pull int, id int64) (ExploracionHallazgo, error) {
	h, err := scanExploraHallazgo(s.pool.QueryRow(ctx, `SELECT `+exploraHallazgoCols+` FROM exploracion_hallazgos WHERE id = $1`+deLaCopia, id, appID, pull))
	if errors.Is(err, pgx.ErrNoRows) {
		return h, ErrNotFound
	}
	return h, err
}

// FotoDeHallazgo is a finding's picture (JPEG).
func (s *Store) FotoDeHallazgo(ctx context.Context, appID int64, pull int, id int64) ([]byte, error) {
	var jpg []byte
	err := s.pool.QueryRow(ctx, `SELECT jpg FROM exploracion_hallazgos WHERE id = $1`+deLaCopia, id, appID, pull).Scan(&jpg)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && len(jpg) == 0 {
		return nil, ErrNotFound
	}
	return jpg, err
}

// HallazgoNoEs notes that a person said a finding is no problem, or that it
// is one after all.
func (s *Store) HallazgoNoEs(ctx context.Context, appID int64, pull int, id int64, noEs bool, quien string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE exploracion_hallazgos SET no_es = $4, por = $5 WHERE id = $1`+deLaCopia, id, appID, pull, noEs, quien)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// EncargoDeHallazgo makes the encargo of a finding, once, with hacer, which
// gets the finding and the run it was seen in: false when it had one
// already, whose number it answers.
func (s *Store) EncargoDeHallazgo(ctx context.Context, appID int64, pull int, id int64, quien string, hacer func(ctx context.Context, h ExploracionHallazgo, run int64) (int64, error)) (int64, bool, error) {
	// Taken first with a zero, so two clicks do not make two encargos.
	var run int64
	err := s.pool.QueryRow(ctx, `UPDATE exploracion_hallazgos SET encargo_id = 0, no_es = false, por = $4 WHERE id = $1 AND encargo_id IS NULL`+deLaCopia+`
		RETURNING (SELECT run_id FROM exploraciones e WHERE e.id = exploracion_id)`, id, appID, pull, quien).Scan(&run)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	h, herr := s.HallazgoDeExploracion(ctx, appID, pull, id)
	if herr != nil {
		return 0, false, herr
	}
	if err != nil { // it had one
		return *h.EncargoID, false, nil
	}
	num, err := hacer(ctx, h, run)
	if err != nil {
		_, uerr := s.pool.Exec(context.WithoutCancel(ctx), `UPDATE exploracion_hallazgos SET encargo_id = NULL WHERE id = $1`, id)
		return 0, false, errors.Join(err, uerr)
	}
	_, err = s.pool.Exec(ctx, `UPDATE exploracion_hallazgos SET encargo_id = $2 WHERE id = $1`, id, num)
	return num, true, err
}

// ExploracionLista is one that ended and who asked for it has not seen.
type ExploracionLista struct {
	ID        int64  `json:"id"`
	App       string `json:"app"`
	Pull      int    `json:"pull"`
	Estado    string `json:"estado"`
	Hallazgos int    `json:"hallazgos"`
}

// ExploracionesListas are the ones of the organization that login asked for,
// that ended in the last week and were not seen yet.
func (s *Store) ExploracionesListas(ctx context.Context, orgID int64, login string) ([]ExploracionLista, error) {
	rows, err := s.pool.Query(ctx, `SELECT e.id, a.name, e.pull, e.estado, (SELECT count(*) FROM exploracion_hallazgos h WHERE h.exploracion_id = e.id)
		FROM exploraciones e JOIN apps a ON a.id = e.app_id
		WHERE a.org_id = $1 AND e.pedida_por = $2 AND NOT e.vista AND e.fin <> 'persona' AND e.estado IN ('terminada', 'fallo') AND e.termino > now() - interval '7 days'
		ORDER BY e.id DESC LIMIT 20`, orgID, login)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ExploracionLista])
}

// ExploracionVista notes that who asked for it saw how it ended.
func (s *Store) ExploracionVista(ctx context.Context, id int64, login string) error {
	_, err := s.pool.Exec(ctx, `UPDATE exploraciones SET vista = true WHERE id = $1 AND pedida_por = $2 AND NOT vista AND estado IN ('terminada', 'fallo')`, id, login)
	return err
}
