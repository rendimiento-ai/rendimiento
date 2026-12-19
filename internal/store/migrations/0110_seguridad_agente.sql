-- Seguridad 5 (encargo 170): the platform's security agent.
-- app_inventario is what each app runs, read from its default branch's
-- newest review: its dependencies' versions and its runtimes (java 10).
-- seguridad_avisos are the advisories the agent found on them (from OSV or
-- its mirror) or an agent suggested through the MCP (seguridad_sugerir),
-- one row per advisory and package in an organization; seguridad_apps are
-- the apps each one affects, with the encargo that fixes it and its state
-- (afectada, arreglando, lista, integrando, desplegada, fallo, con_otro).
-- Only adds.
CREATE TABLE IF NOT EXISTS app_inventario (
    app_id   BIGINT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
    run_id   BIGINT,
    sha      TEXT NOT NULL DEFAULT '',
    deps     JSONB NOT NULL DEFAULT '[]',
    leido_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS seguridad_avisos (
    id           BIGSERIAL PRIMARY KEY,
    org_id       BIGINT NOT NULL,
    aviso        TEXT NOT NULL,
    alias        TEXT[] NOT NULL DEFAULT '{}',
    ecosistema   TEXT NOT NULL,
    paquete      TEXT NOT NULL,
    rango        TEXT NOT NULL DEFAULT '',
    gravedad     TEXT NOT NULL DEFAULT 'media',
    resumen      TEXT NOT NULL DEFAULT '',
    arreglo      TEXT NOT NULL DEFAULT '',
    fuente       TEXT NOT NULL DEFAULT 'osv',
    sugerido_por TEXT NOT NULL DEFAULT '',
    razon        TEXT NOT NULL DEFAULT '',
    urgencia     TEXT NOT NULL DEFAULT '',
    estado       TEXT NOT NULL DEFAULT 'abierto',
    mandado_por  TEXT NOT NULL DEFAULT '',
    mandado_at   TIMESTAMPTZ,
    desplegado_por TEXT NOT NULL DEFAULT '',
    desplegado_at  TIMESTAMPTZ,
    costo_micros BIGINT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (org_id, aviso, ecosistema, paquete)
);
CREATE INDEX IF NOT EXISTS seguridad_avisos_abiertos ON seguridad_avisos (org_id, estado);

CREATE TABLE IF NOT EXISTS seguridad_apps (
    aviso_id     BIGINT NOT NULL REFERENCES seguridad_avisos(id) ON DELETE CASCADE,
    app_id       BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    version      TEXT NOT NULL DEFAULT '',
    archivo      TEXT NOT NULL DEFAULT '',
    retencion_id BIGINT,
    estado       TEXT NOT NULL DEFAULT 'afectada',
    encargo_id   BIGINT,
    intentos     INT NOT NULL DEFAULT 0,
    run_id       BIGINT,
    nota         TEXT NOT NULL DEFAULT '',
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (aviso_id, app_id)
);
CREATE INDEX IF NOT EXISTS seguridad_apps_encargo ON seguridad_apps (encargo_id);
