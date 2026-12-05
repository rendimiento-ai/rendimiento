CREATE TABLE backup_restore_drills (
    id TEXT PRIMARY KEY CHECK (length(id) BETWEEN 1 AND 128),
    app_id BIGINT REFERENCES apps(id) ON DELETE CASCADE,
    backup TEXT NOT NULL CHECK (length(backup) <= 253 AND (backup <> '' OR result = 'backup_unavailable')),
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL CHECK (finished_at >= started_at),
    result TEXT NOT NULL CHECK (result IN (
        'verified', 'backup_unavailable', 'restore_failed', 'data_mismatch', 'cleanup_failed'
    ))
);

CREATE INDEX backup_restore_drills_latest
    ON backup_restore_drills (app_id, finished_at DESC, id DESC);
CREATE INDEX backup_restore_drills_latest_good
    ON backup_restore_drills (app_id, finished_at DESC, id DESC) WHERE result = 'verified';
