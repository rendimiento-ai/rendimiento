-- GitOps 3/7, Git manda (encargo 159): in mode 'git' the configuration
-- repository decides what runs. rendimiento reads it on each push to it and
-- every few minutes, and makes what runs match: a version copied from one
-- environment's folder to another's is a promotion, an older number in
-- production is a rollback, a change to base/rendimiento.yaml is a new
-- version with the same images. And whatever rendimiento changes is written
-- there first.
-- sync_commit: the last commit read; sync_error: why it could not be read
-- or applied (an invalid file, for one: it is reported and ignored);
-- sync_at: when.
-- Only adds: the mode list gains a value the previous version never writes
-- (it treats an app in 'git' as if nothing were written, since its On()
-- knows only 'espejo'), and three defaulted columns it never reads.
ALTER TABLE app_gitops DROP CONSTRAINT IF EXISTS app_gitops_mode_check;
ALTER TABLE app_gitops ADD CONSTRAINT app_gitops_mode_check
    CHECK (mode IN ('apagado', 'espejo', 'git'));
ALTER TABLE app_gitops ADD COLUMN IF NOT EXISTS sync_commit TEXT NOT NULL DEFAULT '';
ALTER TABLE app_gitops ADD COLUMN IF NOT EXISTS sync_error  TEXT NOT NULL DEFAULT '';
ALTER TABLE app_gitops ADD COLUMN IF NOT EXISTS sync_at     TIMESTAMPTZ;
