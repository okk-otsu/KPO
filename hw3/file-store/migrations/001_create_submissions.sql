CREATE TABLE IF NOT EXISTS submissions (
    id TEXT PRIMARY KEY,
    file_name TEXT NOT NULL,
    object_key TEXT NOT NULL UNIQUE,
    uploaded_at TIMESTAMPTZ NOT NULL
);
