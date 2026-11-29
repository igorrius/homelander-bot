-- Penalties module (docs/superpowers/specs/2026-11-29-penalties-module-design.md).

-- A module acting by itself (its service account) is named by its code.
ALTER TABLE audit_log ADD COLUMN actor_service TEXT;

-- The bot's admin rights that penalties need; filled the next time Telegram
-- reports the bot's membership.
ALTER TABLE chats ADD COLUMN can_restrict INTEGER NOT NULL DEFAULT 0 CHECK (can_restrict IN (0, 1));
ALTER TABLE chats ADD COLUMN can_delete INTEGER NOT NULL DEFAULT 0 CHECK (can_delete IN (0, 1));
