-- Merging duplicate accounts (#497): the duplicate stays as a closed account that points at the one it was merged
-- into, so its history (who did what, its audit entries) keeps its meaning. Additive only.
ALTER TABLE users ADD COLUMN merged_into INTEGER REFERENCES users(id);
ALTER TABLE users ADD COLUMN merged_at TEXT;
