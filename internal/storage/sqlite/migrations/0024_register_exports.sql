-- Premises register, step 5: the export for an audit (design §10.5). A large export is built in the background
-- into a file on the volume; this table tracks it and its download token until it expires (a day). The file
-- itself is not in the database. Additive only.
CREATE TABLE register_exports (
    id          INTEGER PRIMARY KEY,
    token       TEXT    NOT NULL UNIQUE,
    scope       TEXT    NOT NULL CHECK (scope IN ('all', 'house', 'common')),
    house_id    INTEGER,
    day         TEXT    NOT NULL,
    lang        TEXT    NOT NULL,
    status      TEXT    NOT NULL CHECK (status IN ('building', 'ready', 'failed')),
    size        INTEGER NOT NULL DEFAULT 0,
    error       TEXT    NOT NULL DEFAULT '',
    counts      TEXT    NOT NULL DEFAULT '{}',
    created_by  INTEGER REFERENCES users(id),
    created_at  TEXT    NOT NULL,
    finished_at TEXT,
    expires_at  TEXT    NOT NULL
) STRICT;
CREATE INDEX audit_log_action ON audit_log(action);
