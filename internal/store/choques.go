package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/rendimiento-ai/rendimiento/internal/choques"
)

// ---- what merging two commits gives (encargo 109) ----

// Choques are the kept results of merging pairs of an app's commits, by
// pair (choques.Key's order). A pair never worked out is not in the map.
// Reading a pair keeps it another 30 days (marked at most once a day).
func (s *Store) Choques(ctx context.Context, appID int64, pares [][2]string) (map[[2]string]choques.Result, error) {
	out := map[[2]string]choques.Result{}
	if len(pares) == 0 {
		return out, nil
	}
	as, bs := make([]string, len(pares)), make([]string, len(pares))
	for i, p := range pares {
		as[i], bs[i] = choques.Key(p[0], p[1])
	}
	rows, err := s.pool.Query(ctx, `SELECT c.a_sha, c.b_sha, c.base_sha, c.archivos, c.motivo, c.hecho
		FROM choques c JOIN unnest($2::text[], $3::text[]) AS p(a, b) ON c.a_sha = p.a AND c.b_sha = p.b
		WHERE c.app_id = $1`, appID, as, bs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b string
		var r choques.Result
		if err := rows.Scan(&a, &b, &r.Base, &r.Files, &r.Why, &r.At); err != nil {
			return nil, err
		}
		if r.Files == nil {
			r.Files = []string{}
		}
		out[[2]string{a, b}] = r
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	_, err = s.pool.Exec(ctx, `UPDATE choques c SET usado = now()
		FROM unnest($2::text[], $3::text[]) AS p(a, b)
		WHERE c.app_id = $1 AND c.a_sha = p.a AND c.b_sha = p.b AND c.usado < now() - interval '1 day'`, appID, as, bs)
	return out, err
}

// GuardarChoque keeps what merging two commits gave: x on encargo ex's
// branch, y on ey's (0: the default branch).
func (s *Store) GuardarChoque(ctx context.Context, appID int64, x, y string, ex, ey int64, r choques.Result) error {
	a, b := choques.Key(x, y)
	ea, eb := ex, ey
	if a != x {
		ea, eb = ey, ex
	}
	files := r.Files
	if files == nil {
		files = []string{}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO choques (app_id, a_sha, b_sha, a_encargo, b_encargo, base_sha, archivos, motivo) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (app_id, a_sha, b_sha) DO UPDATE SET a_encargo = EXCLUDED.a_encargo, b_encargo = EXCLUDED.b_encargo,
			base_sha = EXCLUDED.base_sha, archivos = EXCLUDED.archivos, motivo = EXCLUDED.motivo, hecho = now(), usado = now()`,
		appID, a, b, ea, eb, r.Base, files, r.Why)
	return err
}

// ChoquesPrevios are the kept conflicts of these commits with the branches
// of the app's encargos reviewed since (merged): what the default branch
// brought them.
func (s *Store) ChoquesPrevios(ctx context.Context, appID int64, shas []string) ([]choques.Previo, error) {
	if len(shas) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT x.sha, x.otro, x.archivos FROM (
			SELECT c.a_sha AS sha, c.b_encargo AS otro, c.archivos FROM choques c WHERE c.app_id = $1 AND c.a_sha = ANY($2)
			UNION ALL
			SELECT c.b_sha, c.a_encargo, c.archivos FROM choques c WHERE c.app_id = $1 AND c.b_sha = ANY($2)
		) x JOIN encargos e ON e.id = x.otro AND e.status = $3
		WHERE x.otro <> 0 AND cardinality(x.archivos) > 0
		ORDER BY x.sha, x.otro`, appID, shas, EncargoReviewed)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (choques.Previo, error) {
		var p choques.Previo
		err := r.Scan(&p.SHA, &p.Encargo, &p.Files)
		return p, err
	})
}

// PedidoActualizar is a person's request that a ready encargo's agent
// update its branch: the branch's commit then, and the comment that asked.
type PedidoActualizar struct {
	SHA        string
	At         time.Time
	AnsweredAt *time.Time // when its agent answered the comment
}

// PedirActualizar asks a ready encargo's agent, in a comment of the person
// on it, to update its branch, whose commit is sha now.
func (s *Store) PedirActualizar(ctx context.Context, orgID, encargoID int64, sha, author, body string) (Comentario, error) {
	c, err := s.ComentarEncargo(ctx, orgID, encargoID, author, body)
	if err != nil {
		return c, err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO choques_pedidos (encargo_id, sha, comentario_id) VALUES ($1, $2, $3)
		ON CONFLICT (encargo_id) DO UPDATE SET sha = EXCLUDED.sha, comentario_id = EXCLUDED.comentario_id, pedido = now()`,
		encargoID, sha, c.ID)
	return c, err
}

// PedidosActualizar are the requests to update their branch of these
// encargos, by encargo.
func (s *Store) PedidosActualizar(ctx context.Context, encargos []int64) (map[int64]PedidoActualizar, error) {
	out := map[int64]PedidoActualizar{}
	if len(encargos) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT p.encargo_id, p.sha, p.pedido, c.answered_at
		FROM choques_pedidos p LEFT JOIN comentarios c ON c.id = p.comentario_id
		WHERE p.encargo_id = ANY($1)`, encargos)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var p PedidoActualizar
		if err := rows.Scan(&id, &p.SHA, &p.At, &p.AnsweredAt); err != nil {
			return nil, err
		}
		out[id] = p
	}
	return out, rows.Err()
}

// OlvidarChoques removes the pairs nobody read in 30 days: their commits
// are merged or gone.
func (s *Store) OlvidarChoques(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM choques WHERE usado < now() - interval '30 days'`)
	return tag.RowsAffected(), err
}

// EncargosEntregados are an app's delivered encargos (waiting for a
// person's review), the oldest first.
func (s *Store) EncargosEntregados(ctx context.Context, orgID int64, app string) ([]Encargo, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+encargoCols+encargoFrom+`
		WHERE e.org_id = $1 AND e.app = $2 AND e.status = $3 ORDER BY e.id LIMIT 100`, orgOr(orgID), app, EncargoDelivered)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Encargo, error) { return scanEncargo(r) })
}
