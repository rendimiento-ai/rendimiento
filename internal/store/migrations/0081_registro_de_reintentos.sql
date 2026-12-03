-- The archived logs of a step's earlier attempts, oldest first (object keys
-- of the log archive). Retrying a failed run whose logs were already
-- archived kept log_ref pointing at the first attempt: the page and the
-- agents read that old log instead of the new one, and the new one was
-- never archived (pendiente 275). Now a retry moves log_ref here, the step
-- starts a log of its own, and the reader joins them.
--
-- Only added: the previous version never reads it, and a step it retries
-- keeps working as before.
ALTER TABLE steps ADD COLUMN IF NOT EXISTS log_previos TEXT[] NOT NULL DEFAULT '{}';

-- Steps already caught that way (archived, with a new attempt in chunks):
-- the archived log becomes their earlier attempt, so the new one is read
-- and archived.
UPDATE steps st SET log_previos = ARRAY[st.log_ref], log_ref = '', log_bytes = 0, archived_at = NULL
WHERE st.log_ref <> '' AND cardinality(st.log_previos) = 0
  AND EXISTS (SELECT 1 FROM step_log_chunks c WHERE c.run_id = st.run_id AND c.step_id = st.step_id);
