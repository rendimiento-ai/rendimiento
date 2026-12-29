-- Encargos about the infrastructure, of no app (the cluster's own
-- configuration), and the repository each organization keeps it in, which
-- an administrator chooses. Only adds: the previous version reads these
-- encargos as ones without an app, and never sends them.
ALTER TABLE encargos ADD COLUMN IF NOT EXISTS infra BOOLEAN NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS infra_repos (
    org_id BIGINT PRIMARY KEY REFERENCES orgs (id) ON DELETE CASCADE,
    repo TEXT NOT NULL,
    forja TEXT NOT NULL DEFAULT 'github',
    installation_id BIGINT NOT NULL, -- the GitHub installation, or the forja's connection
    default_branch TEXT NOT NULL,
    updated_by TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
