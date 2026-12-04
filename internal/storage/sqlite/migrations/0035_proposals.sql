-- MCP, admin approval for risky changes (#149): what an agent proposed and an admin applies or rejects.
-- Kept like the audit log: never deleted.
CREATE TABLE proposals (
    id         INTEGER PRIMARY KEY,
    kind       TEXT    NOT NULL,
    target     TEXT    NOT NULL,
    payload    TEXT    NOT NULL,
    preview    TEXT    NOT NULL,
    summary    TEXT    NOT NULL,
    note       TEXT    NOT NULL DEFAULT '',
    status     TEXT    NOT NULL,
    user_id    INTEGER NOT NULL REFERENCES users(id),
    grant_id   INTEGER REFERENCES mcp_grants(id) ON DELETE SET NULL,
    client     TEXT    NOT NULL DEFAULT '',
    created_at TEXT    NOT NULL,
    decided_at TEXT,
    decided_by INTEGER REFERENCES users(id),
    comment    TEXT    NOT NULL DEFAULT '',
    result     TEXT    NOT NULL DEFAULT 'null'
) STRICT;

CREATE INDEX proposals_status ON proposals (status, created_at);
CREATE INDEX proposals_target ON proposals (kind, target) WHERE status = 'pending';
