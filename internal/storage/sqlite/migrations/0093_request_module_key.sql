-- A module's own key of the thing a request is about ("lift:3"): while such a request is open, the module gets it back
-- instead of a second one (requests.create, spec 2026-12-15 §9.2).
ALTER TABLE requests ADD COLUMN module_key TEXT NOT NULL DEFAULT '';
CREATE INDEX requests_module_key ON requests(author_module, module_key) WHERE module_key <> '';
CREATE INDEX requests_module_filed ON requests(author_module, created_at) WHERE author_module <> '';
