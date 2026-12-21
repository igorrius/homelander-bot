-- One file store (#499): photos and PDFs of every feature in one table, named by their owner ("module:<code>" first;
-- the older kinds move here later). The bytes are in the documents folder (DOCUMENTS_DIR) as f<id>-<sha256[:16]>.<ext>,
-- each backed up once, encrypted. An upload nothing took (attached_at NULL) is deleted after a day; an attached file
-- lives until its owner deletes it. Additive only.
CREATE TABLE files (
    id              INTEGER PRIMARY KEY,
    owner           TEXT    NOT NULL,
    file_name       TEXT    NOT NULL,
    content_type    TEXT    NOT NULL,
    size            INTEGER NOT NULL CHECK (size > 0),
    sha256          TEXT    NOT NULL,
    stored_name     TEXT    NOT NULL DEFAULT '',
    uploaded_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_at     TEXT    NOT NULL,
    attached_at     TEXT,
    deleted_at      TEXT,
    backup_name     TEXT    NOT NULL DEFAULT '',
    backup_dest     TEXT    NOT NULL DEFAULT '',
    backup_error    TEXT    NOT NULL DEFAULT '',
    backed_up_at    TEXT,
    backup_attempts INTEGER NOT NULL DEFAULT 0,
    next_backup_at  TEXT
) STRICT;
CREATE INDEX files_owner ON files(owner, id) WHERE deleted_at IS NULL;
CREATE INDEX files_orphans ON files(uploaded_at) WHERE attached_at IS NULL AND deleted_at IS NULL;
CREATE INDEX files_backup ON files(next_backup_at) WHERE backed_up_at IS NULL AND deleted_at IS NULL AND attached_at IS NOT NULL;
