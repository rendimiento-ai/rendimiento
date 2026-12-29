-- The line for an app's live copies (Ruta 409): since when a copy sleeps
-- (its pods stopped, its data kept), and since when it is awake.
ALTER TABLE copias ADD COLUMN IF NOT EXISTS dormida_at timestamptz;
ALTER TABLE copias ADD COLUMN IF NOT EXISTS despierta_at timestamptz;
