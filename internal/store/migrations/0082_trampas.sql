-- Honeytokens (decision 276): strings an agent only sees once it is out of
-- its scope. Each one is an organization's; the platform's own (the default
-- organization) are seeded in shared places, such as a Secret of the
-- sandboxes' namespace that no sandbox may read. Every call to a model goes
-- through the AI gateway, which cuts it when the conversation holds one; a
-- decoy agent key that is presented to /mcp is caught the same way.
--
-- Only added: the previous version neither reads nor writes them.
CREATE TABLE IF NOT EXISTS trampas (
    id        BIGSERIAL PRIMARY KEY,
    org_id    BIGINT NOT NULL REFERENCES orgs(id),
    valor     TEXT NOT NULL UNIQUE,
    tipo      TEXT NOT NULL DEFAULT 'texto', -- texto, or llave (a decoy agent key)
    lugar     TEXT NOT NULL DEFAULT '',      -- where it is seeded, for people
    creada    TIMESTAMPTZ NOT NULL DEFAULT now(),
    retirada  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS trampas_activas ON trampas (org_id) WHERE retirada IS NULL;

-- Each time one was seen: by which agent or source, what it was doing, and
-- whether it was the Environment page's own test.
CREATE TABLE IF NOT EXISTS trampa_disparos (
    id        BIGSERIAL PRIMARY KEY,
    org_id    BIGINT NOT NULL REFERENCES orgs(id),
    trampa_id BIGINT NOT NULL REFERENCES trampas(id),
    fuente    TEXT NOT NULL DEFAULT '',
    detalle   TEXT NOT NULL DEFAULT '',
    prueba    BOOLEAN NOT NULL DEFAULT false,
    at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS trampa_disparos_org ON trampa_disparos (org_id, at DESC);

-- The last look at whether the seeded ones are where they should be.
CREATE TABLE IF NOT EXISTS trampa_revisiones (
    org_id     BIGINT PRIMARY KEY REFERENCES orgs(id),
    at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    en_su_lugar BOOLEAN NOT NULL,
    detalle    TEXT NOT NULL DEFAULT ''
);
