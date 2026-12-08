-- Forgejo or Gitea of one's own (encargo 112): a connection is a row of
-- forgejo_connections, one per address, with its OAuth2 application's
-- client id. The application's secret, the webhooks' secret and the tokens
-- rendimiento acts with are kept where GitLab's are (a Kubernetes Secret,
-- or the Caja), not here. Its apps say apps.forja = 'forgejo', and the
-- accounts people link are rows of forge_identities (0060). Only adds: the
-- previous version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS forgejo_connections (
    id         BIGSERIAL PRIMARY KEY,
    base_url   TEXT NOT NULL,            -- https://git.example.lan
    client_id  TEXT NOT NULL,            -- the OAuth2 application's client id (public)
    username   TEXT NOT NULL DEFAULT '', -- the account rendimiento acts as, once authorized
    added_by   TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS forgejo_connections_base_url ON forgejo_connections (lower(base_url));
