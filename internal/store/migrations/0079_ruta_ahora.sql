-- «Ahora» (Ruta 267): each agent key's last call, read for every key the
-- Ruta's front page shows.
--
-- Only added: the previous version does not read it.
CREATE INDEX IF NOT EXISTS agent_actions_key ON agent_actions (key_id, at DESC);
