-- The fencing token of each advisory lock that guards a single owner (the
-- run queue's, encargo 70): it goes up every time the lock is taken, and
-- the owner's writes to runs and steps apply only while it is still the
-- current one. A process that lost the lock without knowing it (its
-- connection dropped during an update) can no longer change what the new
-- owner does.
--
-- Only added: the previous version neither reads nor writes it, and its
-- writes are not fenced.
CREATE TABLE IF NOT EXISTS lock_tokens (
    lock_key BIGINT PRIMARY KEY,
    token    BIGINT NOT NULL,
    taken_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
