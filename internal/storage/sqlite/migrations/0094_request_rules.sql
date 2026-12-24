-- Requests stage 4: rules that open requests from modules' events without code (spec 2026-12-15 §9.3). data is the rule
-- as JSON (domain.RequestRule); last_error is why it last failed to open one.
CREATE TABLE request_rules (
    id         INTEGER PRIMARY KEY,
    topic      TEXT    NOT NULL,
    enabled    INTEGER NOT NULL DEFAULT 0,
    data       TEXT    NOT NULL,
    updated_at TEXT    NOT NULL,
    fired_at   TEXT    NOT NULL DEFAULT '',
    last_error TEXT    NOT NULL DEFAULT ''
) STRICT;

-- What a rule sees now: a thing (key) whose condition holds since then. opened: its request was opened (or tried), so
-- a repeated signal opens nothing more until the condition ends.
CREATE TABLE request_rule_states (
    rule_id INTEGER NOT NULL REFERENCES request_rules(id) ON DELETE CASCADE,
    key     TEXT    NOT NULL,
    since   TEXT    NOT NULL,
    opened  INTEGER NOT NULL DEFAULT 0,
    hops    INTEGER NOT NULL DEFAULT 0,
    payload TEXT    NOT NULL,
    PRIMARY KEY (rule_id, key)
) STRICT;
