-- Projects, step 0 (projects design §4.3): money is an optional part of a project. Additive only.

-- collection_on: the collection from residents is a part of the project; while 0 no money is shown anywhere and
-- the contributions stay, hidden. expenses_on: the project keeps expenses (step 3). progress: the team's
-- percentage for a project without stages; NULL = not set (the status alone).
ALTER TABLE projects ADD COLUMN collection_on INTEGER NOT NULL DEFAULT 0 CHECK (collection_on IN (0, 1));
ALTER TABLE projects ADD COLUMN expenses_on INTEGER NOT NULL DEFAULT 0 CHECK (expenses_on IN (0, 1));
ALTER TABLE projects ADD COLUMN progress INTEGER CHECK (progress IS NULL OR progress BETWEEN 0 AND 100);

-- What exists keeps its collection when it has a target on any stage or any contribution.
UPDATE projects SET collection_on = 1
WHERE EXISTS (SELECT 1 FROM project_stages s WHERE s.project_id = projects.id AND s.target IS NOT NULL)
   OR EXISTS (SELECT 1 FROM project_contributions c WHERE c.project_id = projects.id);

-- A collection left open on a project without it would come back open when switched on: close it.
UPDATE project_stages SET collection_open = 0
WHERE collection_open = 1 AND project_id IN (SELECT id FROM projects WHERE collection_on = 0);
