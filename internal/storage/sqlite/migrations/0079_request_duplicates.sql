-- Requests: a duplicate points at its main request (the dispatcher merged it); it is closed while it stays merged and
-- its people hear the main request's public news. Additive only.
ALTER TABLE requests ADD COLUMN duplicate_of INTEGER REFERENCES requests(id) ON DELETE SET NULL;
CREATE INDEX requests_duplicate_of ON requests(duplicate_of) WHERE duplicate_of IS NOT NULL;
