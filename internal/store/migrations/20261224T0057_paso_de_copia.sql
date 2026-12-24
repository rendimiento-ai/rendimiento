-- What a pull request's copy is doing now (loading its data, being tested,
-- measured...), and since when: null, nothing. Only adds: the previous
-- version, running beside this one for a few seconds, ignores it.
ALTER TABLE copias ADD COLUMN IF NOT EXISTS paso TEXT;
ALTER TABLE copias ADD COLUMN IF NOT EXISTS paso_at TIMESTAMPTZ;
