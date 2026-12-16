-- Requests stage 2: processes are stored, edited as a draft and published as numbered versions (spec 2026-12-15 §6.4).
-- A request keeps the version it started on; field values set on its steps (a number, a choice, a checkbox) are kept
-- on it for the conditions of later steps. The Basic process has no row until someone edits it: its version 1 is the
-- built-in graph. Additive only.
CREATE TABLE request_processes (
    key        TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL DEFAULT '{}',
    draft      TEXT,
    published  INTEGER NOT NULL DEFAULT 0,
    updated_at TEXT    NOT NULL,
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL
);

CREATE TABLE request_process_versions (
    process      TEXT    NOT NULL REFERENCES request_processes(key) ON DELETE CASCADE,
    version      INTEGER NOT NULL,
    graph        TEXT    NOT NULL,
    published_at TEXT    NOT NULL,
    published_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    PRIMARY KEY (process, version)
);

ALTER TABLE requests ADD COLUMN process_version INTEGER NOT NULL DEFAULT 1;
ALTER TABLE requests ADD COLUMN fields TEXT NOT NULL DEFAULT '{}';
CREATE INDEX requests_process_open ON requests(process, process_version) WHERE closed_at IS NULL;
