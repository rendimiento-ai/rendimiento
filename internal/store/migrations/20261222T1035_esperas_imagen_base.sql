-- Runs that wait for a base image (Ruta 204): a build's FROM names an image
-- its registry has, but not yet for the cluster's architecture. The run
-- fails saying so, and runs again by itself once the image is there. Only
-- added: the previous version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS esperas_imagen_base (
    run_id   BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    -- imagenes: [{"imagen": "maven:3.10.2-…", "arch": "arm64"}]
    imagenes JSONB NOT NULL,
    desde    TIMESTAMPTZ NOT NULL DEFAULT now()
);
