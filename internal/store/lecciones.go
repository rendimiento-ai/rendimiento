package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/tachar"
)

// Lo aprendido: what each part of rendimiento learned from what happened,
// and what a person teaches it, as lessons «when this, do that». A person's
// lesson holds at once; one a part or an agent proposes waits for a
// person's yes, and until then it only warns. Each part reads the confirmed
// ones before it acts, and says when one was used.

// The parts a lesson is for.
const (
	ParteConstruir       = "construir"
	ParteDesplegar       = "desplegar"
	PartePruebas         = "pruebas"
	ParteInfraestructura = "infraestructura"
	ParteProblemas       = "problemas"
	ParteAgentes         = "agentes"
)

// LeccionPartes are the parts, in the page's order.
var LeccionPartes = []string{ParteConstruir, ParteDesplegar, PartePruebas, ParteInfraestructura, ParteProblemas, ParteAgentes}

// What a lesson says to do.
var LeccionAcciones = []string{"avisar", "esperar", "recomendar", "no-hacerlo"}

// A lesson's states.
const (
	LeccionPorConfirmar = "por-confirmar"
	LeccionConfirmada   = "confirmada"
	LeccionPausada      = "pausada"
	LeccionDescartada   = "descartada"
)

// Where a lesson came from.
var LeccionOrigenes = []string{"persona", "ejecucion", "version", "diagnostico", "agente"}

// Leccion is one lesson, with how often it was used.
type Leccion struct {
	ID     int64  `json:"id"`
	OrgID  int64  `json:"-"`
	Parte  string `json:"parte"`
	App    string `json:"app,omitempty"`
	Cuando string `json:"cuando"`
	Hace   string `json:"hace"`
	Accion string `json:"accion"`
	Estado string `json:"estado"`
	Origen string `json:"origen"`
	// OrigenRef is what it came from: a run's number, app#release.
	OrigenRef     string     `json:"origenRef,omitempty"`
	Autor         string     `json:"autor"`
	AutorTipo     string     `json:"autorTipo"` // persona, agente, plataforma
	ConfirmadaPor string     `json:"confirmadaPor,omitempty"`
	ConfirmadaAt  *time.Time `json:"confirmadaAt,omitempty"`
	Creada        time.Time  `json:"creada"`
	Actualizada   time.Time  `json:"actualizada"`
	// Usos is how many times it was used (it avoided something), the last
	// at UltimoUso.
	Usos      int        `json:"usos"`
	UltimoUso *time.Time `json:"ultimoUso,omitempty"`
}

// Aplica says whether a part acts on it: confirmed. One por confirmar only warns.
func (l Leccion) Aplica() bool { return l.Estado == LeccionConfirmada }

// LeccionFiltro narrows a list of lessons; empty fields take all.
type LeccionFiltro struct {
	Parte  string
	Estado string
	App    string // the app's and every app's lessons
	// SinDescartadas leaves the discarded ones out (the page's list).
	SinDescartadas bool
}

const leccionCols = `l.id, l.org_id, l.parte, l.app, l.cuando, l.hace, l.accion, l.estado, l.origen, l.origen_ref, l.autor, l.autor_tipo,
	l.confirmada_por, l.confirmada_at, l.creada, l.actualizada,
	(SELECT count(*) FROM lecciones_usos u WHERE u.leccion_id = l.id), (SELECT max(at) FROM lecciones_usos u WHERE u.leccion_id = l.id)`

func scanLeccion(row pgx.Row) (Leccion, error) {
	var l Leccion
	err := row.Scan(&l.ID, &l.OrgID, &l.Parte, &l.App, &l.Cuando, &l.Hace, &l.Accion, &l.Estado, &l.Origen, &l.OrigenRef, &l.Autor, &l.AutorTipo,
		&l.ConfirmadaPor, &l.ConfirmadaAt, &l.Creada, &l.Actualizada, &l.Usos, &l.UltimoUso)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// NuevaLeccion keeps a lesson. A person's holds at once (confirmed by them);
// a part's or an agent's waits for a person (por confirmar).
func (s *Store) NuevaLeccion(ctx context.Context, l Leccion) (Leccion, error) {
	l.Estado = LeccionPorConfirmar
	var por string
	if l.AutorTipo == "" {
		l.AutorTipo = QuienPersona
	}
	if l.AutorTipo == QuienPersona {
		l.Estado, por = LeccionConfirmada, l.Autor
	}
	if l.Origen == "" {
		l.Origen = "persona"
	}
	if l.Accion == "" {
		l.Accion = "recomendar"
	}
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO lecciones (org_id, parte, app, cuando, hace, accion, estado, origen, origen_ref, autor, autor_tipo,
		confirmada_por, confirmada_at, actualizada_por)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12, CASE WHEN $12::text = '' THEN NULL ELSE now() END, $10) RETURNING id`,
		l.OrgID, l.Parte, l.App, l.Cuando, l.Hace, l.Accion, l.Estado, l.Origen, l.OrigenRef, l.Autor, l.AutorTipo, por).Scan(&id)
	if err != nil {
		return l, err
	}
	return s.Leccion(ctx, id)
}

// Leccion is one lesson by its number (any organization's: callers check).
func (s *Store) Leccion(ctx context.Context, id int64) (Leccion, error) {
	return scanLeccion(s.pool.QueryRow(ctx, `SELECT `+leccionCols+` FROM lecciones l WHERE l.id = $1`, id))
}

// Lecciones are an organization's lessons, the confirmed ones first, then
// by the last change.
func (s *Store) Lecciones(ctx context.Context, orgID int64, f LeccionFiltro) ([]Leccion, error) {
	q := `SELECT ` + leccionCols + ` FROM lecciones l WHERE l.org_id = $1
		AND ($2 = '' OR l.parte = $2) AND ($3 = '' OR l.estado = $3) AND ($4 = '' OR l.app = '' OR l.app = $4)
		AND (NOT $5 OR l.estado <> 'descartada')
		ORDER BY (l.estado = 'confirmada') DESC, l.actualizada DESC, l.id DESC`
	rows, err := s.pool.Query(ctx, q, orgID, f.Parte, f.Estado, f.App, f.SinDescartadas)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Leccion{}
	for rows.Next() {
		l, err := scanLeccion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LeccionCambio is an edit of a lesson: the fields given change.
type LeccionCambio struct {
	Parte, App, Cuando, Hace, Accion *string
}

// EditarLeccion changes what a lesson says.
func (s *Store) EditarLeccion(ctx context.Context, id int64, c LeccionCambio, por string) (Leccion, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE lecciones SET parte = COALESCE($2, parte), app = COALESCE($3, app), cuando = COALESCE($4, cuando),
		hace = COALESCE($5, hace), accion = COALESCE($6, accion), actualizada = now(), actualizada_por = $7 WHERE id = $1`,
		id, c.Parte, c.App, c.Cuando, c.Hace, c.Accion, por)
	if err != nil {
		return Leccion{}, err
	}
	if tag.RowsAffected() == 0 {
		return Leccion{}, ErrNotFound
	}
	return s.Leccion(ctx, id)
}

// EstadoLeccion moves a lesson to another state; confirming it says who.
func (s *Store) EstadoLeccion(ctx context.Context, id int64, estado, por string) (Leccion, error) {
	if !slices.Contains([]string{LeccionPorConfirmar, LeccionConfirmada, LeccionPausada, LeccionDescartada}, estado) {
		return Leccion{}, errors.New("unknown state " + estado)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE lecciones SET estado = $2, actualizada = now(), actualizada_por = $3,
		confirmada_por = CASE WHEN $2 = 'confirmada' AND confirmada_por = '' THEN $3 ELSE confirmada_por END,
		confirmada_at = CASE WHEN $2 = 'confirmada' AND confirmada_at IS NULL THEN now() ELSE confirmada_at END
		WHERE id = $1`, id, estado, por)
	if err != nil {
		return Leccion{}, err
	}
	if tag.RowsAffected() == 0 {
		return Leccion{}, ErrNotFound
	}
	return s.Leccion(ctx, id)
}

// UsarLeccion notes that a lesson was used: where (a run, a problem) and by whom.
func (s *Store) UsarLeccion(ctx context.Context, id int64, donde, quien string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO lecciones_usos (leccion_id, donde, quien) VALUES ($1, $2, $3)`, id, strings.TrimSpace(donde), quien)
	return err
}

// LeccionUso is one time a lesson was used.
type LeccionUso struct {
	Donde string    `json:"donde"`
	Quien string    `json:"quien"`
	At    time.Time `json:"at"`
}

// UsosLeccion are the last times a lesson was used, newest first.
func (s *Store) UsosLeccion(ctx context.Context, id int64, limit int) ([]LeccionUso, error) {
	rows, err := s.pool.Query(ctx, `SELECT donde, quien, at FROM lecciones_usos WHERE leccion_id = $1 ORDER BY at DESC, id DESC LIMIT $2`, id, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LeccionUso{}
	for rows.Next() {
		var u LeccionUso
		if err := rows.Scan(&u.Donde, &u.Quien, &u.At); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UsosDesde is how many times an organization's lessons were used since then.
func (s *Store) UsosDesde(ctx context.Context, orgID int64, desde time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM lecciones_usos u JOIN lecciones l ON l.id = u.leccion_id
		WHERE l.org_id = $1 AND u.at >= $2`, orgID, desde).Scan(&n)
	return n, err
}

// Limits on what a lesson says.
const (
	MaxLeccionTexto = 500
	MaxLeccionRef   = 100
)

// ValidarLeccion normalizes what a lesson says and tells what is wrong with
// it ("" when nothing), in English: the API's errors and the agents' are
// translated where they are shown.
func ValidarLeccion(l *Leccion) string {
	l.Parte, l.Accion = strings.TrimSpace(l.Parte), strings.TrimSpace(l.Accion)
	l.Cuando, l.Hace = strings.TrimSpace(l.Cuando), strings.TrimSpace(l.Hace)
	l.App, l.OrigenRef = strings.TrimSpace(l.App), strings.TrimSpace(l.OrigenRef)
	if l.Accion == "" {
		l.Accion = "recomendar"
	}
	switch {
	case !slices.Contains(LeccionPartes, l.Parte):
		return "the part is construir, desplegar, pruebas, infraestructura, problemas or agentes"
	case !slices.Contains(LeccionAcciones, l.Accion):
		return "what it does is avisar, esperar, recomendar or no-hacerlo"
	case l.Cuando == "" || len([]rune(l.Cuando)) > MaxLeccionTexto:
		return "when it applies must be 1 to 500 characters"
	case l.Hace == "" || len([]rune(l.Hace)) > MaxLeccionTexto:
		return "what it does must be 1 to 500 characters"
	case len([]rune(l.OrigenRef)) > MaxLeccionRef:
		return "where it came from must be up to 100 characters"
	case l.Origen != "" && !slices.Contains(LeccionOrigenes, l.Origen):
		return "it comes from persona, ejecucion, version, diagnostico or agente"
	case tachar.Parece(l.Cuando + "\n" + l.Hace + "\n" + l.OrigenRef):
		return "this looks like it contains a secret (a password, token or key); a lesson keeps no secrets"
	}
	return ""
}
