-- Outgoing webhooks of modules (http.send): saved in the run's transaction,
-- so a request leaves only when its run commits, then delivered with retries
-- outside the run. A row is deleted once delivered or given up.
CREATE TABLE module_sends (
    id         INTEGER PRIMARY KEY,
    module     TEXT    NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    run_id     TEXT    NOT NULL DEFAULT '',
    method     TEXT    NOT NULL,
    url        TEXT    NOT NULL,
    headers    TEXT    NOT NULL DEFAULT '{}',
    body       BLOB,
    sign       TEXT    NOT NULL DEFAULT '',
    attempts   INTEGER NOT NULL DEFAULT 0,
    next_at    TEXT    NOT NULL,
    last_error TEXT    NOT NULL DEFAULT '',
    created_at TEXT    NOT NULL
) STRICT;

CREATE INDEX module_sends_due ON module_sends (next_at, id);
CREATE INDEX module_sends_module ON module_sends (module);
