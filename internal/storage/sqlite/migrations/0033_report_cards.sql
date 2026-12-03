-- Reports, step 4 (reports design §8): report cards in chats. Additive only.

-- A picture the outbox sends that is not a site asset (a rendered report card): kept until no pending row needs it.
-- Rows point at it with "file" in their payload.
CREATE TABLE outbox_files (
    id           INTEGER PRIMARY KEY,
    data         BLOB    NOT NULL,
    content_type TEXT    NOT NULL,
    created_at   TEXT    NOT NULL
) STRICT;

-- The card message of a report in a chat or topic, so posting the report again edits it in place. origin is
-- "report:<kind>:<id>" (id 0 for the register and coverage reports).
CREATE TABLE report_cards (
    id         INTEGER PRIMARY KEY,
    origin     TEXT    NOT NULL,
    messenger  TEXT    NOT NULL,
    chat_id    TEXT    NOT NULL,
    thread_id  TEXT    NOT NULL DEFAULT '',
    message_id TEXT    NOT NULL,
    posted_at  TEXT    NOT NULL,
    UNIQUE (origin, messenger, chat_id, thread_id)
) STRICT;
