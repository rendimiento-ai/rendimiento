-- What AI may see each app (encargo 120): an app whose data does not
-- leave (only agents with a local model read it), whether an agent key's
-- model is internal (local) or external, and the model each of the
-- platform's agents uses. Only adds; keys made before count as external.
ALTER TABLE apps ADD COLUMN IF NOT EXISTS solo_local BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE agent_keys ADD COLUMN IF NOT EXISTS modelo TEXT NOT NULL DEFAULT 'externo';
ALTER TABLE ai_settings ADD COLUMN IF NOT EXISTS agentes JSONB NOT NULL DEFAULT '{}';
