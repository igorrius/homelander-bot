-- Requests done in a project (#459): the project leads them. A request points at the project (and, optionally, one of
-- its stages) it was moved into; the project's page counts and lists them from here. Additive only.
ALTER TABLE requests ADD COLUMN project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL;
ALTER TABLE requests ADD COLUMN project_stage_id INTEGER REFERENCES project_stages(id) ON DELETE SET NULL;
CREATE INDEX requests_project ON requests(project_id) WHERE project_id IS NOT NULL;
