-- Retenciones (encargo 143, Renovate 4): a dependency update an app decided
-- to wait for (esperar) or not to take (no_tomar), with its reason, its
-- evidence, who decided and when it is looked at again: a security advisory
-- on the version kept (revisar = aviso), a date (fecha) or a version that
-- says it fixes the reason (version). permitidas is Renovate's
-- allowedVersions for the dependency ("<3"); rama the branch that wrote
-- that rule into the app's renovate.json, and rama_levantar the one that
-- took it out. A retention is lifted, never deleted. Only adds: the
-- previous version reads none of it.
CREATE TABLE IF NOT EXISTS retenciones (
    id              BIGSERIAL PRIMARY KEY,
    org_id          BIGINT NOT NULL,
    app_id          BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    dependencia     TEXT NOT NULL,
    permitidas      TEXT NOT NULL,
    retenida        TEXT NOT NULL DEFAULT '',
    decision        TEXT NOT NULL,
    razon           TEXT NOT NULL,
    evidencia       TEXT NOT NULL DEFAULT '',
    run_id          BIGINT,
    revisar         TEXT NOT NULL DEFAULT 'aviso',
    revisar_fecha   DATE,
    revisar_version TEXT NOT NULL DEFAULT '',
    quien           TEXT NOT NULL,
    rama            TEXT NOT NULL DEFAULT '',
    levantada_at    TIMESTAMPTZ,
    levantada_por   TEXT NOT NULL DEFAULT '',
    levantada_razon TEXT NOT NULL DEFAULT '',
    rama_levantar   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS retenciones_de_app ON retenciones (app_id, id DESC);
CREATE UNIQUE INDEX IF NOT EXISTS retenciones_una_viva ON retenciones (app_id, lower(dependencia)) WHERE levantada_at IS NULL;
