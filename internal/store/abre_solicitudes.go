package store

import "context"

// SetAppOpensPulls is whether rendimiento opens the pull request of each of
// the app's branches once it passes its run. It never merges it.
func (s *Store) SetAppOpensPulls(ctx context.Context, appID int64, on bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE apps SET abre_solicitudes = $2 WHERE id = $1`, appID, on)
	return err
}

// PullOpenedAlone says whether rendimiento already opened a pull request of
// the branch by itself: it opens one per branch, never a second.
func (s *Store) PullOpenedAlone(ctx context.Context, appID int64, branch string) (bool, error) {
	var had bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM solicitudes_abiertas WHERE app_id = $1 AND branch = $2)`, appID, branch).Scan(&had)
	return had, err
}

// NotePullOpenedAlone keeps that rendimiento opened the branch's pull request.
func (s *Store) NotePullOpenedAlone(ctx context.Context, appID int64, branch string, number int) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO solicitudes_abiertas (app_id, branch, number) VALUES ($1, $2, $3)
		ON CONFLICT (app_id, branch) DO UPDATE SET number = EXCLUDED.number, at = now()`, appID, branch, number)
	return err
}
