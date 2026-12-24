-- Requests stage 3: deadlines (spec 2026-12-15 §7). A rule says how long a request may take, on one step of a process
-- or from filing to closing, and what happens around that moment. When a request is due is never stored: it is worked
-- out from its timeline, the rules and the working hours, so nothing can disagree. Only what a rule already did to a
-- request is kept, so it happens once. Additive only.
CREATE TABLE request_deadlines (
    id            INTEGER PRIMARY KEY,
    category_id   INTEGER REFERENCES request_categories(id) ON DELETE CASCADE,
    urgency_id    INTEGER REFERENCES request_urgencies(id) ON DELETE CASCADE,
    process       TEXT    NOT NULL DEFAULT '', -- '' with state '': from filing to closing
    state         TEXT    NOT NULL DEFAULT '',
    limit_minutes INTEGER NOT NULL CHECK (limit_minutes > 0),
    work_hours    INTEGER NOT NULL DEFAULT 0,  -- counts only the community's working hours
    steps         TEXT    NOT NULL DEFAULT '[]',
    enabled       INTEGER NOT NULL DEFAULT 1,
    rev           INTEGER NOT NULL DEFAULT 1,
    updated_at    TEXT    NOT NULL
) STRICT;

-- What a rule did to a request. since_entry is the timeline entry that put it on the step (0: a whole-request rule, or
-- the start step), so coming back to a step starts its deadline anew; step -1 is the deadline itself passing.
CREATE TABLE request_deadline_fired (
    request_id  INTEGER NOT NULL REFERENCES requests(id) ON DELETE CASCADE,
    deadline_id INTEGER NOT NULL REFERENCES request_deadlines(id) ON DELETE CASCADE,
    rev         INTEGER NOT NULL,
    since_entry INTEGER NOT NULL,
    step        INTEGER NOT NULL,
    at          TEXT    NOT NULL,
    PRIMARY KEY (request_id, deadline_id, rev, since_entry, step)
) STRICT;

-- The community's working hours, one row, until saved the built-in Monday to Friday, 9:00 to 18:00.
CREATE TABLE request_work_hours (
    id   INTEGER PRIMARY KEY CHECK (id = 1),
    data TEXT    NOT NULL
) STRICT;
