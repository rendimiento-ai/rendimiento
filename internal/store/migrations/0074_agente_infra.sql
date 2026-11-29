-- The infrastructure agent (Ruta 203): what it saw on its last looks, open
-- until it goes, and what it did (by itself, or with whose yes). Its mode
-- lives in platform_settings ('agente-infra'). Only added: the previous
-- version neither reads nor writes them.
CREATE TABLE IF NOT EXISTS infra_hallazgos (
    id        BIGSERIAL PRIMARY KEY,
    -- clave is what it is about (tipo/nodo, or tipo/namespace/pod): one open
    -- finding per clave, its datos updated on each look.
    clave     TEXT NOT NULL,
    tipo      TEXT NOT NULL,
    nodo      TEXT NOT NULL DEFAULT '',
    datos     JSONB NOT NULL DEFAULT '{}',
    accion    TEXT NOT NULL DEFAULT '',
    objetivo  TEXT NOT NULL DEFAULT '',
    segura    BOOLEAN NOT NULL DEFAULT false,
    primera   TIMESTAMPTZ NOT NULL DEFAULT now(),
    ultima    TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- «No ahora»: its action is not offered until then.
    no_ahora_hasta TIMESTAMPTZ,
    no_ahora_por   TEXT NOT NULL DEFAULT '',
    cerrado   TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS infra_hallazgos_abierto ON infra_hallazgos (clave) WHERE cerrado IS NULL;

CREATE TABLE IF NOT EXISTS infra_hechos (
    id        BIGSERIAL PRIMARY KEY,
    at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    hallazgo_id BIGINT,
    tipo      TEXT NOT NULL,
    nodo      TEXT NOT NULL DEFAULT '',
    accion    TEXT NOT NULL,
    objetivo  TEXT NOT NULL DEFAULT '',
    datos     JSONB NOT NULL DEFAULT '{}',
    -- por: who said yes ('' when it did it by itself, in «fix what is safe»).
    por       TEXT NOT NULL DEFAULT '',
    ok        BOOLEAN NOT NULL DEFAULT true,
    error     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS infra_hechos_at ON infra_hechos (at DESC);
