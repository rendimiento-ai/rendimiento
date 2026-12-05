CREATE TABLE backup_restore_requests (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT REFERENCES apps(id) ON DELETE CASCADE,
    requested_by TEXT NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    lease_until TIMESTAMPTZ,
    generation INTEGER NOT NULL DEFAULT 0
);

-- NULL identifies the platform database; application IDs start at one.
CREATE UNIQUE INDEX backup_restore_requests_active
    ON backup_restore_requests (COALESCE(app_id, 0)) WHERE finished_at IS NULL;
CREATE INDEX backup_restore_requests_ready
    ON backup_restore_requests (id) WHERE finished_at IS NULL;
