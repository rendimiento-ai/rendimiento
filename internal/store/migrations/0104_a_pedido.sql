-- Peldaños 2 (encargo 173): pasos a pedido. steps.a_pedido marks a step
-- that never runs by itself (mode: manual, or after one); steps.pedido_por
-- is who asked for a waiting step to run now («Run now», a comment on the
-- pull request, an agent), so the run, back in the queue, runs it even
-- though its rung was not reached. runs.lista_por is who climbed the
-- branch to «Lista para integrar» with «/rendimiento lista» or an agent
-- with permission: that commit's run stands on rung 3 without an approval.
-- Only adds: the previous version never reads them.
ALTER TABLE steps ADD COLUMN IF NOT EXISTS a_pedido BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE steps ADD COLUMN IF NOT EXISTS pedido_por TEXT NOT NULL DEFAULT '';
ALTER TABLE runs ADD COLUMN IF NOT EXISTS lista_por TEXT NOT NULL DEFAULT '';
