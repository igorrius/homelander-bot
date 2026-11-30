-- Important feed posts and the messages the bot pins (important posts design).

-- An important post starts with ⚠️ in Telegram and is pinned wherever it
-- goes; relevant_until unpins it by itself, unpinned_at says when it was
-- unpinned (by an admin, by the date, or by deleting the post).
ALTER TABLE feed_posts ADD COLUMN important INTEGER NOT NULL DEFAULT 0 CHECK (important IN (0, 1));
ALTER TABLE feed_posts ADD COLUMN relevant_until TEXT;
ALTER TABLE feed_posts ADD COLUMN unpinned_at TEXT;
CREATE INDEX feed_posts_pinned ON feed_posts(relevant_until)
    WHERE important = 1 AND state = 'published' AND deleted_at IS NULL AND unpinned_at IS NULL;

-- Messages the bot pinned, by the outbox origin that asked for it ("feed:5"),
-- so they can be unpinned later. Only pinned messages are kept here.
CREATE TABLE pinned_messages (
    id          INTEGER PRIMARY KEY,
    origin      TEXT NOT NULL,
    messenger   TEXT NOT NULL,
    chat_id     TEXT NOT NULL,
    thread_id   TEXT NOT NULL DEFAULT '',
    message_id  TEXT NOT NULL,
    outbox_id   INTEGER REFERENCES outbox(id) ON DELETE SET NULL,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL, -- the person, for a private chat
    pinned_at   TEXT NOT NULL,
    unpinned_at TEXT,
    unpin_error TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX pinned_messages_origin ON pinned_messages(origin);
CREATE INDEX pinned_messages_place ON pinned_messages(messenger, chat_id, thread_id);
CREATE INDEX pinned_messages_outbox ON pinned_messages(outbox_id);
