-- Seguridad 4 (encargo 169): the mirror of OSV at home, for the mode
-- «nothing external». osv_volcados has one row per ecosystem: the dump in
-- use (fecha is its date, the newest change of an advisory in it) and the
-- state of the last upload (pendiente, cargando, listo or fallo with its
-- error; a failed upload keeps the previous dump in use). osv_avisos are
-- the advisories, one row per package and advisory, as the mirror answers
-- them. osv_partes hold an upload, in pieces small enough for the ingress,
-- until it is read; then they are deleted. Only adds.
CREATE TABLE IF NOT EXISTS osv_volcados (
    ecosistema     TEXT PRIMARY KEY,
    fecha          TIMESTAMPTZ,
    cargado_at     TIMESTAMPTZ,
    por            TEXT NOT NULL DEFAULT '',
    avisos         INT NOT NULL DEFAULT 0,
    estado         TEXT NOT NULL DEFAULT 'listo',
    error          TEXT NOT NULL DEFAULT '',
    subido_por     TEXT NOT NULL DEFAULT '',
    actualizado_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS osv_avisos (
    ecosistema TEXT NOT NULL,
    paquete    TEXT NOT NULL,
    id         TEXT NOT NULL,
    registro   JSONB NOT NULL,
    PRIMARY KEY (ecosistema, paquete, id)
);
CREATE INDEX IF NOT EXISTS osv_avisos_id ON osv_avisos (id);

CREATE TABLE IF NOT EXISTS osv_partes (
    ecosistema TEXT NOT NULL,
    n          INT NOT NULL,
    datos      BYTEA NOT NULL,
    PRIMARY KEY (ecosistema, n)
);
