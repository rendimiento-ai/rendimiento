-- What is hard to use on an app's pages in its copies (previews.usability,
-- Ruta 294): one row per look. pull 0 is a copy of the default branch's
-- published release, to tell what a branch brought from what was there. A
-- look that could not be made has no pages and says why. Its pictures
-- (JPEG) go apart, only of a pull request's pages where something was found.
-- Only adds: the previous version, running beside this one for a few
-- seconds, does not read it.
CREATE TABLE IF NOT EXISTS usabilidad (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    pull INTEGER NOT NULL DEFAULT 0,
    run_id BIGINT NOT NULL,
    sha TEXT NOT NULL DEFAULT '',
    pages JSONB NOT NULL DEFAULT '[]',
    note TEXT NOT NULL DEFAULT '',
    at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS usabilidad_app ON usabilidad (app_id, pull, id DESC);

CREATE TABLE IF NOT EXISTS usabilidad_capturas (
    look_id BIGINT NOT NULL REFERENCES usabilidad (id) ON DELETE CASCADE,
    path TEXT NOT NULL,
    width INTEGER NOT NULL,
    jpg BYTEA NOT NULL,
    PRIMARY KEY (look_id, path, width)
);
