-- An app may have rendimiento open the pull request of each branch that
-- passes its run (never merging it). Which ones it opened is kept: one a
-- person closed is not opened again on the branch's next push.
ALTER TABLE apps ADD COLUMN IF NOT EXISTS abre_solicitudes BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS solicitudes_abiertas (
    app_id  BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    branch  TEXT NOT NULL,
    number  INTEGER NOT NULL,
    at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, branch)
);
