-- Projects: the estimate (#460): what a project plans to do and buy and what it should cost, next to what it spent.

-- estimate_on: the project keeps an estimate; show_estimate: residents see its lines, plan and fact in the cabinet.
ALTER TABLE projects ADD COLUMN estimate_on INTEGER NOT NULL DEFAULT 0 CHECK (estimate_on IN (0, 1));
ALTER TABLE projects ADD COLUMN show_estimate INTEGER NOT NULL DEFAULT 0 CHECK (show_estimate IN (0, 1));

-- 1: the stage's target is the total of its estimate, always computed; its own target column is then NULL, so the two
-- never disagree.
ALTER TABLE project_stages ADD COLUMN target_from_estimate INTEGER NOT NULL DEFAULT 0 CHECK (target_from_estimate IN (0, 1));

-- A line of the estimate, on a stage (the hidden one of a project without stages). qty is in thousandths of the unit,
-- price in minor units for one unit; the line's sum is computed from them and never stored. A deleted line stays for
-- the history and for the expenses that point at it: they count as outside the estimate.
CREATE TABLE project_estimate_lines (
    id         INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    stage_id   INTEGER NOT NULL REFERENCES project_stages(id) ON DELETE CASCADE,
    what       TEXT    NOT NULL,
    qty        INTEGER NOT NULL CHECK (qty > 0),
    unit       TEXT    NOT NULL DEFAULT '',
    price      INTEGER NOT NULL CHECK (price >= 0),
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL,
    deleted_at TEXT
) STRICT;
CREATE INDEX project_estimate_lines_project ON project_estimate_lines(project_id);
CREATE INDEX project_estimate_lines_stage ON project_estimate_lines(stage_id);

-- Every change of a line: who, when, and the line as it became.
CREATE TABLE project_estimate_history (
    id         INTEGER PRIMARY KEY,
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    line_id    INTEGER NOT NULL,
    at         TEXT    NOT NULL,
    by_user    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    action     TEXT    NOT NULL,
    snapshot   TEXT    NOT NULL CHECK (json_valid(snapshot))
) STRICT;
CREATE INDEX project_estimate_history_of ON project_estimate_history(project_id, id);

-- The estimate line an expense pays for; NULL: outside the estimate.
ALTER TABLE project_expenses ADD COLUMN estimate_line_id INTEGER REFERENCES project_estimate_lines(id) ON DELETE SET NULL;
CREATE INDEX project_expenses_line ON project_expenses(estimate_line_id);

-- A project's file may now belong to its estimate (a contractor's quote): the table is rebuilt for the wider check.
CREATE TABLE project_files_new (
    id            INTEGER PRIMARY KEY,
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    expense_id    INTEGER REFERENCES project_expenses(id) ON DELETE CASCADE,
    stage_id      INTEGER REFERENCES project_stages(id) ON DELETE CASCADE,
    estimate      INTEGER NOT NULL DEFAULT 0 CHECK (estimate IN (0, 1)),
    file_id       INTEGER NOT NULL UNIQUE REFERENCES files(id),
    deleted_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    delete_reason TEXT    NOT NULL DEFAULT '',
    CHECK ((expense_id IS NOT NULL) + (stage_id IS NOT NULL) + estimate = 1)
) STRICT;
INSERT INTO project_files_new (id, project_id, expense_id, stage_id, file_id, deleted_by, delete_reason)
SELECT id, project_id, expense_id, stage_id, file_id, deleted_by, delete_reason FROM project_files;
DROP TABLE project_files;
ALTER TABLE project_files_new RENAME TO project_files;
CREATE INDEX project_files_expense ON project_files(expense_id);
CREATE INDEX project_files_stage ON project_files(stage_id);
CREATE INDEX project_files_project ON project_files(project_id);
