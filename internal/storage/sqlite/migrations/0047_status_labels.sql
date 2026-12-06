-- Labels by residency status: a status with auto_label on has one label the
-- system keeps (labels.residency_status_id), hung on every person with a
-- residency of that status. On by default, so every community gets them.
ALTER TABLE residency_statuses ADD COLUMN auto_label INTEGER NOT NULL DEFAULT 1 CHECK (auto_label IN (0, 1));
ALTER TABLE labels ADD COLUMN residency_status_id INTEGER REFERENCES residency_statuses(id);
CREATE UNIQUE INDEX labels_residency_status ON labels(residency_status_id) WHERE residency_status_id IS NOT NULL;
