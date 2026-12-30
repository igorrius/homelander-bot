-- The Documents module: the community's own papers (charter, estimates, reports) for everyone, residents or admins.
-- The files are in the one file store (table files, owner "documents"). A document keeps its code, the permanent link,
-- whatever is done to it; each file or outside link it had is an edition, and the current one is the published edition
-- with the latest published_at. An edition with no published_at is an agent's, waiting for an admin.
CREATE TABLE document_sections (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL,
    position   INTEGER NOT NULL
) STRICT;
CREATE TABLE community_documents (
    id          INTEGER PRIMARY KEY,
    code        TEXT    NOT NULL UNIQUE,
    section_id  INTEGER REFERENCES document_sections(id) ON DELETE SET NULL,
    title       TEXT    NOT NULL,
    description TEXT    NOT NULL DEFAULT '',
    doc_date    TEXT    NOT NULL DEFAULT '',
    visibility  TEXT    NOT NULL CHECK (visibility IN ('public', 'residents', 'admins')),
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL,
    deleted_at  TEXT
) STRICT;
CREATE INDEX community_documents_section ON community_documents(section_id);
CREATE TABLE document_editions (
    id           INTEGER PRIMARY KEY,
    document_id  INTEGER NOT NULL REFERENCES community_documents(id) ON DELETE CASCADE,
    file_id      INTEGER REFERENCES files(id),
    url          TEXT    NOT NULL DEFAULT '',
    added_at     TEXT    NOT NULL,
    published_at TEXT,
    deleted_at   TEXT,
    CHECK ((file_id IS NULL) = (url <> ''))
) STRICT;
CREATE INDEX document_editions_document ON document_editions(document_id);
CREATE INDEX document_editions_file ON document_editions(file_id);
