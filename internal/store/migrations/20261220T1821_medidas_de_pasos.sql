-- Encargo 189: what each test and task used (CPU, memory, time), one row per
-- execution, read from the metrics store once it ended. Only shown: nothing
-- a step asks for changes with it.
CREATE TABLE IF NOT EXISTS medidas_de_pasos (
    id             BIGSERIAL PRIMARY KEY,
    app_id         BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    run_id         BIGINT REFERENCES runs(id) ON DELETE SET NULL,
    step_id        TEXT NOT NULL,
    arch           TEXT NOT NULL DEFAULT '',
    nodo           TEXT NOT NULL DEFAULT '',
    tipo_nodo      TEXT NOT NULL DEFAULT '',
    nodo_cpu       BIGINT NOT NULL DEFAULT 0,  -- milli-cores the node can give
    nodo_memoria   BIGINT NOT NULL DEFAULT 0,  -- bytes
    cpu_tipica     BIGINT NOT NULL,            -- milli-cores, the median
    cpu_alta       BIGINT NOT NULL,            -- the 95th percentile
    memoria        BIGINT NOT NULL,            -- bytes, the most it had
    espera_cpu     DOUBLE PRECISION NOT NULL DEFAULT 0, -- share of its time short of CPU
    tope_cpu       BOOLEAN NOT NULL DEFAULT false,
    tope_memoria   BOOLEAN NOT NULL DEFAULT false,
    pidio_cpu      BIGINT NOT NULL DEFAULT 0,
    pidio_memoria  BIGINT NOT NULL DEFAULT 0,
    limite_cpu     BIGINT NOT NULL DEFAULT 0,  -- 0: none
    limite_memoria BIGINT NOT NULL DEFAULT 0,
    acabo          TEXT NOT NULL,              -- bien, falla, sin-memoria, sin-tiempo
    dura_ms        BIGINT NOT NULL,
    cuando         TIMESTAMPTZ NOT NULL        -- when its command ended
);
CREATE INDEX IF NOT EXISTS medidas_de_pasos_paso ON medidas_de_pasos (app_id, step_id, arch, cuando DESC);
CREATE INDEX IF NOT EXISTS medidas_de_pasos_run ON medidas_de_pasos (run_id);
