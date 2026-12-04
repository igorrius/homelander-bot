-- Modules a model builds (#185): JavaScript the core runs in a sandbox, their
-- private key-value state, the durable queue of events for them, and their log.
CREATE TABLE installed_modules (
    code         TEXT    PRIMARY KEY,
    version      TEXT    NOT NULL,
    manifest     TEXT    NOT NULL,
    source       TEXT    NOT NULL,
    enabled      INTEGER NOT NULL DEFAULT 1,
    settings     TEXT    NOT NULL DEFAULT '{}',
    failures     INTEGER NOT NULL DEFAULT 0,
    paused_at    TEXT,
    pause_reason TEXT    NOT NULL DEFAULT '',
    installed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    installed_at TEXT    NOT NULL,
    updated_at   TEXT    NOT NULL
) STRICT;

CREATE TABLE module_kv (
    module     TEXT NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    expires_at TEXT,
    PRIMARY KEY (module, key)
) STRICT;

-- Delivered at least once: a row stays until its run commits (then it is
-- deleted with the run's writes) or it fails for good (state 'failed').
CREATE TABLE module_events (
    id         INTEGER PRIMARY KEY,
    module     TEXT    NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    kind       TEXT    NOT NULL,
    payload    TEXT    NOT NULL,
    hops       INTEGER NOT NULL DEFAULT 0,
    attempts   INTEGER NOT NULL DEFAULT 0,
    state      TEXT    NOT NULL DEFAULT 'pending',
    next_at    TEXT    NOT NULL,
    last_error TEXT    NOT NULL DEFAULT '',
    created_at TEXT    NOT NULL
) STRICT;

CREATE INDEX module_events_due ON module_events (state, next_at, id);
CREATE INDEX module_events_module ON module_events (module, state);

-- A ring buffer per module: old lines are pruned by count and age.
CREATE TABLE module_log (
    id      INTEGER PRIMARY KEY,
    module  TEXT NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    at      TEXT NOT NULL,
    level   TEXT NOT NULL,
    run_id  TEXT NOT NULL DEFAULT '',
    message TEXT NOT NULL,
    attrs   TEXT NOT NULL DEFAULT '{}'
) STRICT;

CREATE INDEX module_log_module ON module_log (module, id);
