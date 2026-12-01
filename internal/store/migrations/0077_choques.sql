-- What merging two commits of an app gives, as git merge-tree would say it
-- (encargo 109): the files where they conflict, none when the merge is
-- clean, or why it could not be worked out. Kept by the pair of commits,
-- the lower SHA first: the answer never changes for them, so it is worked
-- out once, and a new commit on a branch or on the default branch asks
-- again only for its own pairs. Rows not used for 30 days are removed.
--
-- Only added: the previous version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS choques (
    app_id    BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    a_sha     TEXT NOT NULL,
    b_sha     TEXT NOT NULL,
    -- a_encargo, b_encargo: the encargo whose branch each commit was on
    -- when it was worked out (0: the default branch), so that once one is
    -- merged, the ready ones that conflicted with it can say so.
    a_encargo BIGINT NOT NULL DEFAULT 0,
    b_encargo BIGINT NOT NULL DEFAULT 0,
    base_sha  TEXT NOT NULL DEFAULT '',
    archivos  TEXT[] NOT NULL DEFAULT '{}',
    -- motivo: '' when it was worked out, else why it could not be
    -- (too-many-files, unrelated).
    motivo    TEXT NOT NULL DEFAULT '',
    hecho     TIMESTAMPTZ NOT NULL DEFAULT now(),
    usado     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, a_sha, b_sha),
    CHECK (a_sha < b_sha)
);

-- A person asked the agent of a ready encargo to update its branch, which
-- conflicts with the default branch (the «Pedir que la actualice» button):
-- the comment that asked, and the branch's commit then. One per encargo,
-- the latest.
CREATE TABLE IF NOT EXISTS choques_pedidos (
    encargo_id    BIGINT PRIMARY KEY REFERENCES encargos(id) ON DELETE CASCADE,
    sha           TEXT NOT NULL,
    comentario_id BIGINT REFERENCES comentarios(id) ON DELETE SET NULL,
    pedido        TIMESTAMPTZ NOT NULL DEFAULT now()
);
