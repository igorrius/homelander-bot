-- Who gets an installed module's messages in shadow mode: the chats, topics
-- and people carrying these labels (a JSON array of label ids). Empty: every
-- active admin privately, as before.
ALTER TABLE installed_modules ADD COLUMN shadow_labels TEXT NOT NULL DEFAULT '[]';
