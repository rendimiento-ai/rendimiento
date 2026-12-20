-- Measuring the conflicts and the rounds a branch takes before it is merged
-- (encargo 183). What was not kept until now cannot be rebuilt: the page
-- tells «none» from «not known yet» by when this migration was applied.
--
-- Only added: the previous version neither reads nor writes any of it.

-- base_main: the last commit of the default branch a branch's commit held
-- when its run started ('' when not known). When it differs from that of the
-- branch's run before it, the default branch was brought in between, by a
-- merge or by a rebase.
ALTER TABLE runs ADD COLUMN IF NOT EXISTS base_main TEXT NOT NULL DEFAULT '';

-- When each branch went into the default branch, by a person or by
-- rendimiento, with its head then.
CREATE TABLE IF NOT EXISTS ramas_integradas (
    app_id BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    rama   TEXT NOT NULL,
    sha    TEXT NOT NULL DEFAULT '',
    cuando TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, rama, sha)
);
CREATE INDEX IF NOT EXISTS ramas_integradas_cuando ON ramas_integradas (app_id, cuando);

-- A branch's commit seen to conflict with the default branch, and in which
-- files (none when only the conflict was known). The choques table forgets
-- what nobody reads for 30 days; this one keeps it for the trend.
CREATE TABLE IF NOT EXISTS choques_vistos (
    app_id   BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    rama     TEXT NOT NULL,
    sha      TEXT NOT NULL,
    archivos TEXT[] NOT NULL DEFAULT '{}',
    cuando   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, rama, sha)
);
CREATE INDEX IF NOT EXISTS choques_vistos_cuando ON choques_vistos (app_id, cuando);

-- What resolved a conflict: joining the lines both sides added, the files'
-- syntax, an agent or a person. sha is the commit that resolved it.
CREATE TABLE IF NOT EXISTS choques_resueltos (
    app_id   BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    rama     TEXT NOT NULL,
    sha      TEXT NOT NULL,
    metodo   TEXT NOT NULL CHECK (metodo IN ('lineas', 'sintaxis', 'agente', 'persona')),
    archivos TEXT[] NOT NULL DEFAULT '{}',
    cuando   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, rama, sha)
);
CREATE INDEX IF NOT EXISTS choques_resueltos_cuando ON choques_resueltos (app_id, cuando);

-- What was kept for other ends, so the trend does not start empty. It is a
-- part: the weeks before this migration are shown as «at least».
INSERT INTO ramas_integradas (app_id, rama, sha, cuando)
SELECT DISTINCT ON (a.id, r.branch, r.merged_sha) a.id, r.branch, r.merged_sha, r.merged_at
FROM ruta_ramas r
JOIN ruta_entries e ON e.id = r.entry_id
JOIN apps a ON a.name = e.app AND a.org_id = e.org_id
WHERE r.merged_at IS NOT NULL AND r.merged_sha <> '' AND r.branch <> a.default_branch
ORDER BY a.id, r.branch, r.merged_sha, r.merged_at
ON CONFLICT DO NOTHING;

INSERT INTO choques_vistos (app_id, rama, sha, archivos, cuando)
SELECT DISTINCT ON (c.app_id, r.branch, r.sha) c.app_id, r.branch, r.sha, c.archivos, c.hecho
FROM choques c
JOIN runs r ON r.app_id = c.app_id AND NOT r.deploy
    AND r.sha = CASE WHEN c.a_encargo = 0 THEN c.b_sha ELSE c.a_sha END
WHERE (c.a_encargo = 0) <> (c.b_encargo = 0) AND cardinality(c.archivos) > 0
ORDER BY c.app_id, r.branch, r.sha, c.hecho
ON CONFLICT DO NOTHING;

INSERT INTO choques_vistos (app_id, rama, sha, cuando)
SELECT DISTINCT ON (app_id, branch, sha) app_id, branch, sha, COALESCE(finished_at, created_at)
FROM runs WHERE merge_state IN ('conflict', 'resolved') AND NOT deploy
ORDER BY app_id, branch, sha, id
ON CONFLICT DO NOTHING;
