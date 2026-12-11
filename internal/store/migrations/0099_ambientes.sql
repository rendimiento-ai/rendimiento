-- GitOps 2/7, ambientes y promoción (encargo 158): an app can run each
-- version first in environments before production (pruebas, ensayo...),
-- declared in its rendimiento.yaml, and an operator promotes a version from
-- one to the next. Numbers are shared with releases: #78 in pruebas is the
-- same #78 once promoted to production, with the same images and spec.
-- ambiente_versiones: what each environment before production ran, one row
-- per version it got. releases stays production's alone, so everything
-- that reads it (rollback, verification, status) is unchanged.
-- releases.promovida_de: the environment a production release came from
-- ('' for a release deployed straight to production or a rollback).
-- Only adds: the previous version neither reads nor writes either.
CREATE TABLE IF NOT EXISTS ambiente_versiones (
    id          BIGSERIAL PRIMARY KEY,
    app_id      BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    ambiente    TEXT NOT NULL,
    number      BIGINT NOT NULL,
    run_id      BIGINT REFERENCES runs(id) ON DELETE SET NULL,
    sha         TEXT NOT NULL DEFAULT '',
    images      JSONB NOT NULL DEFAULT '{}',
    spec        JSONB NOT NULL DEFAULT '{}',
    promovida_de TEXT NOT NULL DEFAULT '',
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (app_id, ambiente, number)
);
CREATE INDEX IF NOT EXISTS ambiente_versiones_app ON ambiente_versiones (app_id, ambiente, number DESC);

ALTER TABLE releases ADD COLUMN IF NOT EXISTS promovida_de TEXT NOT NULL DEFAULT '';
