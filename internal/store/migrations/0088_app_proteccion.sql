-- How each app's default branch is protected on its forja (encargo 141):
-- the last look, made when the app is created, once a day and when a
-- person asks to look again. rendimiento only reads the forja's rule; it
-- never makes or changes it. error says why the last look could not be
-- made (the rest is then the look before it). Only adds: the previous
-- version neither reads nor writes it.
CREATE TABLE IF NOT EXISTS app_proteccion (
    app_id    BIGINT PRIMARY KEY REFERENCES apps(id) ON DELETE CASCADE,
    pull      BOOLEAN NOT NULL DEFAULT false, -- changes only through a pull request
    check_ok  BOOLEAN NOT NULL DEFAULT false, -- rendimiento's check must pass
    no_forzar BOOLEAN NOT NULL DEFAULT false, -- force-push blocked
    no_borrar BOOLEAN NOT NULL DEFAULT false, -- deleting the branch blocked
    error     TEXT NOT NULL DEFAULT '',
    revisada  TIMESTAMPTZ NOT NULL DEFAULT now()
);
