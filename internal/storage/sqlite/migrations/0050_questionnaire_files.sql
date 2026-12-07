-- Questionnaires (#286): photos and PDF files attached to answers. The bytes are in the documents folder
-- (DOCUMENTS_DIR) as q<id>-<sha256[:16]>.<ext>; each is backed up once, encrypted, like Property's documents and
-- the projects' files. A file no answer refers to any more is marked deleted. Additive only.
CREATE TABLE questionnaire_files (
    id               INTEGER PRIMARY KEY,
    questionnaire_id INTEGER NOT NULL REFERENCES questionnaires(id) ON DELETE CASCADE,
    unit             TEXT    NOT NULL,
    file_name        TEXT    NOT NULL,
    content_type     TEXT    NOT NULL,
    size             INTEGER NOT NULL CHECK (size > 0),
    sha256           TEXT    NOT NULL,
    stored_name      TEXT    NOT NULL DEFAULT '',
    uploaded_by      INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_at      TEXT    NOT NULL,
    deleted_at       TEXT,
    backup_name      TEXT    NOT NULL DEFAULT '',
    backup_dest      TEXT    NOT NULL DEFAULT '',
    backup_error     TEXT    NOT NULL DEFAULT '',
    backed_up_at     TEXT,
    backup_attempts  INTEGER NOT NULL DEFAULT 0,
    next_backup_at   TEXT
) STRICT;
CREATE INDEX questionnaire_files_unit ON questionnaire_files(questionnaire_id, unit);
CREATE INDEX questionnaire_files_name ON questionnaire_files(stored_name);
CREATE INDEX questionnaire_files_backup ON questionnaire_files(next_backup_at) WHERE backed_up_at IS NULL AND deleted_at IS NULL;
