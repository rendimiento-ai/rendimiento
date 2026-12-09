-- Renovate 3: a branch that updates dependencies (Renovate's, Dependabot's)
-- is tested running before it is merged: its short copy is made even when
-- the app declares no checks en seco, and run_dry_copies says how it went.
-- deps: the copy was made because the branch updates dependencies.
-- started: 'ok' when the copy came up and was ready, 'failed' when it did
-- not, '' when it was never reached. health: 'ok' or 'failed' for the
-- copy's checks (the same as a release's verification), '' when not run.
-- advisory: the checks that ran without dryRun, which only warn. evidence:
-- what the copy's pods showed when it failed (store.ReleaseEvidence), kept
-- for the analysis of the update. Only adds, with defaults: the previous
-- version neither reads nor writes them.
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS deps BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS started TEXT NOT NULL DEFAULT '';
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS health TEXT NOT NULL DEFAULT '';
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS advisory TEXT[] NOT NULL DEFAULT '{}';
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS evidence JSONB;
