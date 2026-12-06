CREATE TABLE integration_queue (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    pull_number BIGINT NOT NULL CHECK (pull_number > 0),
    branch TEXT NOT NULL CHECK (branch <> ''),
    head_sha TEXT NOT NULL CHECK (head_sha ~ '^[a-f0-9]{40}$'),
    requested_by TEXT NOT NULL CHECK (requested_by <> ''),
    queued_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    base_sha TEXT,
    candidate_sha TEXT,
    test_run_id BIGINT UNIQUE REFERENCES runs(id) ON DELETE CASCADE,
    closed_at TIMESTAMPTZ,
    outcome TEXT CHECK (outcome IN ('failed', 'superseded', 'merged')),
    CHECK ((closed_at IS NULL) = (outcome IS NULL)),
    CHECK (
        (base_sha IS NULL AND candidate_sha IS NULL AND test_run_id IS NULL) OR
        (base_sha IS NOT NULL AND candidate_sha IS NOT NULL AND test_run_id IS NOT NULL AND
         base_sha ~ '^[a-f0-9]{40}$' AND candidate_sha ~ '^[a-f0-9]{40}$' AND
         candidate_sha <> base_sha AND candidate_sha <> head_sha)
    )
);

CREATE UNIQUE INDEX integration_queue_open_pull ON integration_queue (app_id, pull_number) WHERE closed_at IS NULL;
CREATE UNIQUE INDEX integration_queue_active_test ON integration_queue (app_id) WHERE closed_at IS NULL AND test_run_id IS NOT NULL;
CREATE INDEX integration_queue_order ON integration_queue (app_id, id) WHERE closed_at IS NULL;
