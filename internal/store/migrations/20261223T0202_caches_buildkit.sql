-- A measure or a cleaning of a BuildKit daemon's own cache (Ruta 367):
-- demonio is which one, '' for a node's folder of caches. Only added: the
-- previous version never fills it, and one it takes by mistake removes
-- nothing (it reads caches as a list, and these are not one).
ALTER TABLE ci_caches_tareas ADD COLUMN IF NOT EXISTS demonio TEXT NOT NULL DEFAULT '';
