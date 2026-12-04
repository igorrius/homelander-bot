-- Modules a model is building through MCP (#186): one draft per code, with the
-- summary of its last sandbox test. Installing one is a proposal an admin applies.
CREATE TABLE module_drafts (
    code       TEXT    PRIMARY KEY,
    version    TEXT    NOT NULL,
    manifest   TEXT    NOT NULL,
    source     TEXT    NOT NULL,
    hash       TEXT    NOT NULL,
    test       TEXT,
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
) STRICT;
