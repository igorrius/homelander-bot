-- Requests: how a category hands out its new requests (the dispatcher assigns, the team takes them itself, or both)
-- and an optional label its new requests are also posted to (a team's group chat). Additive only.
ALTER TABLE request_categories ADD COLUMN distribution TEXT NOT NULL DEFAULT 'dispatcher'
    CHECK (distribution IN ('dispatcher', 'team', 'both'));
ALTER TABLE request_categories ADD COLUMN notify_label_id INTEGER REFERENCES labels(id) ON DELETE SET NULL;
