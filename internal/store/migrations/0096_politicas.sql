-- Policies (encargo 116): who said yes to a branch's run (each person
-- once), what the app's policies decided for it, when rendimiento merged
-- it, and which merged runs each release carried. Only adds.

CREATE TABLE IF NOT EXISTS run_aprobaciones (
    run_id     BIGINT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    quien      TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (run_id, quien)
);

CREATE TABLE IF NOT EXISTS run_politica (
    run_id         BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    app_id         BIGINT NOT NULL,
    decision       JSONB NOT NULL,
    merged_at      TIMESTAMPTZ,
    release_number BIGINT,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS run_politica_por_salir ON run_politica (app_id)
    WHERE merged_at IS NOT NULL AND release_number IS NULL;

CREATE TABLE IF NOT EXISTS release_politicas (
    release_id BIGINT PRIMARY KEY REFERENCES releases(id) ON DELETE CASCADE,
    detalle    JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
