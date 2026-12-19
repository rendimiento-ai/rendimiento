-- Encargo 118: an app that merges by itself can test each approved pull
-- request on top of the default branch before merging it (integration_queue
-- entries with publish = true are merged by rendimiento once they pass).
ALTER TABLE apps ADD COLUMN IF NOT EXISTS integration_queue BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE integration_queue ADD COLUMN IF NOT EXISTS publish BOOLEAN NOT NULL DEFAULT false;
-- The candidate run an entry was closed with, kept after its scratch
-- branch is retired: which run failed, or which one merged.
ALTER TABLE integration_queue ADD COLUMN IF NOT EXISTS last_run_id BIGINT REFERENCES runs(id) ON DELETE SET NULL;
ALTER TABLE runs DROP CONSTRAINT IF EXISTS runs_merge_state_check;
ALTER TABLE runs ADD CONSTRAINT runs_merge_state_check
    CHECK (merge_state IN ('', 'merged', 'conflict', 'resolved', 'blocked', 'queued', 'broke'));
