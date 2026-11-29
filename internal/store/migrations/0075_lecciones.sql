-- Lo aprendido: lessons a
-- part of rendimiento learned from what happened, or a person taught it,
-- each «when this, do that», and every time one was used. Only added: the
-- previous version neither reads nor writes them.
CREATE TABLE IF NOT EXISTS lecciones (
    id            BIGSERIAL PRIMARY KEY,
    org_id        BIGINT NOT NULL REFERENCES orgs(id) ON DELETE CASCADE,
    -- parte: construir, desplegar, pruebas, infraestructura, problemas, agentes.
    parte         TEXT NOT NULL,
    -- app: the app it is about ('' for every app).
    app           TEXT NOT NULL DEFAULT '',
    cuando        TEXT NOT NULL,
    hace          TEXT NOT NULL,
    -- accion: avisar, esperar, recomendar, no-hacerlo.
    accion        TEXT NOT NULL DEFAULT 'recomendar',
    -- estado: por-confirmar (only proposed: it warns, never acts),
    -- confirmada, pausada, descartada.
    estado        TEXT NOT NULL DEFAULT 'por-confirmar',
    -- origen: persona, ejecucion, version, diagnostico, agente; origen_ref
    -- what it came from ("1976", "goconcalma#89").
    origen        TEXT NOT NULL DEFAULT 'persona',
    origen_ref    TEXT NOT NULL DEFAULT '',
    autor         TEXT NOT NULL,
    autor_tipo    TEXT NOT NULL DEFAULT 'persona',
    confirmada_por TEXT NOT NULL DEFAULT '',
    confirmada_at TIMESTAMPTZ,
    creada        TIMESTAMPTZ NOT NULL DEFAULT now(),
    actualizada   TIMESTAMPTZ NOT NULL DEFAULT now(),
    actualizada_por TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS lecciones_org ON lecciones (org_id, parte, estado);

-- Each time a lesson was used: where (a run, a problem, a release) and by
-- which part or agent. «It avoided it N times» counts these.
CREATE TABLE IF NOT EXISTS lecciones_usos (
    id         BIGSERIAL PRIMARY KEY,
    leccion_id BIGINT NOT NULL REFERENCES lecciones(id) ON DELETE CASCADE,
    donde      TEXT NOT NULL DEFAULT '',
    quien      TEXT NOT NULL DEFAULT '',
    at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS lecciones_usos_leccion ON lecciones_usos (leccion_id, at DESC);
