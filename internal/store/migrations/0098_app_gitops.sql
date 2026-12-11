-- GitOps 1/7, Espejo (encargo 157): an app can keep its configuration in a
-- git repository of its own (not the app's), and rendimiento writes there
-- each version it deploys: the spec it ran with, the version (number,
-- commit, images by digest) and where it runs. The cluster still follows
-- rendimiento, not git: the repository is a record anyone can read, diff
-- and restore from.
-- mode: 'apagado' (nothing is written) or 'espejo'. Later modes ('git',
-- where the repository decides) come with their own encargos.
-- repo: owner/name on the app's forja; branch: where it writes; folder:
-- where in the repository ('' is its root; apps sharing a repository each
-- take a folder).
-- last_*: the last write. last_error says why the last write failed (the
-- deploy itself never waits for it nor fails because of it).
-- Only adds: the previous version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS app_gitops (
    app_id       BIGINT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
    mode         TEXT NOT NULL DEFAULT 'apagado' CHECK (mode IN ('apagado', 'espejo')),
    repo         TEXT NOT NULL DEFAULT '',
    branch       TEXT NOT NULL DEFAULT 'main',
    folder       TEXT NOT NULL DEFAULT '',
    last_release BIGINT,
    last_commit  TEXT NOT NULL DEFAULT '',
    last_error   TEXT NOT NULL DEFAULT '',
    last_at      TIMESTAMPTZ,
    updated_by   TEXT NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
