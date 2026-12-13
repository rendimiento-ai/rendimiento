-- Seguridad 2 (encargo 167): each run's security review (run_seguridad:
-- its findings, what was and was not looked at, whether it stops the
-- deploy), and the passes people give a finding that stops it, with who,
-- when and why, like a retention (pases_seguridad: one live per finding
-- and app; lifting keeps it, with who and when). Only adds.
CREATE TABLE IF NOT EXISTS run_seguridad (
    run_id     BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    app_id     BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    revision   JSONB NOT NULL,
    detenida   BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS run_seguridad_app ON run_seguridad (app_id, run_id DESC);

CREATE TABLE IF NOT EXISTS pases_seguridad (
    id            BIGSERIAL PRIMARY KEY,
    app_id        BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    huella        TEXT NOT NULL,
    titulo        TEXT NOT NULL DEFAULT '',
    razon         TEXT NOT NULL,
    por           TEXT NOT NULL,
    run_id        BIGINT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    levantado_at  TIMESTAMPTZ,
    levantado_por TEXT NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS pases_seguridad_vivo ON pases_seguridad (app_id, huella) WHERE levantado_at IS NULL;
