-- Service accounts (#189): outside systems (a meter, an inverter) that call
-- module webhooks with a token. The token is stored hashed; a revoked
-- account is kept for the record.
CREATE TABLE service_accounts (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL,
    note         TEXT    NOT NULL DEFAULT '',
    scopes       TEXT    NOT NULL DEFAULT '',
    token_prefix TEXT    NOT NULL,
    token_hash   TEXT    NOT NULL UNIQUE,
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT    NOT NULL,
    expires_at   TEXT,
    last_used_at TEXT,
    revoked_at   TEXT
) STRICT;
