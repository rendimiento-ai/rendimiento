package store

import (
	"context"
	"time"
)

// What the list of open branches says of a branch's age (Ruta 363).

// BranchesSince is when each of the app's branches first ran since it was
// last merged: a name used again is a new branch.
func (s *Store) BranchesSince(ctx context.Context, appID int64) (map[string]time.Time, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.branch, min(r.created_at)
		FROM runs r
		LEFT JOIN (SELECT rama, max(cuando) AS cuando FROM ramas_integradas WHERE app_id = $1 GROUP BY rama) i ON i.rama = r.branch
		WHERE r.app_id = $1 AND (i.cuando IS NULL OR r.created_at > i.cuando)
		GROUP BY r.branch`, appID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]time.Time{}
	for rows.Next() {
		var b string
		var at time.Time
		if err := rows.Scan(&b, &at); err != nil {
			return nil, err
		}
		out[b] = at
	}
	return out, rows.Err()
}

// MergedHeads are the commits each of the app's branches had when it was
// merged, as "branch@sha".
func (s *Store) MergedHeads(ctx context.Context, appID int64) (map[string]bool, error) {
	return s.set(ctx, `SELECT rama || '@' || sha FROM ramas_integradas WHERE app_id = $1`, appID)
}

// BranchesWithAgent are the branches whose encargo an agent has now, by the
// run it is about; EncargosWithAgent tells the ones named after theirs.
func (s *Store) BranchesWithAgent(ctx context.Context, app *App) (map[string]bool, error) {
	return s.set(ctx, `SELECT DISTINCT r.branch FROM encargos e JOIN runs r ON r.id = e.run_id AND r.app_id = $3
		WHERE e.org_id = $1 AND e.app = $2 AND e.status IN ('taken', 'waiting') AND r.branch <> $4`,
		app.OrgID, app.Name, app.ID, app.DefaultBranch)
}

// EncargosWithAgent are the app's encargos an agent has now.
func (s *Store) EncargosWithAgent(ctx context.Context, app *App) (map[int64]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM encargos WHERE org_id = $1 AND app = $2 AND status IN ('taken', 'waiting')`, app.OrgID, app.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// set is a query's one text column, as a set.
func (s *Store) set(ctx context.Context, q string, args ...any) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}
