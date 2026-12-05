ALTER TABLE backup_restore_requests ADD COLUMN schedule_month TEXT;
CREATE UNIQUE INDEX backup_restore_requests_month
    ON backup_restore_requests (COALESCE(app_id, 0), schedule_month)
    WHERE schedule_month IS NOT NULL;
