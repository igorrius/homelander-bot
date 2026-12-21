-- One file store, step 3 (#499): the five older kinds of private files (Property's documents, the projects' files,
-- questionnaire answers' files, requests' files and signature files) move into `files`. Each kind's table keeps
-- only what ties a file to its record and points at its file (file_id); a file's name, type, size, checksum, stored
-- name, uploader, deletion and backup state are in `files` only. The bytes stay where they are: a moved file keeps
-- its stored name (p…, q…, r…, s… or a bare id) and the name of its backup copy, so nothing is copied or backed up
-- again. owner is the kind ("property", "project", "questionnaire", "request", "sign").
--
-- Each kind's table is rebuilt with the same ids: a new table is filled, the old one dropped and the new one renamed.
-- The two tables that point at a kind's table (property_document_links, sign_signatures) are rebuilt with it, the
-- same way, so no row ever points at a missing one.

CREATE INDEX files_name ON files(stored_name);
ALTER TABLE files ADD COLUMN legacy TEXT;
CREATE INDEX files_legacy ON files(legacy);

-- Property's documents.
INSERT INTO files (owner, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, attached_at,
                   deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, legacy)
SELECT 'property', file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, uploaded_at,
       deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, 'pd:' || id
FROM property_documents ORDER BY id;
CREATE TABLE property_documents_new (
    id            INTEGER PRIMARY KEY,
    premise_id    INTEGER NOT NULL REFERENCES premises(id),
    kind          TEXT    NOT NULL CHECK (kind IN ('extract', 'contract', 'inheritance', 'poa', 'other')),
    file_id       INTEGER NOT NULL UNIQUE REFERENCES files(id),
    deleted_by    INTEGER REFERENCES users(id),
    delete_reason TEXT    NOT NULL DEFAULT ''
) STRICT;
INSERT INTO property_documents_new (id, premise_id, kind, file_id, deleted_by, delete_reason)
SELECT o.id, o.premise_id, o.kind, f.id, o.deleted_by, o.delete_reason
FROM property_documents o JOIN files f ON f.legacy = 'pd:' || o.id;
CREATE TABLE property_document_links_new (
    document_id  INTEGER NOT NULL REFERENCES property_documents_new(id),
    ownership_id INTEGER REFERENCES ownerships(id) ON DELETE CASCADE,
    poa_id       INTEGER REFERENCES powers_of_attorney(id) ON DELETE CASCADE,
    CHECK ((ownership_id IS NULL) <> (poa_id IS NULL))
) STRICT;
INSERT INTO property_document_links_new (document_id, ownership_id, poa_id)
SELECT document_id, ownership_id, poa_id FROM property_document_links;
DROP TABLE property_document_links;
DROP TABLE property_documents;
ALTER TABLE property_documents_new RENAME TO property_documents;
ALTER TABLE property_document_links_new RENAME TO property_document_links;
CREATE UNIQUE INDEX property_document_links_ownership ON property_document_links(document_id, ownership_id) WHERE ownership_id IS NOT NULL;
CREATE UNIQUE INDEX property_document_links_poa ON property_document_links(document_id, poa_id) WHERE poa_id IS NOT NULL;
CREATE INDEX property_document_links_o ON property_document_links(ownership_id);
CREATE INDEX property_document_links_p ON property_document_links(poa_id);
CREATE INDEX property_documents_premise ON property_documents(premise_id);

-- The projects' files.
INSERT INTO files (owner, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, attached_at,
                   deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, legacy)
SELECT 'project', file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, uploaded_at,
       deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, 'pf:' || id
FROM project_files ORDER BY id;
CREATE TABLE project_files_new (
    id            INTEGER PRIMARY KEY,
    project_id    INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    expense_id    INTEGER REFERENCES project_expenses(id) ON DELETE CASCADE,
    stage_id      INTEGER REFERENCES project_stages(id) ON DELETE CASCADE,
    file_id       INTEGER NOT NULL UNIQUE REFERENCES files(id),
    deleted_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    delete_reason TEXT    NOT NULL DEFAULT '',
    CHECK ((expense_id IS NULL) <> (stage_id IS NULL))
) STRICT;
INSERT INTO project_files_new (id, project_id, expense_id, stage_id, file_id, deleted_by, delete_reason)
SELECT o.id, o.project_id, o.expense_id, o.stage_id, f.id, o.deleted_by, o.delete_reason
FROM project_files o JOIN files f ON f.legacy = 'pf:' || o.id;
DROP TABLE project_files;
ALTER TABLE project_files_new RENAME TO project_files;
CREATE INDEX project_files_expense ON project_files(expense_id);
CREATE INDEX project_files_stage ON project_files(stage_id);
CREATE INDEX project_files_project ON project_files(project_id);

-- Questionnaire answers' files.
INSERT INTO files (owner, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, attached_at,
                   deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, legacy)
SELECT 'questionnaire', file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, uploaded_at,
       deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, 'qf:' || id
FROM questionnaire_files ORDER BY id;
CREATE TABLE questionnaire_files_new (
    id               INTEGER PRIMARY KEY,
    questionnaire_id INTEGER NOT NULL REFERENCES questionnaires(id) ON DELETE CASCADE,
    unit             TEXT    NOT NULL,
    file_id          INTEGER NOT NULL UNIQUE REFERENCES files(id)
) STRICT;
INSERT INTO questionnaire_files_new (id, questionnaire_id, unit, file_id)
SELECT o.id, o.questionnaire_id, o.unit, f.id
FROM questionnaire_files o JOIN files f ON f.legacy = 'qf:' || o.id;
DROP TABLE questionnaire_files;
ALTER TABLE questionnaire_files_new RENAME TO questionnaire_files;
CREATE INDEX questionnaire_files_unit ON questionnaire_files(questionnaire_id, unit);

-- Requests' files. An upload no entry took yet is not attached: the file store deletes it after a day.
INSERT INTO files (owner, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, attached_at,
                   deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, legacy)
SELECT 'request', file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at,
       CASE WHEN request_id IS NULL THEN NULL ELSE uploaded_at END,
       deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, 'rf:' || id
FROM request_files ORDER BY id;
CREATE TABLE request_files_new (
    id         INTEGER PRIMARY KEY,
    request_id INTEGER REFERENCES requests(id) ON DELETE CASCADE,
    entry_id   INTEGER REFERENCES request_entries(id) ON DELETE CASCADE,
    file_id    INTEGER NOT NULL UNIQUE REFERENCES files(id)
) STRICT;
INSERT INTO request_files_new (id, request_id, entry_id, file_id)
SELECT o.id, o.request_id, o.entry_id, f.id
FROM request_files o JOIN files f ON f.legacy = 'rf:' || o.id;
DROP TABLE request_files;
ALTER TABLE request_files_new RENAME TO request_files;
CREATE INDEX request_files_entry ON request_files(entry_id);
CREATE INDEX request_files_request ON request_files(request_id);

-- Signature files (signed documents and their signatures).
INSERT INTO files (owner, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, attached_at,
                   deleted_at, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, legacy)
SELECT 'sign', file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at, uploaded_at,
       NULL, backup_name, backup_dest, backup_error, backed_up_at, backup_attempts, next_backup_at, 'sf:' || id
FROM sign_files ORDER BY id;
CREATE TABLE sign_files_new (
    id          INTEGER PRIMARY KEY,
    document_id INTEGER NOT NULL REFERENCES sign_documents(id) ON DELETE CASCADE,
    kind        TEXT    NOT NULL CHECK (kind IN ('document', 'signature')),
    file_id     INTEGER NOT NULL UNIQUE REFERENCES files(id)
) STRICT;
INSERT INTO sign_files_new (id, document_id, kind, file_id)
SELECT o.id, o.document_id, o.kind, f.id
FROM sign_files o JOIN files f ON f.legacy = 'sf:' || o.id;
CREATE TABLE sign_signatures_new (
    id             INTEGER PRIMARY KEY,
    document_id    INTEGER NOT NULL REFERENCES sign_documents(id) ON DELETE CASCADE,
    signer_id      INTEGER NOT NULL REFERENCES sign_signers(id) ON DELETE CASCADE,
    file_id        INTEGER NOT NULL REFERENCES sign_files_new(id),
    status         TEXT    NOT NULL CHECK (status IN ('checking', 'confirm', 'valid', 'rejected')),
    reason         TEXT    NOT NULL DEFAULT '',
    detail         TEXT    NOT NULL DEFAULT '',
    format         TEXT    NOT NULL DEFAULT '',
    cert_name      TEXT    NOT NULL DEFAULT '',
    cert_issuer    TEXT    NOT NULL DEFAULT '',
    cert_serial    TEXT    NOT NULL DEFAULT '',
    qualified      INTEGER NOT NULL DEFAULT 0,
    qscd           INTEGER NOT NULL DEFAULT 0,
    signing_time   TEXT,
    tax_hash       TEXT    NOT NULL DEFAULT '',
    report         TEXT    NOT NULL DEFAULT '',
    uploaded_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_at    TEXT    NOT NULL,
    checked_at     TEXT,
    check_attempts INTEGER NOT NULL DEFAULT 0,
    next_check_at  TEXT,
    reviewed_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at    TEXT
) STRICT;
INSERT INTO sign_signatures_new SELECT * FROM sign_signatures;
DROP TABLE sign_signatures;
DROP TABLE sign_files;
ALTER TABLE sign_files_new RENAME TO sign_files;
ALTER TABLE sign_signatures_new RENAME TO sign_signatures;
CREATE INDEX sign_signatures_document ON sign_signatures(document_id);
CREATE INDEX sign_signatures_signer ON sign_signatures(signer_id);
CREATE INDEX sign_signatures_due ON sign_signatures(next_check_at) WHERE status = 'checking';
CREATE INDEX sign_files_document ON sign_files(document_id);

-- Stop here if a row did not move.
CREATE TABLE files_move_check (ok INTEGER NOT NULL CHECK (ok = 1)) STRICT;
INSERT INTO files_move_check SELECT (SELECT count(*) FROM files WHERE legacy IS NOT NULL) =
    (SELECT count(*) FROM property_documents) + (SELECT count(*) FROM project_files) +
    (SELECT count(*) FROM questionnaire_files) + (SELECT count(*) FROM request_files) + (SELECT count(*) FROM sign_files);
DROP TABLE files_move_check;

DROP INDEX files_legacy;
ALTER TABLE files DROP COLUMN legacy;
