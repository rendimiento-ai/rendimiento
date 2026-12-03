package store

import (
	"context"
	"time"
)

// ---- «Ahora»: who works on what (Ruta 267) ----
//
// The person could not tell when an agent was working, nor on what: the
// cargos said it, one by one, on a tab few open. Ahora puts each key that is
// working (or worked today) in one place: its open cargo and the to-dos it
// said it does, the encargos it has, and its last call. And a cargo nobody
// handed over stops holding its to-dos: after CargoActivo without a call it
// is closed (CerrarCargosQuietos).

// AhoraVentana is how far back a key with no open cargo and no encargo
// still shows in Ahora: what it did today.
const AhoraVentana = 24 * time.Hour

// AhoraEntrada is a to-do an open cargo said it is doing.
type AhoraEntrada struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Done  bool   `json:"done"`
	// App and Tags say what app it is about, for who may see it.
	App  string   `json:"-"`
	Tags []string `json:"-"`
}

// AhoraCargo is a key's open cargo.
type AhoraCargo struct {
	ID       int64          `json:"id"`
	Purpose  string         `json:"purpose"`
	Since    time.Time      `json:"since"`
	Entradas []AhoraEntrada `json:"entradas"`
}

// AhoraEncargo is an encargo a key has taken (or waits on a run of).
type AhoraEncargo struct {
	ID     int64  `json:"id"`
	Title  string `json:"title"`
	App    string `json:"app,omitempty"`
	Status string `json:"status"`
	// Doing is what the agent last said it is doing (encargo_avance).
	Doing string `json:"doing,omitempty"`
	// WaitingRun is the run it waits on (status waiting).
	WaitingRun *int64 `json:"waitingRun,omitempty"`
}

// AhoraLlamada is a key's last tool call.
type AhoraLlamada struct {
	Tool string    `json:"tool"`
	At   time.Time `json:"at"`
	OK   bool      `json:"ok"`
}

// AhoraLlave is what one agent key is doing now.
type AhoraLlave struct {
	KeyID    int64          `json:"keyId"`
	Llave    string         `json:"llave"`
	Role     string         `json:"role"`
	Cargo    *AhoraCargo    `json:"cargo,omitempty"`
	Encargos []AhoraEncargo `json:"encargos"`
	Ultima   *AhoraLlamada  `json:"ultima,omitempty"`
}

// Ahora is, for each key of an organization that has an open cargo, an
// encargo in hand, or made a call in the last AhoraVentana, what it is
// doing; the one heard from last first.
func (s *Store) Ahora(ctx context.Context, orgID int64) ([]AhoraLlave, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT k.id, k.name, k.role, c.id, c.purpose, c.started_at, la.tool, la.at, la.ok
		FROM agent_keys k
		LEFT JOIN cargos c ON c.key_id = k.id AND c.ended_at IS NULL
		LEFT JOIN LATERAL (SELECT a.tool, a.at, a.ok FROM agent_actions a WHERE a.key_id = k.id ORDER BY a.at DESC LIMIT 1) la ON true
		WHERE k.org_id = $1 AND k.revoked_at IS NULL AND (
			c.id IS NOT NULL OR la.at > now() - make_interval(secs => $2)
			OR EXISTS (SELECT 1 FROM encargos e WHERE e.key_id = k.id AND e.status IN ('taken', 'waiting')))
		ORDER BY COALESCE(la.at, c.started_at) DESC NULLS LAST, k.id`, orgOr(orgID), AhoraVentana.Seconds())
	if err != nil {
		return nil, err
	}
	out := []AhoraLlave{}
	byKey := map[int64]int{}
	byCargo := map[int64]int{}
	var keys, cargos []int64
	for rows.Next() {
		var l AhoraLlave
		var cid *int64
		var purpose *string
		var since *time.Time
		var tool *string
		var at *time.Time
		var ok *bool
		if err := rows.Scan(&l.KeyID, &l.Llave, &l.Role, &cid, &purpose, &since, &tool, &at, &ok); err != nil {
			rows.Close()
			return nil, err
		}
		l.Encargos = []AhoraEncargo{}
		if cid != nil {
			l.Cargo = &AhoraCargo{ID: *cid, Purpose: *purpose, Since: *since, Entradas: []AhoraEntrada{}}
			byCargo[*cid] = len(out)
			cargos = append(cargos, *cid)
		}
		if at != nil {
			l.Ultima = &AhoraLlamada{Tool: *tool, At: *at, OK: *ok}
		}
		byKey[l.KeyID] = len(out)
		keys = append(keys, l.KeyID)
		out = append(out, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	if len(cargos) > 0 {
		rows, err = s.pool.Query(ctx, `SELECT ce.cargo_id, e.id, e.title, e.done, COALESCE(e.app, ''), e.tags FROM cargo_entradas ce JOIN ruta_entries e ON e.id = ce.entry_id
			WHERE ce.cargo_id = ANY($1) ORDER BY ce.cargo_id, e.id`, cargos)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var cid int64
			var e AhoraEntrada
			if err := rows.Scan(&cid, &e.ID, &e.Title, &e.Done, &e.App, &e.Tags); err != nil {
				rows.Close()
				return nil, err
			}
			c := out[byCargo[cid]].Cargo
			c.Entradas = append(c.Entradas, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	rows, err = s.pool.Query(ctx, `SELECT key_id, id, title, COALESCE(app, ''), status, doing, waiting_run FROM encargos
		WHERE key_id = ANY($1) AND status IN ('taken', 'waiting') ORDER BY key_id, updated_at DESC`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var kid int64
		var e AhoraEncargo
		if err := rows.Scan(&kid, &e.ID, &e.Title, &e.App, &e.Status, &e.Doing, &e.WaitingRun); err != nil {
			return nil, err
		}
		l := &out[byKey[kid]]
		l.Encargos = append(l.Encargos, e)
	}
	return out, rows.Err()
}

// CerradoSolo is the handover of a cargo closed for want of calls.
const CerradoSolo = "Se cerró solo: nadie lo entregó y no hubo llamadas en 6 horas."

// CerrarCargosQuietos closes, in every organization, the open cargos with
// no call in idle (their last call, or their start when they made none):
// an agent that went away without handing over stops holding its to-dos.
// The agent, if it comes back, takes another. It returns the ones closed.
func (s *Store) CerrarCargosQuietos(ctx context.Context, idle time.Duration) ([]Cargo, error) {
	rows, err := s.pool.Query(ctx, `
		WITH quietos AS (
			SELECT c.id FROM cargos c
			WHERE c.ended_at IS NULL
			  AND COALESCE((SELECT max(a.at) FROM agent_actions a WHERE a.cargo_id = c.id), c.started_at) < now() - make_interval(secs => $1)
		)
		UPDATE cargos c SET ended_at = now(), entrega = $2
		FROM quietos q, agent_keys k WHERE c.id = q.id AND k.id = c.key_id AND c.ended_at IS NULL
		RETURNING `+cargoCols, idle.Seconds(), CerradoSolo)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Cargo
	for rows.Next() {
		c, err := scanCargo(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
