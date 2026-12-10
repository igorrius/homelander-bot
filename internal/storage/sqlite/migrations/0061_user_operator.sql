-- Operators: people who run the day-to-day work (residents, penalties, chats, news,
-- polls) without managing the system. Everyone who was an admin stays an admin.
ALTER TABLE users ADD COLUMN is_operator INTEGER NOT NULL DEFAULT 0;
