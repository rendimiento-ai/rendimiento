-- GitOps 5/7, Renovate en el repo de configuración (encargo 161): with
-- renovate on, Renovate also covers the app's configuration repository,
-- where rendimiento writes a renovate.json that updates the third-party
-- images of the first environment's terceros.yaml. Only in mode Git (Git
-- manda): in Espejo a merged change there would not apply.
-- Only adds: a defaulted column the previous version never reads.
ALTER TABLE app_gitops ADD COLUMN IF NOT EXISTS renovate BOOLEAN NOT NULL DEFAULT false;
