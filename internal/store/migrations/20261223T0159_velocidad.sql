-- How long some paths of an app take in its copies (previews.speed, Ruta
-- 294): one row per path and measurement. pull 0 is a copy of the default
-- branch, measured the same way to know how much it varies by itself. A
-- measurement that could not be made is one row with no path and why.
-- Only adds: the previous version, running beside this one for a few
-- seconds, does not read it.
CREATE TABLE IF NOT EXISTS velocidad (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    pull INTEGER NOT NULL DEFAULT 0,
    run_id BIGINT NOT NULL,
    sha TEXT NOT NULL DEFAULT '',
    path TEXT NOT NULL DEFAULT '',
    p50 DOUBLE PRECISION NOT NULL DEFAULT 0, -- milliseconds
    p95 DOUBLE PRECISION NOT NULL DEFAULT 0,
    errors INTEGER NOT NULL DEFAULT 0,
    samples INTEGER NOT NULL DEFAULT 0,
    note TEXT NOT NULL DEFAULT '',           -- the last error, or why nothing was measured
    at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS velocidad_app ON velocidad (app_id, pull, id DESC);
