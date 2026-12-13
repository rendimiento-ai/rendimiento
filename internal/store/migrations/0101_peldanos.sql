-- Peldaños 1 (encargo 172, decision 306): a branch climbs rungs (1 Cada
-- envío, 2 En revisión, 3 Lista para integrar, 4 Principal) and each step
-- runs from one of them. runs.peldano is the rung the run reached; when the
-- branch climbs, the same run goes back to the queue at the new rung and
-- runs only the steps that waited. steps.desde is the step's rung.
-- 0 is "not known": every run before this version. Only adds: the previous
-- version never reads these columns, and a step it finds 'waiting' (a
-- status it does not know) it shows as is and never runs.
ALTER TABLE runs ADD COLUMN IF NOT EXISTS peldano SMALLINT NOT NULL DEFAULT 0;
ALTER TABLE steps ADD COLUMN IF NOT EXISTS desde SMALLINT NOT NULL DEFAULT 0;
