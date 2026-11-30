-- Polls and votes module (polls design), and a third default residency status.

-- Someone who lives in or is registered at a flat but does not own it.
-- OR IGNORE: an install whose admin already made a "registered" status keeps it.
INSERT OR IGNORE INTO residency_statuses (code, names, sort_order) VALUES
    ('registered', '{"uk":"Зареєстрований","en":"Registered"}', 3);

CREATE TABLE polls (
    id            INTEGER PRIMARY KEY,
    question      TEXT NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    standard      INTEGER NOT NULL DEFAULT 1 CHECK (standard IN (0, 1)),
    options       TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(options)),
    multiple      INTEGER NOT NULL DEFAULT 0 CHECK (multiple IN (0, 1)),
    max_choices   INTEGER NOT NULL DEFAULT 0,
    houses        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(houses)),
    statuses      TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(statuses)),
    labels        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(labels)),
    count_mode    TEXT NOT NULL CHECK (count_mode IN ('apartment', 'person')),
    ends_at       TEXT NOT NULL,
    live_results  INTEGER NOT NULL DEFAULT 0 CHECK (live_results IN (0, 1)),
    open_vote     INTEGER NOT NULL DEFAULT 0 CHECK (open_vote IN (0, 1)),
    show_on_site  INTEGER NOT NULL DEFAULT 1 CHECK (show_on_site IN (0, 1)),
    rule_option   INTEGER,
    rule_percent  INTEGER NOT NULL DEFAULT 0,
    rule_base     TEXT NOT NULL DEFAULT 'eligible' CHECK (rule_base IN ('eligible', 'cast')),
    state         TEXT NOT NULL CHECK (state IN ('draft', 'open', 'closed', 'cancelled')),
    published_at  TEXT,
    closed_at     TEXT,
    cancel_reason TEXT NOT NULL DEFAULT '',
    result        TEXT CHECK (result IS NULL OR json_valid(result)),
    dirty         INTEGER NOT NULL DEFAULT 0 CHECK (dirty IN (0, 1)),
    reminded_at   TEXT,
    edited_at     TEXT,
    created_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
) STRICT;
CREATE INDEX polls_open ON polls(ends_at) WHERE state = 'open';

-- A unit's current vote: "h<house>a<apartment>" or "u<user>"; option i is bit i of mask.
CREATE TABLE poll_ballots (
    poll_id  INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    unit     TEXT NOT NULL,
    mask     INTEGER NOT NULL,
    cast_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    via      TEXT NOT NULL,
    version  INTEGER NOT NULL,
    cast_at  TEXT NOT NULL,
    PRIMARY KEY (poll_id, unit)
) STRICT;

-- Every cast and change of a ballot (from_mask 0 = first cast).
CREATE TABLE poll_changes (
    id        INTEGER PRIMARY KEY,
    poll_id   INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    unit      TEXT NOT NULL,
    from_mask INTEGER NOT NULL,
    to_mask   INTEGER NOT NULL,
    by_user   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    via       TEXT NOT NULL,
    at        TEXT NOT NULL
) STRICT;
CREATE INDEX poll_changes_unit ON poll_changes(poll_id, unit);

-- Messages the bot sent for a poll (ballots and chat announcements), to edit them later.
CREATE TABLE poll_messages (
    id         INTEGER PRIMARY KEY,
    poll_id    INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL CHECK (kind IN ('ballot', 'announcement')),
    user_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    unit       TEXT NOT NULL DEFAULT '',
    messenger  TEXT NOT NULL,
    chat_id    TEXT NOT NULL,
    thread_id  TEXT NOT NULL DEFAULT '',
    message_id TEXT NOT NULL,
    superseded INTEGER NOT NULL DEFAULT 0 CHECK (superseded IN (0, 1)),
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX poll_messages_poll ON poll_messages(poll_id, kind, user_id);
