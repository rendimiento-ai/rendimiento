-- Whether a copy's sample data was loaded (previews.seed): null, nothing was
-- to be loaded or not yet; empty, loaded; else, why not. Only adds: the
-- previous version, running beside this one for a few seconds, ignores it.
ALTER TABLE copias ADD COLUMN IF NOT EXISTS datos_nota TEXT;
