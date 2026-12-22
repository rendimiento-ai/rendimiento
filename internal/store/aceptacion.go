package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/pruebas"
)

// ---- how the person will know an encargo is done (Ruta 294) ----

// The most phrases an encargo has, and the longest one, in characters.
const (
	MaxFrases = 8
	FraseMax  = 200
)

// What is known of a phrase (Frase.State).
const (
	FrasePaso    = "passed"  // its test passed in the copy
	FraseFallo   = "failed"  // its test failed there
	FraseInesta  = "flaky"   // it failed, then passed on its retry
	FraseOtraVez = "again"   // the copy has a newer commit, with no result yet
	FrasePersona = "person"  // its agent says no test can prove it: a person looks
	FraseVista   = "seen"    // a person looked at it
	FraseNada    = "missing" // no test
)

// Frase is one thing the person wrote to know the encargo is done.
type Frase struct {
	N      int        `json:"n"`
	Text   string     `json:"text"`
	State  string     `json:"state"`
	ByHand string     `json:"byHand,omitempty"` // why no test can prove it
	SeenBy string     `json:"seenBy,omitempty"`
	SeenAt *time.Time `json:"seenAt,omitempty"`
	// Test, RunID and Pull: the test that proves it, and the run and the
	// pull request whose copy it ran against.
	Test  string `json:"test,omitempty"`
	RunID int64  `json:"runId,omitempty"`
	Pull  int    `json:"pull,omitempty"`
}

// Lista says whether nothing is left to do about the phrase: its test
// passed, or a person looked at it.
func (f Frase) Lista() bool { return f.State == FrasePaso || f.State == FraseVista }

// FrasesPendientes are the encargo's phrases that are not proven.
func (e Encargo) FrasesPendientes() int {
	n := 0
	for _, f := range e.Acceptance {
		if !f.Lista() {
			n++
		}
	}
	return n
}

// Frases are the phrases of a new encargo, from their words.
func Frases(texts []string) []Frase {
	out := make([]Frase, len(texts))
	for i, t := range texts {
		out[i].Text = t
	}
	return out
}

// frases are its phrases' words.
func (e Encargo) frases() []string {
	out := make([]string, len(e.Acceptance))
	for i, f := range e.Acceptance {
		out[i] = f.Text
	}
	return out
}

// LimpiarFrases trims the phrases and drops the empty and repeated ones; ok
// is false when they are too many or one is too long.
func LimpiarFrases(in []string) (out []string, ok bool) {
	for _, t := range in {
		t = strings.Join(strings.Fields(t), " ")
		if t == "" || slices.Contains(out, t) {
			continue
		}
		if len([]rune(t)) > FraseMax {
			return nil, false
		}
		out = append(out, t)
	}
	return out, len(out) <= MaxFrases
}

// frasesCol is an encargo's phrases as JSON, in the order the person gave
// them. A test's result comes before what a person or its agent said: it is
// what the code does now.
const frasesCol = `COALESCE((SELECT json_agg(json_build_object('n', f.n, 'text', f.texto, 'byHand', f.a_mano,
		'seenBy', f.visto_por, 'seenAt', f.visto_at, 'test', COALESCE(t.name, ''), 'runId', COALESCE(t.run_id, 0), 'pull', COALESCE(t.pull, 0),
		'state', CASE
			WHEN t.status IS NOT NULL AND t.status <> 'skipped' THEN CASE
				WHEN EXISTS (SELECT 1 FROM copias c WHERE c.app_id = t.app_id AND c.pull = t.pull AND c.seco_run = 0
					AND c.gone_at IS NULL AND c.run_id > t.run_id) THEN 'again'
				WHEN t.status = 'expected' THEN 'passed'
				WHEN t.status = 'flaky' THEN 'flaky'
				ELSE 'failed' END
			WHEN f.visto_at IS NOT NULL THEN 'seen'
			WHEN f.a_mano <> '' THEN 'person'
			ELSE 'missing' END) ORDER BY f.orden, f.n)
	FROM encargo_frases f LEFT JOIN frase_pruebas t ON t.encargo_id = f.encargo_id AND t.n = f.n
	WHERE f.encargo_id = e.id AND NOT f.quitada), '[]'::json)`

// ponerFrases makes texts the encargo's phrases: one it already has keeps
// its number, and with it its test; a new or changed one gets a number no
// other had.
func ponerFrases(ctx context.Context, tx pgx.Tx, id int64, texts []string) error {
	// Two people changing them at once: one after the other.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM encargos WHERE id = $1 FOR UPDATE`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE encargo_frases SET quitada = true WHERE encargo_id = $1 AND NOT quitada AND NOT (texto = ANY($2))`, id, texts); err != nil {
		return err
	}
	for i, t := range texts {
		tag, err := tx.Exec(ctx, `UPDATE encargo_frases SET orden = $3 WHERE encargo_id = $1 AND texto = $2 AND NOT quitada`, id, t, i)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO encargo_frases (encargo_id, n, orden, texto)
			SELECT $1, COALESCE(max(n), 0) + 1, $2, $3 FROM encargo_frases WHERE encargo_id = $1`, id, i, t); err != nil {
			return err
		}
	}
	return nil
}

// SetFrases changes how the person will know the encargo is done, while it
// is open.
func (s *Store) SetFrases(ctx context.Context, id int64, who string, texts []string) (Encargo, error) {
	if texts == nil {
		texts = []string{}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Encargo{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE encargos SET updated_at = now() WHERE id = $1 AND status NOT IN ('reviewed', 'cancelled')`, id)
	if err != nil {
		return Encargo{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, err := s.Encargo(ctx, id); err != nil {
			return Encargo{}, err // ErrNotFound
		}
		return Encargo{}, ErrEncargoState
	}
	if err := ponerFrases(ctx, tx, id, texts); err != nil {
		return Encargo{}, err
	}
	if err := logEncargo(ctx, tx, id, who, "frases", strings.Join(texts, "\n")); err != nil {
		return Encargo{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Encargo{}, err
	}
	return s.Encargo(ctx, id)
}

// VerFrase notes that a person looked at a phrase no test proves, or takes
// it back.
func (s *Store) VerFrase(ctx context.Context, id int64, n int, who string, seen bool) (Encargo, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE encargo_frases f SET visto_por = CASE WHEN $4 THEN $3 ELSE '' END, visto_at = CASE WHEN $4 THEN now() END
		FROM encargos e WHERE e.id = f.encargo_id AND f.encargo_id = $1 AND f.n = $2 AND NOT f.quitada AND e.status NOT IN ('reviewed', 'cancelled')`,
		id, n, who, seen)
	if err != nil {
		return Encargo{}, err
	}
	if tag.RowsAffected() == 0 {
		return Encargo{}, ErrEncargoState
	}
	return s.Encargo(ctx, id)
}

// FrasesAMano notes which phrases no test can prove, each with why, as the
// agent that has the encargo says when it hands it over; the ones it does
// not name have a test, or none.
func (s *Store) FrasesAMano(ctx context.Context, id, keyID int64, why map[int]string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// What a person looked at was the work of before.
		tag, err := tx.Exec(ctx, `UPDATE encargo_frases f SET a_mano = '', visto_por = '', visto_at = NULL FROM encargos e
			WHERE e.id = f.encargo_id AND e.id = $1 AND e.key_id = $2 AND e.status IN ('taken', 'waiting')`, id, keyID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		for n, w := range why {
			if _, err := tx.Exec(ctx, `UPDATE encargo_frases SET a_mano = $3 WHERE encargo_id = $1 AND n = $2`, id, n, w); err != nil {
				return err
			}
		}
		return nil
	})
}

// EncargosConFrases are an app's open encargos that say how the person will
// know they are done, with their history (the branch an avance named).
func (s *Store) EncargosConFrases(ctx context.Context, orgID int64, app string) ([]Encargo, error) {
	rows, err := s.pool.Query(ctx, `SELECT e.id FROM encargos e WHERE e.org_id = $1 AND e.app = $2 AND e.status NOT IN ('reviewed', 'cancelled')
		AND EXISTS (SELECT 1 FROM encargo_frases f WHERE f.encargo_id = e.id AND NOT f.quitada) ORDER BY e.id`, orgOr(orgID), app)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	out := make([]Encargo, 0, len(ids))
	for _, id := range ids {
		e, err := s.Encargo(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// SaveFrasesTests keeps what the copy of the encargo's branch said of its
// phrases in run runID: all of them, so one whose test is gone has none. A
// run older than the one kept changes nothing.
func (s *Store) SaveFrasesTests(ctx context.Context, id, appID int64, pull int, runID int64, got map[int]pruebas.Result) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM encargos WHERE id = $1 FOR UPDATE`, id); err != nil {
			return err
		}
		var newer bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM frase_pruebas WHERE encargo_id = $1 AND run_id > $2)`, id, runID).Scan(&newer); err != nil || newer {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM frase_pruebas WHERE encargo_id = $1`, id); err != nil {
			return err
		}
		for n, r := range got {
			if _, err := tx.Exec(ctx, `INSERT INTO frase_pruebas (encargo_id, n, app_id, pull, run_id, name, status) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				id, n, appID, pull, runID, r.Name, r.Status); err != nil {
				return err
			}
		}
		return nil
	})
}
