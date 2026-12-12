-- Residents who moved out (#394): a person may ask to have their data erased, and an erased account stays as an
-- empty shell so the history (votes, contributions, audit) keeps adding up.
ALTER TABLE users ADD COLUMN erase_requested_at TEXT;
ALTER TABLE users ADD COLUMN erased_at TEXT;
