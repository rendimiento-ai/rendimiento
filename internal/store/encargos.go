package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Encargo states: pending (nobody has it), taken (an agent works on it),
// waiting (the agent waits on a run), asking (the coding agent waits for a
// person's answer, EncargoAsking), delivered (handed over, to review),
// reviewed (the person accepted it), cancelled.
const (
	EncargoPending   = "pending"
	EncargoTaken     = "taken"
	EncargoWaiting   = "waiting"
	EncargoDelivered = "delivered"
	EncargoReviewed  = "reviewed"
	EncargoCancelled = "cancelled"
)

// ErrEncargoState is a change an encargo's state does not allow (taking one
// someone has, delivering one that is not yours).
var ErrEncargoState = errors.New("the encargo is not in a state that allows this")

// Encargo is work asked of agents.
type Encargo struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	App   string `json:"app,omitempty"`
	// Infra: it is about the infrastructure, of no app (App is ""): done in
	// the organization's infrastructure repository (InfraRepo).
	Infra      bool     `json:"infra,omitempty"`
	RunID      *int64   `json:"runId,omitempty"`
	Status     string   `json:"status"`
	CreatedBy  string   `json:"createdBy"`
	ByAgent    bool     `json:"byAgent"`
	KeyID      *int64   `json:"keyId,omitempty"`
	KeyName    string   `json:"keyName,omitempty"` // the agent that has it
	CargoID    *int64   `json:"cargoId,omitempty"`
	WaitingRun *int64   `json:"waitingRun,omitempty"`
	Result     string   `json:"result,omitempty"`
	Links      []string `json:"links"`
	Comment    string   `json:"comment,omitempty"`
	// Difficulty (1 to 10) and EstimateMicros (what the platform's AI would
	// spend) are the estimator's, with its reason; nil until it estimated.
	// Route is who should do it: platform (its AI) or local (the person's
	// own agent), "" until decided.
	Difficulty     *int   `json:"difficulty,omitempty"`
	EstimateMicros *int64 `json:"estimateMicros,omitempty"`
	EstimateReason string `json:"estimateReason,omitempty"`
	Route          string `json:"route,omitempty"`
	// DoNow: a person sent it to the platform's coding agent; SpentMicros
	// is what that agent spent on it.
	DoNow       bool  `json:"doNow,omitempty"`
	SpentMicros int64 `json:"spentMicros,omitempty"`
	// RunBranch is the branch of its run when that is not the app's default
	// branch: the encargo is worked on there (RamaDeEncargo).
	RunBranch string `json:"runBranch,omitempty"`
	// QueuePos is its place in the coding agent's queue, as a person
	// ordered it (nil: after the ordered ones, oldest first); Doing what
	// the coding agent does on it now ("tool:what", see agentes.Coder);
	// StopAsked that a person asked it to stop.
	QueuePos  *int   `json:"queuePos,omitempty"`
	Doing     string `json:"doing,omitempty"`
	StopAsked bool   `json:"stopAsked,omitempty"`
	// RouteChosen: a person (not the estimator) chose who does it.
	RouteChosen bool `json:"routeChosen,omitempty"`
	// Question is what the coding agent asks the person while it is
	// asking (nil otherwise; see EncargoAsking).
	Question *EncargoPregunta `json:"question,omitempty"`
	// GivenBack: pending, and the last thing that changed who has it is
	// an agent letting it go (as the queue's «Given back to you»), so the
	// person can tell it something when sending it again.
	GivenBack bool `json:"givenBack,omitempty"`
	// Categoria is its main theme, one of Categorias ("" for none yet): the
	// estimator proposes it, a person changes it (SetEncargoCategoria).
	Categoria string `json:"categoria"`
	// Acceptance is how the person will know it is done, each with what is
	// known of it (aceptacion.go).
	Acceptance []Frase      `json:"acceptance,omitempty"`
	OrgID      int64        `json:"orgId"`
	CreatedAt  time.Time    `json:"createdAt"`
	UpdatedAt  time.Time    `json:"updatedAt"`
	Log        []EncargoLog `json:"log,omitempty"`
}

// EncargoLog is one thing that happened to an encargo.
type EncargoLog struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`
	What string    `json:"what"`
	Note string    `json:"note,omitempty"`
	// Permiso is the permission a use, request, grant or no was about
	// (Ruta 184; kept in the log's cause).
	Permiso string `json:"permiso,omitempty"`
	// Rama is the branch an agent said it works on, in an «avance» (kept
	// in the log's cause too).
	Rama string `json:"rama,omitempty"`
}

const encargoCols = `e.id, e.title, e.body, e.app, e.run_id, e.status, e.created_by, e.by_agent, e.key_id, COALESCE(k.name, ''),
	e.cargo_id, e.waiting_run, e.result, e.links, e.comment, e.created_at, e.updated_at, e.org_id,
	e.difficulty, e.estimate_micros, e.estimate_reason, e.route, e.do_now, e.spent_micros, e.queue_pos, e.doing, e.stop_asked,
	EXISTS (SELECT 1 FROM encargo_log rl WHERE rl.encargo_id = e.id AND rl.what = 'routed'),
	COALESCE((SELECT r.branch FROM runs r JOIN apps a ON a.id = r.app_id WHERE r.id = e.run_id AND r.branch <> a.default_branch), ''),
	` + openQuestionCol + `,
	e.status = 'pending' AND COALESCE((SELECT gl.what FROM encargo_log gl WHERE gl.encargo_id = e.id
		AND gl.what IN ('taken', 'released', 'returned', 'sent', 'routed', 'app') ORDER BY gl.id DESC LIMIT 1), '') = 'released',
	e.categoria, e.infra,
	` + frasesCol

const encargoFrom = ` FROM encargos e LEFT JOIN agent_keys k ON k.id = e.key_id`

// encargoFields are where encargoCols are scanned to, in their order; a
// query that selects more after them appends its own.
func encargoFields(e *Encargo, more ...any) []any {
	return append([]any{&e.ID, &e.Title, &e.Body, &e.App, &e.RunID, &e.Status, &e.CreatedBy, &e.ByAgent, &e.KeyID, &e.KeyName,
		&e.CargoID, &e.WaitingRun, &e.Result, &e.Links, &e.Comment, &e.CreatedAt, &e.UpdatedAt, &e.OrgID,
		&e.Difficulty, &e.EstimateMicros, &e.EstimateReason, &e.Route, &e.DoNow, &e.SpentMicros, &e.QueuePos, &e.Doing, &e.StopAsked, &e.RouteChosen, &e.RunBranch, &e.Question, &e.GivenBack, &e.Categoria, &e.Infra, &e.Acceptance}, more...)
}

func scanEncargo(row pgx.Row) (Encargo, error) {
	var e Encargo
	err := row.Scan(encargoFields(&e)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrNotFound
	}
	return e, err
}

// CreateEncargo adds an encargo, pending.
func (s *Store) CreateEncargo(ctx context.Context, e Encargo) (Encargo, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return e, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var id int64
	if err := tx.QueryRow(ctx, `INSERT INTO encargos (title, body, app, run_id, created_by, by_agent, org_id, categoria, infra) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		e.Title, e.Body, e.App, e.RunID, e.CreatedBy, e.ByAgent, orgOr(e.OrgID), e.Categoria, e.Infra && e.App == "").Scan(&id); err != nil {
		return e, err
	}
	if texts := e.frases(); len(texts) > 0 {
		if err := ponerFrases(ctx, tx, id, texts); err != nil {
			return e, err
		}
	}
	if err := logEncargo(ctx, tx, id, e.CreatedBy, "created", ""); err != nil {
		return e, err
	}
	if err := tx.Commit(ctx); err != nil {
		return e, err
	}
	return s.Encargo(ctx, id)
}

func logEncargo(ctx context.Context, tx pgx.Tx, id int64, who, what, note string) error {
	return logEncargoCause(ctx, tx, id, who, what, note, "")
}

// logEncargoCause logs with the cause of a release (Cause*; "" keeps it
// NULL, to be classified by its note when read).
func logEncargoCause(ctx context.Context, tx pgx.Tx, id int64, who, what, note, cause string) error {
	_, err := tx.Exec(ctx, `INSERT INTO encargo_log (encargo_id, who, what, note, cause) VALUES ($1, $2, $3, $4, NULLIF($5, ''))`, id, who, what, note, cause)
	return err
}

// Encargo returns one encargo with its history.
func (s *Store) Encargo(ctx context.Context, id int64) (Encargo, error) {
	e, err := scanEncargo(s.pool.QueryRow(ctx, `SELECT `+encargoCols+encargoFrom+` WHERE e.id = $1`, id))
	if err != nil {
		return e, err
	}
	rows, err := s.pool.Query(ctx, `SELECT at, who, what, note, CASE WHEN what LIKE 'permiso_%' THEN COALESCE(cause, '') ELSE '' END,
		CASE WHEN what = 'avance' THEN COALESCE(cause, '') ELSE '' END FROM encargo_log WHERE encargo_id = $1 ORDER BY at, id`, id)
	if err != nil {
		return e, err
	}
	e.Log, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (EncargoLog, error) {
		var l EncargoLog
		err := r.Scan(&l.At, &l.Who, &l.What, &l.Note, &l.Permiso, &l.Rama)
		return l, err
	})
	return e, err
}

// MaxEncargos is the most encargos one list brings (the Ruta's "See more").
const MaxEncargos = 1000

// ListEncargos lists an organization's encargos, the most recently changed
// first: the open ones (not reviewed or cancelled), or all; at most limit
// (up to MaxEncargos, 100 when it says none).
func (s *Store) ListEncargos(ctx context.Context, orgID int64, openOnly bool, limit int) ([]Encargo, error) {
	if limit <= 0 || limit > MaxEncargos {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `SELECT `+encargoCols+encargoFrom+`
		WHERE e.org_id = $3 AND (NOT $1 OR e.status NOT IN ('reviewed', 'cancelled')) ORDER BY e.updated_at DESC LIMIT $2`, openOnly, limit, orgID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Encargo, error) { return scanEncargo(r) })
}

// change applies one state change in a transaction: the update must touch
// the row (else ErrEncargoState), and it is logged.
func (s *Store) change(ctx context.Context, id int64, who, what, note, sql string, args ...any) (Encargo, error) {
	return s.changeCause(ctx, id, who, what, note, "", sql, args...)
}

// changeCause is change, logging a release's cause too.
func (s *Store) changeCause(ctx context.Context, id int64, who, what, note, cause, sql string, args ...any) (Encargo, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Encargo{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return Encargo{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.Encargo(ctx, id); err != nil {
			return Encargo{}, err // ErrNotFound
		}
		return Encargo{}, ErrEncargoState
	}
	if err := logEncargoCause(ctx, tx, id, who, what, note, cause); err != nil {
		return Encargo{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Encargo{}, err
	}
	return s.Encargo(ctx, id)
}

// TakeEncargo gives a pending encargo to an agent, in its cargo. Only one
// agent can have it: a second one taking it gets ErrEncargoState.
func (s *Store) TakeEncargo(ctx context.Context, id, keyID, cargoID int64, who string) (Encargo, error) {
	return s.change(ctx, id, who, "taken", "",
		`UPDATE encargos SET status = 'taken', key_id = $2, cargo_id = $3, doing = '', stop_asked = false, updated_at = now() WHERE id = $1 AND status = 'pending'`,
		id, keyID, cargoID)
}

// WaitEncargo notes that the agent that has it waits on a run.
func (s *Store) WaitEncargo(ctx context.Context, id, keyID, runID int64, who string) (Encargo, error) {
	return s.change(ctx, id, who, "waiting", "",
		`UPDATE encargos SET status = 'waiting', waiting_run = $3, updated_at = now() WHERE id = $1 AND key_id = $2 AND status IN ('taken', 'waiting')`,
		id, keyID, runID)
}

// ResumeEncargo is the end of a wait: the run finished (note says how).
func (s *Store) ResumeEncargo(ctx context.Context, id, keyID int64, who, note string) (Encargo, error) {
	return s.change(ctx, id, who, "resumed", note,
		`UPDATE encargos SET status = 'taken', waiting_run = NULL, updated_at = now() WHERE id = $1 AND key_id = $2 AND status = 'waiting'`,
		id, keyID)
}

// DeliverEncargo hands an encargo over with its result and links.
func (s *Store) DeliverEncargo(ctx context.Context, id, keyID int64, who, result string, links []string) (Encargo, error) {
	if links == nil {
		links = []string{}
	}
	return s.change(ctx, id, who, "delivered", "",
		`UPDATE encargos SET status = 'delivered', waiting_run = NULL, result = $3, links = $4, doing = '', stop_asked = false, updated_at = now()
		 WHERE id = $1 AND key_id = $2 AND status IN ('taken', 'waiting')`,
		id, keyID, result, links)
}

// ReviewEncargo is the person's answer to a delivered encargo: accepted
// (reviewed), or sent back with a comment, pending again for any agent.
func (s *Store) ReviewEncargo(ctx context.Context, id int64, who string, accept bool, comment string) (Encargo, error) {
	if accept {
		return s.change(ctx, id, who, "reviewed", comment,
			`UPDATE encargos SET status = 'reviewed', comment = $2, updated_at = now() WHERE id = $1 AND status = 'delivered'`, id, comment)
	}
	return s.change(ctx, id, who, "returned", comment,
		`UPDATE encargos SET status = 'pending', key_id = NULL, cargo_id = NULL, comment = $2, updated_at = now() WHERE id = $1 AND status = 'delivered'`,
		id, comment)
}

// ReleaseEncargo gives a taken encargo back (pending), e.g. when its agent
// cannot finish it; note says why.
func (s *Store) ReleaseEncargo(ctx context.Context, id, keyID int64, who, note string) (Encargo, error) {
	return s.change(ctx, id, who, "released", note,
		`UPDATE encargos SET status = 'pending', key_id = NULL, cargo_id = NULL, waiting_run = NULL, doing = '', stop_asked = false, updated_at = now()
		 WHERE id = $1 AND key_id = $2 AND status IN ('taken', 'waiting')`,
		id, keyID)
}

// CancelEncargo cancels an encargo that is not finished.
func (s *Store) CancelEncargo(ctx context.Context, id int64, who, note string) (Encargo, error) {
	return s.change(ctx, id, who, "cancelled", note,
		`UPDATE encargos SET status = 'cancelled', waiting_run = NULL, doing = '', updated_at = now() WHERE id = $1 AND status NOT IN ('reviewed', 'cancelled')`, id)
}

// Encargo routes: the platform's AI, or the person's own agent.
const (
	RoutePlatform = "platform"
	RouteLocal    = "local"
)

// EncargosToEstimate lists encargos nobody has estimated yet (new ones,
// old ones from before the estimator, ones a person asked to estimate
// again), the oldest first; not the dropped ones.
func (s *Store) EncargosToEstimate(ctx context.Context, limit int) ([]Encargo, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+encargoCols+encargoFrom+`
		WHERE e.status <> 'cancelled' AND e.estimated_at IS NULL ORDER BY e.id LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Encargo, error) { return scanEncargo(r) })
}

// SaveEstimate keeps the estimator's answer (difficulty 0: it could not
// estimate, and reason says why), the route it implies, unless a person
// chose one already, and the category it proposes, unless the encargo has
// one already (one it was created with, or a person's).
func (s *Store) SaveEstimate(ctx context.Context, id int64, difficulty int, micros int64, reason, route, categoria string) error {
	var d *int
	var m *int64
	if difficulty > 0 {
		d, m = &difficulty, &micros
	}
	if !CategoriaValida(categoria) {
		categoria = ""
	}
	_, err := s.pool.Exec(ctx, `UPDATE encargos SET difficulty = $2, estimate_micros = $3, estimate_reason = $4,
		route = CASE WHEN route = '' THEN $5 ELSE route END, categoria = CASE WHEN categoria = '' THEN $6 ELSE categoria END,
		estimated_at = now() WHERE id = $1`, id, d, m, reason, route, categoria)
	return err
}

// SetEncargoCategoria is a person's (or an agent's) choice of an encargo's
// category, in any state ("" leaves it without one); it is logged.
func (s *Store) SetEncargoCategoria(ctx context.Context, id int64, who, categoria string) (Encargo, error) {
	if !CategoriaValida(categoria) {
		return Encargo{}, ErrCategoria
	}
	return s.change(ctx, id, who, "categoria", categoria, `UPDATE encargos SET categoria = $2, updated_at = now() WHERE id = $1`, id, categoria)
}

// RouteEncargo is a person's choice of who does a pending encargo: the
// platform's AI or their own agent.
func (s *Store) RouteEncargo(ctx context.Context, id int64, who, route string) (Encargo, error) {
	return s.change(ctx, id, who, "routed", route, `UPDATE encargos SET route = $2, updated_at = now() WHERE id = $1 AND status = 'pending'`, id, route)
}

// ReestimateEncargo forgets an encargo's estimate so the estimator rates it
// again (its detail changed, or the estimate failed). The route goes with
// it, unless a person chose it.
func (s *Store) ReestimateEncargo(ctx context.Context, id int64, who string) (Encargo, error) {
	return s.change(ctx, id, who, "estimate", "", `UPDATE encargos SET difficulty = NULL, estimate_micros = NULL, estimate_reason = '', estimated_at = NULL,
		route = CASE WHEN EXISTS (SELECT 1 FROM encargo_log WHERE encargo_id = $1 AND what = 'routed') THEN route ELSE '' END, updated_at = now()
		WHERE id = $1 AND status <> 'cancelled'`, id)
}

// coderWhere is which pending encargos of an app the platform's coding
// agent should do (e is the encargo, a its organization's AI settings):
// one a person sent it, or, where the organization lets it, a cheap one
// (route platform): in system mode only those about a run (fixing a
// failed run, resolving a conflict: rendimiento opens them, by itself or
// with a run page's button), in auto mode every one. One about the
// infrastructure only when a person sent it, whatever the mode, and there is
// a repository to do it in. coderOrder is the
// queue's order: a fix of a vulnerability first (the security agent's,
// encargo 170: before any other update), then as a person ordered it,
// then the ones sent, the oldest first.
const (
	coderWhere = `e.status = 'pending' AND a.code_agent <> 'off'
			AND (e.app <> '' OR (e.infra AND e.do_now AND EXISTS (SELECT 1 FROM infra_repos ir WHERE ir.org_id = e.org_id)))
			AND (e.do_now OR (e.route = 'platform' AND (a.code_agent = 'auto' OR (a.code_agent = 'system' AND e.run_id IS NOT NULL))))`
	coderOrder = `EXISTS (SELECT 1 FROM seguridad_apps sa WHERE sa.encargo_id = e.id) DESC, e.queue_pos NULLS LAST, e.do_now DESC, e.id`
)

// EncargoForCoder is the first encargo of the coding agent's queue, in any
// organization (ErrNotFound when there is none).
// One whose app already has as many delivered encargos waiting for a
// person as the Environment page allows (Capacity.Tope) waits, unless a
// person asked for it now (do_now).
func (s *Store) EncargoForCoder(ctx context.Context) (Encargo, error) {
	c, err := s.GetCapacity(ctx)
	if err != nil {
		return Encargo{}, err
	}
	return scanEncargo(s.pool.QueryRow(ctx, `SELECT `+encargoCols+encargoFrom+`
		JOIN ai_settings a ON a.org_id = e.org_id
		WHERE `+coderWhere+`
			AND (e.do_now OR $1 <= 0 OR (SELECT count(*) FROM encargos d WHERE d.org_id = e.org_id AND d.app = e.app AND d.status = 'delivered') < $1)
		ORDER BY `+coderOrder+` LIMIT 1`, c.Tope()))
}

// CoderEncargo is an encargo a platform agent took, with what became of it:
// how many times it took, delivered and gave it back, and how many times a
// person sent it back.
type CoderEncargo struct {
	ID             int64     `json:"id"`
	Title          string    `json:"title"`
	Status         string    `json:"status"`
	Difficulty     *int      `json:"difficulty,omitempty"`
	EstimateMicros *int64    `json:"estimateMicros,omitempty"`
	SpentMicros    int64     `json:"spentMicros"`
	Taken          int       `json:"taken"`
	Delivered      int       `json:"delivered"`
	Returned       int       `json:"returned"`
	Released       int       `json:"released"`
	At             time.Time `json:"at"` // when it last took it
}

// CoderRecord is the encargos an organization's platform agent (by its
// name) took, the most recent first: what it learns its estimates from,
// and its record on the AI page.
func (s *Store) CoderRecord(ctx context.Context, orgID int64, name string, limit int) ([]CoderEncargo, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	rows, err := s.pool.Query(ctx, `SELECT e.id, e.title, e.status, e.difficulty, e.estimate_micros, e.spent_micros,
			count(*) FILTER (WHERE l.what = 'taken' AND l.who = $2),
			count(*) FILTER (WHERE l.what = 'delivered' AND l.who = $2),
			count(*) FILTER (WHERE l.what = 'returned'),
			count(*) FILTER (WHERE l.what = 'released' AND l.who = $2),
			max(l.at) FILTER (WHERE l.what = 'taken' AND l.who = $2)
		FROM encargos e JOIN encargo_log l ON l.encargo_id = e.id
		WHERE e.org_id = $1
		GROUP BY e.id
		HAVING count(*) FILTER (WHERE l.what = 'taken' AND l.who = $2) > 0
		ORDER BY max(l.at) FILTER (WHERE l.what = 'taken' AND l.who = $2) DESC, e.id DESC LIMIT $3`, orgOr(orgID), name, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (CoderEncargo, error) {
		var c CoderEncargo
		err := r.Scan(&c.ID, &c.Title, &c.Status, &c.Difficulty, &c.EstimateMicros, &c.SpentMicros, &c.Taken, &c.Delivered, &c.Returned, &c.Released, &c.At)
		return c, err
	})
}

// DoEncargos sends an organization's pending encargos to the platform's
// coding agent, and returns how many it sent.
func (s *Store) DoEncargos(ctx context.Context, orgID int64, ids []int64, who string) (int, error) {
	return s.DoEncargosTold(ctx, orgID, ids, nil, who)
}

// DoEncargosTold is DoEncargos with what the person tells the agent about
// each one it sends (notes by id, optional; TellEncargo).
func (s *Store) DoEncargosTold(ctx context.Context, orgID int64, ids []int64, notes map[int64]string, who string) (int, error) {
	n := 0
	for _, id := range ids {
		_, err := s.change(ctx, id, who, "sent", "", `UPDATE encargos SET do_now = true, route = 'platform', updated_at = now()
			WHERE id = $1 AND org_id = $2 AND status = 'pending' AND NOT do_now
				AND (app <> '' OR (infra AND EXISTS (SELECT 1 FROM infra_repos ir WHERE ir.org_id = $2)))`, id, orgOr(orgID))
		if errors.Is(err, ErrEncargoState) || errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
		if note := notes[id]; note != "" {
			if _, err := s.TellEncargo(ctx, id, who, note); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

// TellEncargo keeps what a person tells whoever does an open encargo next
// ("told" in its history), as when sending one an agent gave back to it
// again: the coding agent's brief and encargo_leer show it.
func (s *Store) TellEncargo(ctx context.Context, id int64, who, note string) (Encargo, error) {
	return s.change(ctx, id, who, "told", note,
		`UPDATE encargos SET updated_at = now() WHERE id = $1 AND status NOT IN ('reviewed', 'cancelled')`, id)
}

// GaveBack reads an encargo's history (Log): why the last agent that gave
// it back stopped (its last "released" note, "" if none did), and what
// people told it since (the "told" notes after it, oldest first). A
// delivery after them leaves them behind.
func (e Encargo) GaveBack() (why string, told []string) {
	for _, l := range e.Log {
		switch l.What {
		case "delivered":
			why, told = "", nil
		case "released":
			why, told = l.Note, nil
		case "told":
			if l.Note != "" {
				told = append(told, l.Note)
			}
		}
	}
	return why, told
}

// GiveBackEncargo is the coding agent letting an encargo go to the person's
// own agent, with what it did and what is left: pending again, for their
// agent, and no longer in its queue.
func (s *Store) GiveBackEncargo(ctx context.Context, id, keyID int64, who, note string) (Encargo, error) {
	return s.GiveBackEncargoCause(ctx, id, keyID, who, note, "")
}

// GiveBackEncargoCause is GiveBackEncargo with why, as a short code
// (Cause*; one it does not know, or "", is left for ClassifyCause to read
// from the note).
func (s *Store) GiveBackEncargoCause(ctx context.Context, id, keyID int64, who, note, cause string) (Encargo, error) {
	return s.changeCause(ctx, id, who, "released", note, KnownCause(cause),
		`UPDATE encargos SET status = 'pending', key_id = NULL, cargo_id = NULL, waiting_run = NULL, do_now = false, route = 'local', doing = '', stop_asked = false, queue_pos = NULL, updated_at = now()
		 WHERE id = $1 AND key_id = $2 AND status IN ('taken', 'waiting')`, id, keyID)
}

// AddEncargoSpent adds to what the coding agent spent on an encargo.
func (s *Store) AddEncargoSpent(ctx context.Context, id, micros int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE encargos SET spent_micros = spent_micros + $2 WHERE id = $1`, id, micros)
	return err
}

// EncargosOfSystemKey lists the encargos a platform agent has (taken or
// waiting), in every organization.
func (s *Store) EncargosOfSystemKey(ctx context.Context, name string) ([]Encargo, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+encargoCols+encargoFrom+`
		WHERE k.name = $1 AND k.created_by = 'rendimiento' AND e.status IN ('taken', 'waiting')`, name)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Encargo, error) { return scanEncargo(r) })
}

// EncargoForRun is the encargo about a run that is not dropped
// (ErrNotFound when there is none).
func (s *Store) EncargoForRun(ctx context.Context, runID int64) (Encargo, error) {
	return scanEncargo(s.pool.QueryRow(ctx, `SELECT `+encargoCols+encargoFrom+`
		WHERE e.run_id = $1 AND e.status <> 'cancelled' ORDER BY e.id DESC LIMIT 1`, runID))
}
