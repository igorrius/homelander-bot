-- Database backup runs. The backup settings live in settings under the key 'backup'.
CREATE TABLE backup_runs (
    id           INTEGER PRIMARY KEY,
    started_at   TEXT NOT NULL,
    finished_at  TEXT,
    trigger      TEXT NOT NULL CHECK (trigger IN ('schedule', 'manual', 'cli')),
    status       TEXT NOT NULL CHECK (status IN ('running', 'ok', 'partial', 'failed')),
    file         TEXT NOT NULL DEFAULT '',
    size         INTEGER NOT NULL DEFAULT 0,
    encrypted    INTEGER NOT NULL DEFAULT 0,
    -- Per-destination results: [{"name": "local", "ok": true, "error": ""}].
    destinations TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(destinations)),
    error        TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX backup_runs_started ON backup_runs (started_at);
