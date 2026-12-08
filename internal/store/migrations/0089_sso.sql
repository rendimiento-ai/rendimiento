-- Signing in without a forja (encargo 113): an organization connects an
-- OpenID Connect provider or a directory (LDAP) of its own. A connection
-- is a row of sso_connections; what is not secret (the issuer, the client
-- id, the directory's address and filters) is in config, and which of the
-- provider's groups give which role in the organization in group_roles.
-- The client's secret and the directory's service password are kept where
-- the forjas' are (a Kubernetes Secret, or the Caja), not here.
--
-- People sign in as the person their account is linked to (a row of
-- forge_identities with forja 'oidc' or 'ldap', base_url the connection's
-- key), or, linked to no one, as username@domain. domain is unique, so two
-- connections never make the same name.
--
-- Only adds: the previous version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS sso_connections (
    id          BIGSERIAL PRIMARY KEY,
    org_id      BIGINT NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('oidc', 'ldap')),
    name        TEXT NOT NULL,                    -- on the button: «Sign in with Keycloak»
    domain      TEXT NOT NULL,                    -- the part after the @ of its logins
    config      JSONB NOT NULL DEFAULT '{}',
    group_roles JSONB NOT NULL DEFAULT '[]',      -- [{"group": "plataforma", "role": "admin"}]
    added_by    TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS sso_connections_domain ON sso_connections (lower(domain));
CREATE INDEX IF NOT EXISTS sso_connections_org ON sso_connections (org_id);
