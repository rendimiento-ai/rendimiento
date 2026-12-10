-- Renovate 4 (encargo 143): a dependency update's report says what the
-- lockfiles changed (paquetes: [{paquete, ecosistema, antes, despues,
-- archivo, directa}]), the security advisories of the version kept and of
-- the new one (avisos: [{paquete, version, de: actual|nueva, id, resumen,
-- severidad}], avisos_nota why they were not looked at), whether the new
-- version breaks the API the app uses, and a decision with its reason:
-- tomarla, esperar or no_tomar. With esperar or no_tomar it proposes the
-- retention (dependencia, permitidas, retenida); a report on something
-- held reads the retention first (retencion_id), and says whether this
-- version fixes its reason (corrige); when not, the report is quiet
-- (estado retenida). And a branch's run keeps the pins it adds to the
-- default branch without a retention (run_fijadas). Only adds.
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS paquetes JSONB NOT NULL DEFAULT '[]';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS avisos JSONB NOT NULL DEFAULT '[]';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS avisos_nota TEXT NOT NULL DEFAULT '';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS rompe_api BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS decision TEXT NOT NULL DEFAULT '';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS porque TEXT NOT NULL DEFAULT '';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS dependencia TEXT NOT NULL DEFAULT '';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS permitidas TEXT NOT NULL DEFAULT '';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS retenida TEXT NOT NULL DEFAULT '';
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS retencion_id BIGINT;
ALTER TABLE al_dia ADD COLUMN IF NOT EXISTS corrige BOOLEAN NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS run_fijadas (
    run_id     BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    fijadas    JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
