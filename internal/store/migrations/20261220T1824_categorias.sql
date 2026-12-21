-- Categories (Ruta 277): the main theme of an encargo or a Ruta entry, one
-- of store.Categorias ('' for none yet). Free tags stay as they are.
-- Only adds: the previous version, running beside this one for a few
-- seconds, reads none of these columns.
ALTER TABLE encargos ADD COLUMN IF NOT EXISTS categoria TEXT NOT NULL DEFAULT '';
ALTER TABLE ruta_entries ADD COLUMN IF NOT EXISTS categoria TEXT NOT NULL DEFAULT '';
ALTER TABLE ruta_history ADD COLUMN IF NOT EXISTS categoria TEXT NOT NULL DEFAULT '';

-- The entries already there take the category of their first tag that
-- names one (store.etiquetasCategoria: the same pairs, kept alike by
-- TestEtiquetasDeLaMigracion). The ones with none stay without one.
WITH etiqueta (tag, categoria) AS (VALUES
    ('seguridad', 'seguridad'),
    ('vulnerabilidad', 'seguridad'),
    ('vulnerabilidades', 'seguridad'),
    ('secretos', 'seguridad'),
    ('osv', 'seguridad'),
    ('permisos', 'seguridad'),
    ('sso', 'seguridad'),
    ('openbao', 'seguridad'),
    ('llaves', 'seguridad'),
    ('interfaz', 'interfaz'),
    ('diseño', 'interfaz'),
    ('cotija', 'interfaz'),
    ('accesibilidad', 'interfaz'),
    ('pantallas', 'interfaz'),
    ('móvil', 'interfaz'),
    ('usabilidad', 'interfaz'),
    ('falla-conocida', 'confiabilidad'),
    ('falla-posible', 'confiabilidad'),
    ('correctitud', 'confiabilidad'),
    ('respaldos', 'confiabilidad'),
    ('recuperacion', 'confiabilidad'),
    ('recuperación', 'confiabilidad'),
    ('a-ratos', 'confiabilidad'),
    ('inestable', 'confiabilidad'),
    ('velocidad', 'velocidad'),
    ('desempeño', 'velocidad'),
    ('capacidad', 'velocidad'),
    ('disco', 'velocidad'),
    ('cachés', 'velocidad'),
    ('caché', 'velocidad'),
    ('carga', 'velocidad'),
    ('k3s', 'infraestructura'),
    ('entorno', 'infraestructura'),
    ('clúster', 'infraestructura'),
    ('dns', 'infraestructura'),
    ('nodos', 'infraestructura'),
    ('certificados', 'infraestructura'),
    ('imágenes', 'infraestructura'),
    ('espejos', 'infraestructura'),
    ('longhorn', 'infraestructura'),
    ('ci', 'integracion'),
    ('pruebas', 'integracion'),
    ('integración', 'integracion'),
    ('cola-de-integracion', 'integracion'),
    ('gitops', 'integracion'),
    ('ramas', 'integracion'),
    ('renovate', 'integracion'),
    ('en-seco', 'integracion'),
    ('fusion-automatica', 'integracion'),
    ('ia', 'agentes'),
    ('agentes', 'agentes'),
    ('mcp', 'agentes'),
    ('platica', 'agentes'),
    ('libro', 'libro'),
    ('documentación', 'libro'),
    ('docs', 'libro')
), primera AS (
    SELECT DISTINCT ON (r.id) r.id, et.categoria
    FROM ruta_entries r
    CROSS JOIN LATERAL unnest(r.tags) WITH ORDINALITY AS t(tag, n)
    JOIN etiqueta et ON et.tag = lower(t.tag)
    WHERE r.categoria = ''
    ORDER BY r.id, t.n
)
UPDATE ruta_entries r SET categoria = primera.categoria FROM primera WHERE r.id = primera.id;

CREATE INDEX IF NOT EXISTS encargos_categoria ON encargos (org_id, categoria);
CREATE INDEX IF NOT EXISTS ruta_entries_categoria ON ruta_entries (org_id, categoria);
