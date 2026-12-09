-- Keep the base and scratch ref reachable until a retired run stops using them.
CREATE TABLE integration_retired (
    run_id BIGINT PRIMARY KEY REFERENCES runs(id) ON DELETE CASCADE,
    base_sha TEXT NOT NULL
);
