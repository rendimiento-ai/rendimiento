-- Peldaños 3 (encargo 174, decision 306): suggestions from the steps'
-- history, the olfato and the savings of each run.
-- app_peldanos: an app's olfato setting (on unless a person turns it off)
-- and the rungs set in its Settings with «Apply» (step id → from:), which
-- win over rendimiento.yaml. run_archivos: the files a branch's run
-- changed against the default branch, what the olfato learns from.
-- step_olfato: a step the olfato brought down to «Cada envío» on that run,
-- and why. run_ahorro: how many seconds of machine the run took, against
-- what running every step would have taken.
-- Only adds tables: the previous version never reads them.
CREATE TABLE IF NOT EXISTS app_peldanos (
    app_id      BIGINT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
    olfato      BOOLEAN NOT NULL DEFAULT true,
    ajustes     JSONB NOT NULL DEFAULT '{}',
    por         TEXT NOT NULL DEFAULT '',
    actualizado TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS run_archivos (
    run_id   BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    archivos TEXT[] NOT NULL DEFAULT '{}',
    completo BOOLEAN NOT NULL DEFAULT true
);
CREATE TABLE IF NOT EXISTS step_olfato (
    run_id   BIGINT NOT NULL REFERENCES runs(id) ON DELETE CASCADE,
    step_id  TEXT NOT NULL,
    desde    SMALLINT NOT NULL,
    rutas    JSONB NOT NULL DEFAULT '[]',
    por      TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (run_id, step_id)
);
CREATE TABLE IF NOT EXISTS run_ahorro (
    run_id       BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    seg_corridos INTEGER NOT NULL,
    seg_todo     INTEGER NOT NULL
);
