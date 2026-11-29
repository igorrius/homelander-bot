-- Penalties module (docs/superpowers/specs/2026-11-29-penalties-module-design.md).

-- A module acting by itself (its service account) is named by its code.
ALTER TABLE audit_log ADD COLUMN actor_service TEXT;

-- The bot's admin rights that penalties need; filled the next time Telegram
-- reports the bot's membership.
ALTER TABLE chats ADD COLUMN can_restrict INTEGER NOT NULL DEFAULT 0 CHECK (can_restrict IN (0, 1));
ALTER TABLE chats ADD COLUMN can_delete INTEGER NOT NULL DEFAULT 0 CHECK (can_delete IN (0, 1));

-- One decision about one messenger account. The rule citation columns are
-- filled once the chat rules module exists (page, edition, item anchor).
CREATE TABLE penalties (
    id                INTEGER PRIMARY KEY,
    kind              TEXT NOT NULL CHECK (kind IN ('warning', 'mute', 'no_media', 'kick', 'ban', 'delete')),
    messenger         TEXT NOT NULL,
    external_user_id  TEXT NOT NULL,
    name_snapshot     TEXT NOT NULL DEFAULT '',
    username_snapshot TEXT NOT NULL DEFAULT '',
    starts_at         TEXT NOT NULL,
    ends_at           TEXT,
    rules_page_id     INTEGER,
    rules_edition     INTEGER,
    rules_anchor      TEXT NOT NULL DEFAULT '',
    note              TEXT NOT NULL DEFAULT '',
    evidence          TEXT CHECK (evidence IS NULL OR json_valid(evidence)),
    issued_by         INTEGER REFERENCES users(id) ON DELETE SET NULL,
    issued_via        TEXT NOT NULL CHECK (issued_via IN ('telegram', 'panel')),
    source_chat_id    INTEGER REFERENCES chats(id) ON DELETE SET NULL,
    source_message_id TEXT NOT NULL DEFAULT '',
    confirm_by        TEXT,
    created_at        TEXT NOT NULL
) STRICT;
CREATE INDEX penalties_person ON penalties(messenger, external_user_id, created_at);

-- A penalty in one chat, with its own state and end.
CREATE TABLE penalty_chats (
    id          INTEGER PRIMARY KEY,
    penalty_id  INTEGER NOT NULL REFERENCES penalties(id) ON DELETE CASCADE,
    chat_id     INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    state       TEXT NOT NULL CHECK (state IN ('pending', 'active', 'expired', 'lifted', 'lifted_in_telegram', 'replaced', 'failed', 'cancelled', 'done')),
    ends_at     TEXT,
    lifted_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    lifted_at   TEXT,
    lift_reason TEXT NOT NULL DEFAULT '',
    UNIQUE (penalty_id, chat_id)
) STRICT;
CREATE INDEX penalty_chats_live ON penalty_chats(state, ends_at) WHERE state IN ('active', 'pending');
CREATE INDEX penalty_chats_chat ON penalty_chats(chat_id, state);

-- Messenger calls the penalty worker carries out, retried like the outbox.
CREATE TABLE penalty_actions (
    id              INTEGER PRIMARY KEY,
    penalty_chat_id INTEGER NOT NULL REFERENCES penalty_chats(id) ON DELETE CASCADE,
    op              TEXT NOT NULL CHECK (op IN ('apply', 'lift', 'delete', 'notify')),
    message_ids     TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(message_ids)),
    state           TEXT NOT NULL CHECK (state IN ('pending', 'sent', 'failed')),
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TEXT NOT NULL,
    last_error      TEXT NOT NULL DEFAULT '',
    created_at      TEXT NOT NULL
) STRICT;
CREATE INDEX penalty_actions_due ON penalty_actions(next_attempt_at) WHERE state = 'pending';

-- Ids (never texts) of group messages of the last 48 hours, for "delete
-- their recent messages"; Telegram cannot delete older ones anyway.
CREATE TABLE chat_recent_messages (
    chat_id          INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    message_id       TEXT NOT NULL,
    thread_id        TEXT NOT NULL DEFAULT '',
    from_external_id TEXT NOT NULL,
    at               TEXT NOT NULL,
    PRIMARY KEY (chat_id, message_id)
) STRICT;
CREATE INDEX chat_recent_messages_from ON chat_recent_messages(chat_id, from_external_id, at);
CREATE INDEX chat_recent_messages_at ON chat_recent_messages(at);

-- Accounts the bot saw writing in a chat, so admins can find people who are
-- not registered.
CREATE TABLE chat_members_seen (
    chat_id          INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    messenger        TEXT NOT NULL,
    external_user_id TEXT NOT NULL,
    name             TEXT NOT NULL DEFAULT '',
    username         TEXT NOT NULL DEFAULT '',
    last_seen_at     TEXT NOT NULL,
    PRIMARY KEY (chat_id, messenger, external_user_id)
) STRICT;
CREATE INDEX chat_members_seen_person ON chat_members_seen(messenger, external_user_id);
