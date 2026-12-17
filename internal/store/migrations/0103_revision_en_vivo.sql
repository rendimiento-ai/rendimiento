-- Seguridad 3 (encargo 168): the security review of a branch's running
-- copy, as an attacker sees it, kept with what the run checked on that
-- copy (run_dry_copies.seguridad), and whether that review alone keeps the
-- branch from merging by itself (por_seguridad: a pass on its findings then
-- lets it merge). Only adds.
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS seguridad JSONB;
ALTER TABLE run_dry_copies ADD COLUMN IF NOT EXISTS por_seguridad BOOLEAN NOT NULL DEFAULT false;
