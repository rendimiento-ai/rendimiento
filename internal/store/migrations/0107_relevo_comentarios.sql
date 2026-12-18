-- Comments that are always answered (encargo 177). A person's comment on
-- an agent's work waits for that agent: right away when its key is not
-- in use (no call in the last relevo_activa_min minutes and no open
-- cargo), or for relevo_plazo_min minutes when it is. Then rendimiento
-- opens an encargo for the coding agent to answer it: relevo_encargo_id
-- is that encargo and relevo_at when it was opened. relevo_comentarios
-- turns the hand-off off for an organization. Only adds.
ALTER TABLE comentarios ADD COLUMN IF NOT EXISTS relevo_encargo_id BIGINT REFERENCES encargos(id);
ALTER TABLE comentarios ADD COLUMN IF NOT EXISTS relevo_at TIMESTAMPTZ;

ALTER TABLE ai_settings ADD COLUMN IF NOT EXISTS relevo_comentarios BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE ai_settings ADD COLUMN IF NOT EXISTS relevo_activa_min INT NOT NULL DEFAULT 30;
ALTER TABLE ai_settings ADD COLUMN IF NOT EXISTS relevo_plazo_min INT NOT NULL DEFAULT 15;

-- The comments nobody answered before this release are not handed off all
-- at once: they are marked as seen by the hand-off (relevo_at, without an
-- encargo) and stay where they were, in ruta_inicio.
UPDATE comentarios SET relevo_at = now() WHERE NOT by_agent AND answered_at IS NULL AND relevo_at IS NULL;
