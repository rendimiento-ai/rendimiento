-- Permissions by rules (encargo 125): finer or wider than each agent's
-- modes (0069), for people's keys and for agents, with the why. A rule
-- says who (every subject, the platform's agents, every MCP key, one
-- subject, the keys of one person, or of one group of the sign-in
-- provider), which actions (empty: all; «lecturas» and «efectos» are every
-- read and every action with effect), on what (apps and branch patterns;
-- empty: any), when (an open cargo, the branch of its own encargo, days
-- and hours in a time zone) and its effect: permitir, pedir (to one or two
-- people) or negar. The first rule that matches decides, by orden then id;
-- when none does, each agent's modes decide as before, so an update
-- changes nothing until somebody writes a rule.
--
-- A request a rule sent to two people keeps each person's yes in
-- agente_permiso_sies until the second one makes the grant. persona_grupos
-- keeps the groups a person had at their last sign-in through a
-- connection, for rules about a group.
--
-- Only adds: the previous version neither reads nor writes any of it, and
-- the new columns have defaults it never needs to fill.
CREATE TABLE IF NOT EXISTS permiso_reglas (
    id          BIGSERIAL PRIMARY KEY,
    org_id      BIGINT NOT NULL,
    orden       INT NOT NULL DEFAULT 100,
    nombre      TEXT NOT NULL,
    porque      TEXT NOT NULL DEFAULT '',
    quien_tipo  TEXT NOT NULL CHECK (quien_tipo IN ('todos', 'agentes', 'llaves', 'sujeto', 'persona', 'grupo')),
    quien       TEXT NOT NULL DEFAULT '',
    acciones    TEXT[] NOT NULL DEFAULT '{}',
    apps        TEXT[] NOT NULL DEFAULT '{}',
    ramas       TEXT[] NOT NULL DEFAULT '{}',
    cargo       BOOLEAN NOT NULL DEFAULT false,
    rama_propia BOOLEAN NOT NULL DEFAULT false,
    dias        INT[] NOT NULL DEFAULT '{}',
    hora_desde  INT NOT NULL DEFAULT -1,
    hora_hasta  INT NOT NULL DEFAULT -1,
    zona        TEXT NOT NULL DEFAULT '',
    efecto      TEXT NOT NULL CHECK (efecto IN ('permitir', 'pedir', 'negar')),
    personas    INT NOT NULL DEFAULT 1 CHECK (personas IN (1, 2)),
    activa      BOOLEAN NOT NULL DEFAULT true,
    created_by  TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by  TEXT NOT NULL DEFAULT '',
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS permiso_reglas_org ON permiso_reglas (org_id, orden, id);

ALTER TABLE agente_permiso_pedidos ADD COLUMN IF NOT EXISTS personas INT NOT NULL DEFAULT 1;
ALTER TABLE agente_permiso_pedidos ADD COLUMN IF NOT EXISTS regla TEXT NOT NULL DEFAULT '';

CREATE TABLE IF NOT EXISTS agente_permiso_sies (
    pedido_id BIGINT NOT NULL,
    login     TEXT NOT NULL,
    answer    TEXT NOT NULL,
    at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (pedido_id, login)
);

CREATE TABLE IF NOT EXISTS persona_grupos (
    org_id     BIGINT NOT NULL,
    login      TEXT NOT NULL,
    grupos     TEXT[] NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (org_id, login)
);
