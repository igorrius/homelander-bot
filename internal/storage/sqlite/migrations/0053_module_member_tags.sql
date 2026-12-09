-- Member tags a module set (#336): the tag the core last gave a person in a chat on a module's behalf, so the
-- module may later replace its own tag (the person's premise changed) but never one someone else set. The module
-- never reads this table. Additive only.
CREATE TABLE module_member_tags (
    module     TEXT    NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    chat_id    INTEGER NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tag        TEXT    NOT NULL,
    updated_at TEXT    NOT NULL,
    PRIMARY KEY (module, chat_id, user_id)
) STRICT;
