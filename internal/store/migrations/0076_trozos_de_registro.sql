-- A step's log in chunks that are only ever added: each flush of the
-- recorder is one INSERT, where it was an UPDATE that rewrote the whole log
-- (in TOAST) every time, O(L) per flush and O(L²/chunk) per step in WAL.
-- The cap (steps' maxLog, in bytes) drops the oldest chunks whole; the
-- archiver joins them, uploads the log and deletes them.
--
-- Only added: the previous version still writes and reads steps.log, and
-- StepLog reads that column when a step has no chunks, so both work while
-- an update runs them side by side.
CREATE TABLE IF NOT EXISTS step_log_chunks (
    run_id  BIGINT NOT NULL,
    step_id TEXT NOT NULL,
    -- One sequence for every step: only its order matters.
    seq     BIGINT GENERATED ALWAYS AS IDENTITY,
    -- bytea, not text: the recorder cuts at 16 KiB, which can split a
    -- multi-byte character between two chunks.
    chunk   BYTEA NOT NULL,
    PRIMARY KEY (run_id, step_id, seq),
    FOREIGN KEY (run_id, step_id) REFERENCES steps (run_id, step_id) ON DELETE CASCADE
);
