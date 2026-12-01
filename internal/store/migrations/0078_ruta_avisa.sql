-- The to-dos an agent says it is doing in its cargo (cargo_tomar's
-- entradas, or the ones the encargo it took names), so another agent
-- that goes for one is told who has it (Ruta 267).
--
-- Only added: the previous version neither reads nor writes them.
CREATE TABLE IF NOT EXISTS cargo_entradas (
    cargo_id BIGINT NOT NULL REFERENCES cargos(id) ON DELETE CASCADE,
    entry_id BIGINT NOT NULL REFERENCES ruta_entries(id) ON DELETE CASCADE,
    PRIMARY KEY (cargo_id, entry_id)
);
CREATE INDEX IF NOT EXISTS cargo_entradas_entry ON cargo_entradas (entry_id);

-- A cargo's last call, to tell a cargo in use from one nobody handed over.
CREATE INDEX IF NOT EXISTS agent_actions_cargo ON agent_actions (cargo_id, at DESC);

-- A person said a to-do whose branch was merged is still open («Sigue
-- abierto»): it leaves «¿Ya quedaron?» until another of its branches is
-- merged after that.
ALTER TABLE ruta_entries ADD COLUMN IF NOT EXISTS sigue_abierto TIMESTAMPTZ;
