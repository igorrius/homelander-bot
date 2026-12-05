-- Removed modules whose data waits (#4): an admin removed a module built with
-- a model; its own data stays hidden until delete_at, then is deleted, unless
-- an admin keeps it (the items then belong to no module) or installs the
-- module again (it takes its data back).
CREATE TABLE module_removals (
    code       TEXT    PRIMARY KEY,
    version    TEXT    NOT NULL,
    name       TEXT    NOT NULL DEFAULT '{}',
    removed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    removed_at TEXT    NOT NULL,
    delete_at  TEXT    NOT NULL
) STRICT;
