-- sin_reglas: the forja's plan allows no branch rules for the repository
-- at all (GitHub's free plan, private repository), so there is nothing to
-- import until it is public or the plan changes. Only adds, with a default:
-- the previous version neither reads nor writes it.
ALTER TABLE app_proteccion ADD COLUMN IF NOT EXISTS sin_reglas BOOLEAN NOT NULL DEFAULT false;
