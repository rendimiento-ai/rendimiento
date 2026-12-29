-- Trying several branches together (Ruta 409): the open branches a person
-- asked to join in a temporary branch, whose run and copy say how they go
-- together. Nothing is merged by it. Only adds.
CREATE TABLE IF NOT EXISTS juntas (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    run_id BIGINT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    rama TEXT NOT NULL,   -- the temporary branch
    sha TEXT NOT NULL,    -- its commit
    ramas JSONB NOT NULL, -- the branches asked for, and why one was left out
    por TEXT NOT NULL,
    creada TIMESTAMPTZ NOT NULL DEFAULT now(),
    cerrada TIMESTAMPTZ   -- its copy and its temporary branch are gone
);
-- One at a time in an app: another one takes its place.
CREATE UNIQUE INDEX IF NOT EXISTS juntas_abierta ON juntas (app_id) WHERE cerrada IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS juntas_run ON juntas (run_id);
