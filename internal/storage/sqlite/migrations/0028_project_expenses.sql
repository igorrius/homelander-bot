-- Projects, step 3 (projects design §7, §11, §12): expenses, stage closing records and the module's files.
-- Additive only.

-- A stage's closing record: set when its status becomes Done (who and when), with an optional note. It stays when
-- the stage is reopened and shows again when it is Done again.
ALTER TABLE project_stages ADD COLUMN closed_note TEXT NOT NULL DEFAULT '';
ALTER TABLE project_stages ADD COLUMN closed_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE project_stages ADD COLUMN closed_at TEXT;

-- An expense, always on a stage (the project's hidden stage when it has no stages). amount is in minor units, day is
-- YYYY-MM-DD. A deleted expense stays, with who, when and why; only live ones count as spent.
CREATE TABLE project_expenses (
    id          INTEGER PRIMARY KEY,
    project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    stage_id    INTEGER NOT NULL REFERENCES project_stages(id) ON DELETE CASCADE,
    what        TEXT    NOT NULL,
    amount      INTEGER NOT NULL CHECK (amount > 0),
    day         TEXT    NOT NULL,
    state       TEXT    NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'deleted')),
    reason      TEXT    NOT NULL DEFAULT '',
    created_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    deleted_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    deleted_at  TEXT
) STRICT;
CREATE INDEX project_expenses_project ON project_expenses(project_id, state);
CREATE INDEX project_expenses_stage ON project_expenses(stage_id, state);

-- Every version of an expense: what happened, who, when, why, and the fields (with its file ids) as they became.
CREATE TABLE project_expense_history (
    id         INTEGER PRIMARY KEY,
    expense_id INTEGER NOT NULL REFERENCES project_expenses(id) ON DELETE CASCADE,
    at         TEXT    NOT NULL,
    by_user    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    action     TEXT    NOT NULL,
    snapshot   TEXT    NOT NULL CHECK (json_valid(snapshot)),
    reason     TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX project_expense_history_of ON project_expense_history(expense_id, id);

-- A file of the module: a receipt of an expense or a photo / act of a stage's closing (exactly one). The bytes are in
-- the documents folder (DOCUMENTS_DIR) as p<id>-<sha256[:16]>.<ext>; each is backed up once, encrypted, like
-- Property's documents. A deleted file keeps its row as the fact, with who, when and why.
CREATE TABLE project_files (
    id              INTEGER PRIMARY KEY,
    project_id      INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    expense_id      INTEGER REFERENCES project_expenses(id) ON DELETE CASCADE,
    stage_id        INTEGER REFERENCES project_stages(id) ON DELETE CASCADE,
    file_name       TEXT    NOT NULL,
    content_type    TEXT    NOT NULL,
    size            INTEGER NOT NULL CHECK (size > 0),
    sha256          TEXT    NOT NULL,
    stored_name     TEXT    NOT NULL DEFAULT '',
    uploaded_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_at     TEXT    NOT NULL,
    deleted_by      INTEGER REFERENCES users(id) ON DELETE SET NULL,
    deleted_at      TEXT,
    delete_reason   TEXT    NOT NULL DEFAULT '',
    backup_name     TEXT    NOT NULL DEFAULT '',
    backup_dest     TEXT    NOT NULL DEFAULT '',
    backup_error    TEXT    NOT NULL DEFAULT '',
    backed_up_at    TEXT,
    backup_attempts INTEGER NOT NULL DEFAULT 0,
    next_backup_at  TEXT,
    CHECK ((expense_id IS NULL) <> (stage_id IS NULL))
) STRICT;
CREATE INDEX project_files_expense ON project_files(expense_id);
CREATE INDEX project_files_stage ON project_files(stage_id);
CREATE INDEX project_files_project ON project_files(project_id);
CREATE INDEX project_files_backup ON project_files(next_backup_at) WHERE backed_up_at IS NULL AND deleted_at IS NULL;
