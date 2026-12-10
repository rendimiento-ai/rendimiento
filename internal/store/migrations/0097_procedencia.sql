-- Provenance (encargo 117): each signature the platform put on an image it
-- built or released, with the provenance it carries (or why it could not
-- sign), and what the cluster's admission found neither signed nor
-- released. Only adds.

CREATE TABLE IF NOT EXISTS imagen_firmas (
    id          BIGSERIAL PRIMARY KEY,
    app_id      BIGINT NOT NULL,
    run_id      BIGINT,
    release_id  BIGINT REFERENCES releases(id) ON DELETE CASCADE,
    servicio    TEXT NOT NULL DEFAULT '',
    imagen      TEXT NOT NULL,
    constancia  JSONB NOT NULL DEFAULT '{}',
    error       TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS imagen_firmas_release ON imagen_firmas (release_id) WHERE release_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS imagen_firmas_run ON imagen_firmas (run_id);

CREATE TABLE IF NOT EXISTS admision_avisos (
    id         BIGSERIAL PRIMARY KEY,
    namespace  TEXT NOT NULL,
    objeto     TEXT NOT NULL DEFAULT '',
    imagen     TEXT NOT NULL,
    motivo     TEXT NOT NULL,
    rechazada  BOOLEAN NOT NULL DEFAULT false,
    veces      INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (namespace, imagen, rechazada)
);
CREATE INDEX IF NOT EXISTS admision_avisos_last ON admision_avisos (last_at DESC);
