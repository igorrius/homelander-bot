-- Module member tags (#329): what the core keeps beside a queued event and never hands to the module, such as
-- who wrote a group message. Additive only.
ALTER TABLE module_events ADD COLUMN private TEXT NOT NULL DEFAULT '';
