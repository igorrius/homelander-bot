-- How many messages people write in the accepted chats, per day and forum topic, for the admin Overview. Numbers only:
-- no texts, no message ids, no people. A year of a busy forum is a few thousand rows, so nothing is pruned.
CREATE TABLE chat_activity (
    day       TEXT    NOT NULL, -- YYYY-MM-DD in the process's time zone
    chat_id   INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    thread_id TEXT    NOT NULL DEFAULT '', -- the topic's external id, '' outside topics
    messages  INTEGER NOT NULL,
    PRIMARY KEY (day, chat_id, thread_id)
) STRICT;

-- The 48-hour id log of the penalties module gives the first days (by UTC day).
INSERT INTO chat_activity (day, chat_id, thread_id, messages)
    SELECT substr(at, 1, 10), chat_id, thread_id, count(*) FROM chat_recent_messages GROUP BY 1, 2, 3;
