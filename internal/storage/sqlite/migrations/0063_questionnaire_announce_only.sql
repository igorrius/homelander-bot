-- Questionnaires: announce only in the chosen chats and labels, with no personal invitation or automatic
-- reminder. Additive only.
ALTER TABLE questionnaires ADD COLUMN announce_only INTEGER NOT NULL DEFAULT 0;
