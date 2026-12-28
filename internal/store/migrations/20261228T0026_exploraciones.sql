-- Exploratory tests of a pull request's copy (Ruta 294 and 400): an agent
-- uses the copy as a person would, with a goal, a time and a spending cap a
-- person gave, and says what it found. Only adds: the previous version,
-- running beside this one for a few seconds, does not read it.
CREATE TABLE IF NOT EXISTS exploraciones (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    pull INTEGER NOT NULL,
    run_id BIGINT NOT NULL DEFAULT 0,
    sha TEXT NOT NULL DEFAULT '',
    objetivo TEXT NOT NULL,
    minutos INTEGER NOT NULL,
    tope_micros BIGINT NOT NULL,
    gasto_micros BIGINT NOT NULL DEFAULT 0,
    idioma TEXT NOT NULL DEFAULT 'es',
    estado TEXT NOT NULL DEFAULT 'cola', -- cola | explorando | terminada | fallo
    fin TEXT NOT NULL DEFAULT '',        -- why it ended: completa | tiempo | tope | persona | copia
    nota TEXT NOT NULL DEFAULT '',       -- why it failed
    funciono JSONB NOT NULL DEFAULT '[]',
    falto JSONB NOT NULL DEFAULT '[]',
    detener BOOLEAN NOT NULL DEFAULT false,
    vista BOOLEAN NOT NULL DEFAULT false, -- who asked for it saw how it ended
    pedida_por TEXT NOT NULL,
    creada TIMESTAMPTZ NOT NULL DEFAULT now(),
    empezo TIMESTAMPTZ,
    termino TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS exploraciones_copia ON exploraciones (app_id, pull, id DESC);
-- One at a time on a copy: two would step on each other's data.
CREATE UNIQUE INDEX IF NOT EXISTS exploraciones_viva ON exploraciones (app_id, pull) WHERE estado IN ('cola', 'explorando');

CREATE TABLE IF NOT EXISTS exploracion_pasos (
    id BIGSERIAL PRIMARY KEY,
    exploracion_id BIGINT NOT NULL REFERENCES exploraciones (id) ON DELETE CASCADE,
    at TIMESTAMPTZ NOT NULL DEFAULT now(),
    tipo TEXT NOT NULL, -- the action, for its icon
    texto TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS exploracion_pasos_de ON exploracion_pasos (exploracion_id, id);

CREATE TABLE IF NOT EXISTS exploracion_hallazgos (
    id BIGSERIAL PRIMARY KEY,
    exploracion_id BIGINT NOT NULL REFERENCES exploraciones (id) ON DELETE CASCADE,
    at TIMESTAMPTZ NOT NULL DEFAULT now(),
    gravedad TEXT NOT NULL, -- grave | molesto | confirmar
    clase TEXT NOT NULL,    -- its card: cuentas | olvido | lento | roto | confuso | colado
    titulo TEXT NOT NULL,
    que TEXT NOT NULL,
    pasos JSONB NOT NULL DEFAULT '[]',
    veces INTEGER NOT NULL DEFAULT 1,
    ruta TEXT NOT NULL DEFAULT '',
    aparato TEXT NOT NULL DEFAULT '',
    jpg BYTEA,
    no_es BOOLEAN NOT NULL DEFAULT false, -- a person said it is no problem
    encargo_id BIGINT,
    por TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS exploracion_hallazgos_de ON exploracion_hallazgos (exploracion_id, id);
