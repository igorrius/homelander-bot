-- Pending requests to join accepted chats (#389): when the person becomes an active user later (an admin approves
-- their registration, or they prove their phone in the bot), the modules that admit members hear the request again.
CREATE TABLE chat_join_requests (
    chat_id          INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    user_external_id TEXT    NOT NULL,
    requested_at     TEXT    NOT NULL,
    PRIMARY KEY (chat_id, user_external_id)
) STRICT;

CREATE INDEX chat_join_requests_user ON chat_join_requests (user_external_id);
