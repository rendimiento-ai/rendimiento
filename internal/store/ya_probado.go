package store

import (
	"context"
	"time"
)

// PassedBranchRuns are an app's runs that passed lately off its default
// branch (a branch's, an integration candidate's), newest first: the ones
// whose commit a push to the default branch may be the same files as
// (platform.yaProbado).
func (s *Store) PassedBranchRuns(ctx context.Context, appID int64, defaultBranch string, since time.Time, limit int) ([]*Run, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+runCols+` FROM runs
		WHERE app_id = $1 AND status = $2 AND NOT deploy AND branch <> $3 AND finished_at >= $4
		ORDER BY finished_at DESC LIMIT $5`, appID, RunSucceeded, defaultBranch, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
