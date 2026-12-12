-- Pending join requests in the admin panel (#391): who asked (their name in the messenger) and how far they got with
-- the registration form Guard Mode showed them.
ALTER TABLE chat_join_requests ADD COLUMN name TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_join_requests ADD COLUMN username TEXT NOT NULL DEFAULT '';
ALTER TABLE chat_join_requests ADD COLUMN form_shown_at TEXT;
ALTER TABLE chat_join_requests ADD COLUMN form_opened_at TEXT;
