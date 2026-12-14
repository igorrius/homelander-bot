-- Per-person bot menus (roles and access, spec §7): the people whose Telegram command menu needs setting or
-- deleting, trickled out by the menu worker. Only a new table; no existing row changes. chat_id is the chat the
-- menu is set in or deleted from, kept here so a menu is still deleted once the person's account is unlinked.
CREATE TABLE bot_menu_queue (
    user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    chat_id    TEXT NOT NULL,
    not_before TEXT NOT NULL,
    attempts   INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX bot_menu_queue_due ON bot_menu_queue(not_before);
