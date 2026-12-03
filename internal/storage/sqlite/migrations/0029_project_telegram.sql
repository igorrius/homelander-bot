-- Projects, step 4 (projects design §9, §12): the status message in the chats, its Announce to labels, and updates
-- as Feed posts linked to the project. Additive only.

-- Announce to: the labels whose chats and topics get the project's status message.
CREATE TABLE project_labels (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    label_id   INTEGER NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
    PRIMARY KEY (project_id, label_id)
) STRICT;

-- The project's current status posting: who posted it and when, whether it was pinned, the first outbox row of
-- the posting (an earlier posting's copies have smaller ids), when the copies were last edited, and when they got
-- their final state (the project Done or Cancelled; nothing is edited after that).
CREATE TABLE project_status_posts (
    project_id      INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    posted_at       TEXT    NOT NULL,
    posted_by       INTEGER REFERENCES users(id) ON DELETE SET NULL,
    pin             INTEGER NOT NULL DEFAULT 0 CHECK (pin IN (0, 1)),
    first_outbox_id INTEGER NOT NULL DEFAULT 0,
    edited_at       TEXT,
    final_at        TEXT
) STRICT;

-- Every chat copy of a status message the bot sent, with the text it shows now: live (edited as things change),
-- replaced (a newer posting took over) or final.
CREATE TABLE project_messages (
    id         INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    messenger  TEXT    NOT NULL,
    chat_id    TEXT    NOT NULL,
    thread_id  TEXT    NOT NULL DEFAULT '',
    message_id TEXT    NOT NULL,
    outbox_id  INTEGER NOT NULL DEFAULT 0,
    text       TEXT    NOT NULL DEFAULT '',
    state      TEXT    NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'replaced', 'final')),
    created_at TEXT    NOT NULL,
    edited_at  TEXT
) STRICT;
CREATE INDEX project_messages_project ON project_messages(project_id, state);

-- An update of a project is a Feed post linked to it; deleting the project keeps the post.
ALTER TABLE feed_posts ADD COLUMN project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL;
CREATE INDEX feed_posts_project ON feed_posts(project_id) WHERE project_id IS NOT NULL;
