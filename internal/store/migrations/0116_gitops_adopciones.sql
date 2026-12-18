-- GitOps 6/7, lo que corre ahí (encargo 162): what runs where an app
-- deploys and no file describes can be adopted, one object at a time, by a
-- pull request that adds it to the app's rendimiento.yaml. This keeps the
-- pull requests opened, so the page shows «adopting» and a second click
-- does not open another one, until the object is rendimiento's.
-- ambiente: the environment it was found in ('' for this computer's
-- containers of no project); tipo and nombre: the object (CronJob,
-- Deployment, Container); entrada: the name of the entry it added.
-- Only adds a table the previous version never reads.
CREATE TABLE IF NOT EXISTS gitops_adopciones (
    id BIGSERIAL PRIMARY KEY,
    app_id BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    ambiente TEXT NOT NULL DEFAULT '',
    tipo TEXT NOT NULL,
    nombre TEXT NOT NULL,
    entrada TEXT NOT NULL DEFAULT '',
    solicitud_numero INT NOT NULL DEFAULT 0,
    solicitud_url TEXT NOT NULL DEFAULT '',
    por TEXT NOT NULL DEFAULT '',
    creada TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (app_id, ambiente, tipo, nombre)
);
