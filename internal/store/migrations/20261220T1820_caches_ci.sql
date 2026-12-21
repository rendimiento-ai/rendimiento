-- The CI caches on the nodes' disks (Ruta 358): what each node's folder and
-- each BuildKit daemon held at the last measure, and the cleanings, asked by
-- a person or by the maintenance. The maintenance's setting lives in
-- platform_settings ('caches-ci'). Only added: the previous version neither
-- reads nor writes them.
CREATE TABLE IF NOT EXISTS ci_caches_medidas (
    -- clave: nodo/<node>, or buildkit/<daemon>.
    clave      TEXT PRIMARY KEY,
    nodo       TEXT NOT NULL DEFAULT '',
    datos      JSONB NOT NULL DEFAULT '{}',
    medida_at  TIMESTAMPTZ,
    -- intento_at: the last try, good or not; error: why it was not.
    intento_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    error      TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS ci_caches_tareas (
    id          BIGSERIAL PRIMARY KEY,
    nodo        TEXT NOT NULL,
    que         TEXT NOT NULL, -- medir, limpiar
    sola        BOOLEAN NOT NULL DEFAULT false, -- the maintenance asked, not a person
    por         TEXT NOT NULL DEFAULT '',
    caches      JSONB NOT NULL DEFAULT '[]',
    meta_bytes  BIGINT NOT NULL DEFAULT 0,
    estado      TEXT NOT NULL DEFAULT 'pedida', -- pedida, en-curso, hecha, fallo, interrumpida
    resultado   JSONB,
    error       TEXT NOT NULL DEFAULT '',
    pedida_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    terminada_at TIMESTAMPTZ
);
-- One at a time on each node.
CREATE UNIQUE INDEX IF NOT EXISTS ci_caches_tareas_abierta ON ci_caches_tareas (nodo) WHERE estado IN ('pedida', 'en-curso');
