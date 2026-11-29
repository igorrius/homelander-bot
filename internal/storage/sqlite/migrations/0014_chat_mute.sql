-- Chat mute (docs/superpowers/specs/2026-11-29-chat-mute-design.md): a muted
-- chat gets nothing from the bot. Chats that exist now stay active; the
-- domain creates new chats muted.
ALTER TABLE chats ADD COLUMN muted INTEGER NOT NULL DEFAULT 0 CHECK (muted IN (0, 1));
