-- Actualizar sin internet (encargo 122, decisión 271): the packages of a
-- version imported by hand. importaciones has one row per package, uploaded
-- from the Environment page (origen 'subida') or put in the folder
-- IMPORTAR_DIR (origen 'carpeta', once for each name, size and time). Its
-- state is pendiente, importando, lista (checked and loaded into the
-- cluster's registry: offered to update) or fallo with its error.
-- importar_partes hold the one upload, in pieces small enough for the
-- ingress, until it is read; then they are deleted. Only adds.
CREATE TABLE IF NOT EXISTS importaciones (
    id             BIGSERIAL PRIMARY KEY,
    origen         TEXT NOT NULL,
    archivo        TEXT NOT NULL DEFAULT '',
    tam            BIGINT NOT NULL DEFAULT 0,
    modificado     TIMESTAMPTZ,
    por            TEXT NOT NULL DEFAULT '',
    estado         TEXT NOT NULL DEFAULT 'pendiente',
    error          TEXT NOT NULL DEFAULT '',
    imagen         TEXT NOT NULL DEFAULT '',
    version        TEXT NOT NULL DEFAULT '',
    resumen        JSONB,
    creada_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    hecha_at       TIMESTAMPTZ,
    actualizada_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS importaciones_carpeta ON importaciones (archivo, tam, modificado) WHERE origen = 'carpeta';
CREATE INDEX IF NOT EXISTS importaciones_estado ON importaciones (estado, creada_at);

CREATE TABLE IF NOT EXISTS importar_partes (
    n     INT PRIMARY KEY,
    datos BYTEA NOT NULL
);
