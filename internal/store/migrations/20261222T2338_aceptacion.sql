-- How the person will know an encargo is done (Ruta 294, decision 370): its
-- phrases, and what the app's own tests said of each in the copy of the
-- encargo's branch. Only adds: the previous version, running beside this one
-- for a few seconds, reads neither table.
--
-- A phrase keeps its number for good, since the tests name it («[encargo
-- 212.1]»): one that changes gets a new number, and the old one is kept as
-- quitada so that nobody gets it again.
CREATE TABLE IF NOT EXISTS encargo_frases (
    encargo_id BIGINT NOT NULL REFERENCES encargos (id) ON DELETE CASCADE,
    n INTEGER NOT NULL,
    orden INTEGER NOT NULL,
    texto TEXT NOT NULL,
    a_mano TEXT NOT NULL DEFAULT '',     -- why no test can prove it, as its agent said
    visto_por TEXT NOT NULL DEFAULT '',  -- the person who looked at it
    visto_at TIMESTAMPTZ,
    quitada BOOLEAN NOT NULL DEFAULT false,
    PRIMARY KEY (encargo_id, n)
);

CREATE TABLE IF NOT EXISTS frase_pruebas (
    encargo_id BIGINT NOT NULL REFERENCES encargos (id) ON DELETE CASCADE,
    n INTEGER NOT NULL,
    app_id BIGINT NOT NULL REFERENCES apps (id) ON DELETE CASCADE,
    pull INTEGER NOT NULL,
    run_id BIGINT NOT NULL,
    name TEXT NOT NULL,
    status TEXT NOT NULL,                -- as Playwright says it (pruebas.Result)
    at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (encargo_id, n)
);
