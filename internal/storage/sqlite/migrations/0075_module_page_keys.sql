-- Module pages in the bot (module pages, 2026-12-14): what a key under a page message does (open a page, call the
-- module, open a form) is kept here and the key carries only the row's id, so Telegram's 64-byte limit does not bind a
-- module's args. A key belongs to the person it was shown to. Only a new table; no existing row changes. Old rows are
-- pruned after 30 days: an older key asks to open the menu again.
CREATE TABLE module_page_keys (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target     TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;
CREATE INDEX module_page_keys_created ON module_page_keys(created_at);
