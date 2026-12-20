-- Encargo 184: the integration queue tests several candidates at once, each
-- on top of the ones ahead of it. How many is the app's setting.
ALTER TABLE apps ADD COLUMN IF NOT EXISTS integration_queue_size INTEGER NOT NULL DEFAULT 3
    CHECK (integration_queue_size BETWEEN 1 AND 5);
-- One candidate in CI per app was also an index. The previous version does
-- not need it: it gives a candidate only to the first open entry (the
-- condition is in its UPDATE), and one found on another base is made again.
DROP INDEX IF EXISTS integration_queue_active_test;
