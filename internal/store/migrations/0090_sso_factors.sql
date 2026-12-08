-- A second factor for whoever signs in with a directory (encargo 113):
-- after the password, an authenticator app's code (TOTP). A row is one
-- person's app at one connection: their account there (the entry's DN),
-- who they sign in as, the step of the last code taken (a code does not
-- work twice) and the SHA-256 of their recovery codes still unused. The
-- app's key itself is kept where the connection's secret is (a Kubernetes
-- Secret, or the Caja), not here.
--
-- Only adds: the previous version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS sso_factors (
    connection_id BIGINT NOT NULL REFERENCES sso_connections (id) ON DELETE CASCADE,
    account       TEXT NOT NULL,
    login         TEXT NOT NULL,
    last_step     BIGINT NOT NULL DEFAULT 0,
    recovery      JSONB NOT NULL DEFAULT '[]',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (connection_id, account)
);
CREATE INDEX IF NOT EXISTS sso_factors_login ON sso_factors (lower(login));
