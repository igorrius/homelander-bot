-- The messenger's id of the message an outbox row sent, so a later row can
-- delete it (a module's msg.delete).
ALTER TABLE outbox ADD COLUMN message_id TEXT NOT NULL DEFAULT '';
