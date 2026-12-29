package store

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// Comentario is what a person says about an agent's work (a handed-over
// cargo, an encargo) without sending it back, or an agent's answer to it.
// The comments on one cargo or encargo are a thread, oldest first.
type Comentario struct {
	ID        int64  `json:"id"`
	OrgID     int64  `json:"orgId"`
	CargoID   *int64 `json:"cargoId,omitempty"`
	EncargoID *int64 `json:"encargoId,omitempty"`

	// AnswersTo is the person's comment an agent's answer is about.
	AnswersTo  *int64     `json:"answersTo,omitempty"`
	Author     string     `json:"author"`
	ByAgent    bool       `json:"byAgent"`
	Body       string     `json:"body"`
	CreatedAt  time.Time  `json:"createdAt"`
	AnsweredAt *time.Time `json:"answeredAt,omitempty"`
	SeenAt     *time.Time `json:"seenAt,omitempty"`

	// What it is about: the encargo's title (and app) or the cargo's
	// purpose, and the agent key whose work it is.
	About  string `json:"about"`
	App    string `json:"app,omitempty"`
	WorkOf *int64 `json:"-"`

	// New: an agent's answer to a comment of whoever reads it, not seen yet.
	New bool `json:"new,omitempty"`

	// RelevoEncargo is the encargo rendimiento opened for the coding agent
	// to answer this person's comment, when its agent did not (encargo
	// 177); RelevoAt when.
	RelevoEncargo *int64     `json:"relevoEncargo,omitempty"`
	RelevoAt      *time.Time `json:"relevoAt,omitempty"`

	answeredAuthor string // the author of the comment it answers
	infra          bool   // its encargo is about the infrastructure (Encargo.Infra)
}

const comentarioCols = `c.id, c.org_id, c.cargo_id, c.encargo_id, c.responde_a, c.author, c.by_agent, c.body, c.created_at, c.answered_at, c.seen_at,
	COALESCE(e.title, cg.purpose, ''), COALESCE(e.app, ''), COALESCE(e.infra, false), COALESCE(e.key_id, cg.key_id), COALESCE(p.author, ''),
	c.relevo_encargo_id, c.relevo_at`

const comentarioFrom = ` FROM comentarios c LEFT JOIN cargos cg ON cg.id = c.cargo_id LEFT JOIN encargos e ON e.id = c.encargo_id
	LEFT JOIN comentarios p ON p.id = c.responde_a`

// scanComentario reads a comment; New is for login, its reader.
func scanComentario(row pgx.Row, login string) (Comentario, error) {
	var c Comentario
	err := row.Scan(&c.ID, &c.OrgID, &c.CargoID, &c.EncargoID, &c.AnswersTo, &c.Author, &c.ByAgent, &c.Body, &c.CreatedAt, &c.AnsweredAt, &c.SeenAt,
		&c.About, &c.App, &c.infra, &c.WorkOf, &c.answeredAuthor, &c.RelevoEncargo, &c.RelevoAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	c.New = c.ByAgent && c.SeenAt == nil && login != "" && c.answeredAuthor == login
	return c, err
}

func (s *Store) comentarios(ctx context.Context, login, where string, args ...any) ([]Comentario, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+comentarioCols+comentarioFrom+` WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Comentario, error) { return scanComentario(r, login) })
}

// Comentario returns one comment.
func (s *Store) Comentario(ctx context.Context, id int64) (Comentario, error) {
	return scanComentario(s.pool.QueryRow(ctx, `SELECT `+comentarioCols+comentarioFrom+` WHERE c.id = $1`, id), "")
}

// ComentarCargo is a person's comment on an agent's cargo of the
// organization (ErrNotFound when it has no such cargo).
func (s *Store) ComentarCargo(ctx context.Context, orgID, cargoID int64, author, body string) (Comentario, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO comentarios (org_id, cargo_id, author, body)
		SELECT k.org_id, cg.id, $3::text, $4::text FROM cargos cg JOIN agent_keys k ON k.id = cg.key_id WHERE cg.id = $2 AND k.org_id = $1
		RETURNING id`, orgOr(orgID), cargoID, author, body).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Comentario{}, ErrNotFound
	}
	if err != nil {
		return Comentario{}, err
	}
	return s.Comentario(ctx, id)
}

// ComentarEncargo is a person's comment on an encargo of the organization,
// in any state: it does not send it back (ErrNotFound when there is none).
func (s *Store) ComentarEncargo(ctx context.Context, orgID, encargoID int64, author, body string) (Comentario, error) {
	var id int64
	err := s.pool.QueryRow(ctx, `INSERT INTO comentarios (org_id, encargo_id, author, body)
		SELECT e.org_id, e.id, $3::text, $4::text FROM encargos e WHERE e.id = $2 AND e.org_id = $1
		RETURNING id`, orgOr(orgID), encargoID, author, body).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Comentario{}, ErrNotFound
	}
	if err != nil {
		return Comentario{}, err
	}
	return s.Comentario(ctx, id)
}

// ResponderComentario is an agent's answer to a person's comment of the
// organization: it goes in the same thread, and the comment is answered.
// ErrNotFound when there is no such comment, or it is an agent's.
func (s *Store) ResponderComentario(ctx context.Context, orgID, id, keyID int64, author, body string) (Comentario, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Comentario{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var answer int64
	err = tx.QueryRow(ctx, `INSERT INTO comentarios (org_id, cargo_id, encargo_id, responde_a, author, by_agent, key_id, body)
		SELECT p.org_id, p.cargo_id, p.encargo_id, p.id, $4::text, true, $3::bigint, $5::text FROM comentarios p WHERE p.id = $2 AND p.org_id = $1 AND NOT p.by_agent
		RETURNING id`, orgOr(orgID), id, keyID, author, body).Scan(&answer)
	if errors.Is(err, pgx.ErrNoRows) {
		return Comentario{}, ErrNotFound
	}
	if err != nil {
		return Comentario{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE comentarios SET answered_at = now() WHERE id = $1 AND answered_at IS NULL`, id); err != nil {
		return Comentario{}, err
	}
	// The comment was handed off to the coding agent, and someone else
	// answered first: the hand-off's encargo is not needed if nobody took it.
	var relevo int64
	err = tx.QueryRow(ctx, `UPDATE encargos e SET status = 'cancelled', updated_at = now() FROM comentarios p
		WHERE p.id = $1 AND e.id = p.relevo_encargo_id AND e.status = 'pending' RETURNING e.id`, id).Scan(&relevo)
	switch {
	case err == nil:
		if err := logEncargo(ctx, tx, relevo, author, "cancelled", "answered the comment before the coding agent took it"); err != nil {
			return Comentario{}, err
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return Comentario{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Comentario{}, err
	}
	return s.Comentario(ctx, answer)
}

// ComentariosParaRelevar are people's comments on an agent's encargo that
// the agent did not answer in time, to hand off to the coding agent
// (encargo 177), oldest first, of every organization that has the
// hand-off on. In time: at once when the agent's key was not in use when
// the comment came (no call in its organization's relevo_activa_min
// minutes before it, and no open cargo); relevo_plazo_min minutes after it
// otherwise. Comments on a cargo's handover have no app for the coding
// agent to work in, and stay in ruta_inicio.
func (s *Store) ComentariosParaRelevar(ctx context.Context, limit int) ([]Comentario, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.comentarios(ctx, "", `NOT c.by_agent AND c.answered_at IS NULL AND c.relevo_at IS NULL AND c.encargo_id IS NOT NULL AND e.app <> ''
		AND e.status NOT IN ('cancelled')
		AND EXISTS (SELECT 1 FROM agent_keys k LEFT JOIN ai_settings a ON a.org_id = c.org_id
			WHERE k.id = e.key_id AND COALESCE(a.relevo_comentarios, true)
			AND (now() >= c.created_at + make_interval(mins => COALESCE(a.relevo_plazo_min, `+strconv.Itoa(DefaultRelevoPlazoMin)+`))
				OR ((k.last_used_at IS NULL OR k.last_used_at < c.created_at - make_interval(mins => COALESCE(a.relevo_activa_min, `+strconv.Itoa(DefaultRelevoActivaMin)+`)))
					AND NOT EXISTS (SELECT 1 FROM cargos o WHERE o.key_id = k.id AND o.ended_at IS NULL))))
		ORDER BY c.id LIMIT $1`, limit)
}

// RelevarComentario hands a person's comment to the coding agent: it
// opens e (an encargo the coding agent does now, do_now), notes it on the
// comment and leaves aviso in the thread, as an agent's note that does not
// answer it, so the person sees who has it (in the bell too). ErrNotFound
// when the comment was answered or handed off meanwhile.
func (s *Store) RelevarComentario(ctx context.Context, id int64, e Encargo, aviso string) (Encargo, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return e, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var orgID int64
	err = tx.QueryRow(ctx, `SELECT org_id FROM comentarios WHERE id = $1 AND NOT by_agent AND answered_at IS NULL AND relevo_at IS NULL FOR UPDATE`, id).Scan(&orgID)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	if err != nil {
		return e, err
	}
	var encID int64
	if err := tx.QueryRow(ctx, `INSERT INTO encargos (title, body, app, created_by, by_agent, org_id, route, do_now) VALUES ($1, $2, $3, $4, true, $5, 'platform', true) RETURNING id`,
		e.Title, e.Body, e.App, e.CreatedBy, orgID).Scan(&encID); err != nil {
		return e, err
	}
	if err := logEncargo(ctx, tx, encID, e.CreatedBy, "created", ""); err != nil {
		return e, err
	}
	if _, err := tx.Exec(ctx, `UPDATE comentarios SET relevo_encargo_id = $2, relevo_at = now() WHERE id = $1`, id, encID); err != nil {
		return e, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO comentarios (org_id, cargo_id, encargo_id, responde_a, author, by_agent, body)
		SELECT p.org_id, p.cargo_id, p.encargo_id, p.id, $2::text, true, $3::text FROM comentarios p WHERE p.id = $1`, id, e.CreatedBy, aviso); err != nil {
		return e, err
	}
	if err := tx.Commit(ctx); err != nil {
		return e, err
	}
	return s.Encargo(ctx, encID)
}

// ComentarioDeRelevo is the person's comment an encargo was opened to
// answer (ErrNotFound when it was not opened for one).
func (s *Store) ComentarioDeRelevo(ctx context.Context, encargoID int64) (Comentario, error) {
	return scanComentario(s.pool.QueryRow(ctx, `SELECT `+comentarioCols+comentarioFrom+` WHERE c.relevo_encargo_id = $1`, encargoID), "")
}

// ComentariosNuevosPara are people's comments on the work of a key (its
// encargos, its cargos) that no agent answered, with an id above desde,
// oldest first: what wakes avisos_esperar.
func (s *Store) ComentariosNuevosPara(ctx context.Context, orgID, keyID, desde int64) ([]Comentario, error) {
	return s.comentarios(ctx, "", `c.org_id = $1 AND NOT c.by_agent AND c.answered_at IS NULL AND c.id > $3
		AND COALESCE(e.key_id, cg.key_id) = $2 ORDER BY c.id LIMIT 50`, orgOr(orgID), keyID, desde)
}

// ListComentarios is the thread of a cargo (cargoID) or an encargo
// (encargoID), oldest first; with neither, the organization's latest
// comments (up to limit), still oldest first. New is for login.
func (s *Store) ListComentarios(ctx context.Context, orgID, cargoID, encargoID int64, login string, limit int) ([]Comentario, error) {
	if limit <= 0 || limit > 1000 {
		limit = 500
	}
	list, err := s.comentarios(ctx, login, `c.org_id = $1 AND ($2 = 0 OR c.cargo_id = $2) AND ($3 = 0 OR c.encargo_id = $3)
		ORDER BY c.id DESC LIMIT $4`, orgOr(orgID), cargoID, encargoID, limit)
	slices.Reverse(list)
	return list, err
}

// ComentariosSinResponder are people's comments no agent has answered,
// oldest first.
func (s *Store) ComentariosSinResponder(ctx context.Context, orgID int64, limit int) ([]Comentario, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.comentarios(ctx, "", `c.org_id = $1 AND NOT c.by_agent AND c.answered_at IS NULL ORDER BY c.id LIMIT $2`, orgOr(orgID), limit)
}

// RespuestasSinVer are agents' answers to login's comments that login has
// not seen yet, oldest first: the bell shows them.
func (s *Store) RespuestasSinVer(ctx context.Context, orgID int64, login string) ([]Comentario, error) {
	return s.comentarios(ctx, login, `c.org_id = $1 AND c.by_agent AND c.seen_at IS NULL AND p.author = $2 ORDER BY c.id LIMIT 50`, orgOr(orgID), login)
}

// VerRespuestas notes that login saw these answers to their comments.
func (s *Store) VerRespuestas(ctx context.Context, orgID int64, login string, ids []int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE comentarios c SET seen_at = now() FROM comentarios p
		WHERE p.id = c.responde_a AND p.author = $2 AND c.org_id = $1 AND c.id = ANY($3) AND c.by_agent AND c.seen_at IS NULL`, orgOr(orgID), login, ids)
	return err
}
