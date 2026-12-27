-- The event trace: what started a chain of module runs, who passed what to whom and where it failed. One row per
-- delivery of an event to a module, updated by its retries; pruned with the module's log.
CREATE TABLE module_trace (
    id          INTEGER PRIMARY KEY,
    trace       TEXT    NOT NULL,
    step        TEXT    NOT NULL UNIQUE,
    parent      TEXT    NOT NULL DEFAULT '', -- the step whose run caused this one; '' when it started the chain
    module      TEXT    NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    kind        TEXT    NOT NULL,
    at          TEXT    NOT NULL,
    duration_ms REAL    NOT NULL DEFAULT 0,
    attempts    INTEGER NOT NULL DEFAULT 1,
    state       TEXT    NOT NULL,            -- ok, retrying or failed
    error       TEXT    NOT NULL DEFAULT '',
    did         TEXT    NOT NULL DEFAULT '[]'
) STRICT;

CREATE INDEX module_trace_trace ON module_trace (trace, id);
CREATE INDEX module_trace_module ON module_trace (module, id);

-- A queued event remembers its place in the trace; '' on events queued before this version.
ALTER TABLE module_events ADD COLUMN trace TEXT NOT NULL DEFAULT '';
ALTER TABLE module_events ADD COLUMN step TEXT NOT NULL DEFAULT '';
ALTER TABLE module_events ADD COLUMN parent TEXT NOT NULL DEFAULT '';
