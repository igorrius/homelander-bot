-- Premises register, step 3: property (design §10, §13). Who owns each premise and in what share, powers of
-- attorney, and the documents that back them. File bytes live on the volume (DOCUMENTS_DIR), never here.
-- Additive only: nothing existing changes.

-- An owner party: a person or an organisation, maybe linked to a user of the system.
CREATE TABLE property_owners (
    id         INTEGER PRIMARY KEY,
    kind       TEXT NOT NULL CHECK (kind IN ('person', 'organisation')),
    name       TEXT NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    user_id    INTEGER REFERENCES users(id),
    notes      TEXT NOT NULL DEFAULT '',
    created_by INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
) STRICT;
CREATE INDEX property_owners_user ON property_owners(user_id);

-- An ownership: a share (num/den) of a premise from valid_from; valid_to is the day it ended (the next owner's
-- valid_from), NULL while current. Dates are YYYY-MM-DD.
CREATE TABLE ownerships (
    id            INTEGER PRIMARY KEY,
    premise_id    INTEGER NOT NULL REFERENCES premises(id),
    owner_id      INTEGER NOT NULL REFERENCES property_owners(id),
    share_num     INTEGER NOT NULL CHECK (share_num >= 1),
    share_den     INTEGER NOT NULL CHECK (share_den >= share_num AND share_den <= 10000),
    valid_from    TEXT NOT NULL,
    valid_to      TEXT CHECK (valid_to IS NULL OR valid_to >= valid_from),
    state         TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'verified', 'rejected')),
    verified_by   INTEGER REFERENCES users(id),
    verified_at   TEXT,
    reject_reason TEXT NOT NULL DEFAULT '',
    created_by    INTEGER REFERENCES users(id),
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
) STRICT;
CREATE INDEX ownerships_premise ON ownerships(premise_id);
CREATE INDEX ownerships_owner ON ownerships(owner_id);
CREATE INDEX ownerships_state ON ownerships(state, updated_at);

-- A power of attorney from an owner to a representative (a user, or a name), for a scope; valid_to is the last
-- day it acts (inclusive), NULL = no end.
CREATE TABLE powers_of_attorney (
    id            INTEGER PRIMARY KEY,
    premise_id    INTEGER NOT NULL REFERENCES premises(id),
    owner_id      INTEGER NOT NULL REFERENCES property_owners(id),
    rep_user_id   INTEGER REFERENCES users(id),
    rep_name      TEXT NOT NULL DEFAULT '',
    scope         TEXT NOT NULL CHECK (length(scope) BETWEEN 1 AND 500),
    valid_from    TEXT NOT NULL,
    valid_to      TEXT CHECK (valid_to IS NULL OR valid_to >= valid_from),
    state         TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'verified', 'rejected')),
    verified_by   INTEGER REFERENCES users(id),
    verified_at   TEXT,
    reject_reason TEXT NOT NULL DEFAULT '',
    created_by    INTEGER REFERENCES users(id),
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL,
    CHECK (rep_user_id IS NOT NULL OR rep_name <> '')
) STRICT;
CREATE INDEX poa_premise ON powers_of_attorney(premise_id);
CREATE INDEX poa_owner ON powers_of_attorney(owner_id);
CREATE INDEX poa_state ON powers_of_attorney(state, updated_at);

-- A scanned document of a premise. stored_name is the file in DOCUMENTS_DIR. A deleted document keeps its row
-- (the fact, who, when, why); its file is gone. backup_* track its one encrypted copy in S3 or Telegram.
CREATE TABLE property_documents (
    id              INTEGER PRIMARY KEY,
    premise_id      INTEGER NOT NULL REFERENCES premises(id),
    kind            TEXT NOT NULL CHECK (kind IN ('extract', 'contract', 'inheritance', 'poa', 'other')),
    file_name       TEXT NOT NULL,
    content_type    TEXT NOT NULL,
    size            INTEGER NOT NULL CHECK (size > 0),
    sha256          TEXT NOT NULL,
    stored_name     TEXT NOT NULL DEFAULT '',
    uploaded_by     INTEGER REFERENCES users(id),
    uploaded_at     TEXT NOT NULL,
    deleted_by      INTEGER REFERENCES users(id),
    deleted_at      TEXT,
    delete_reason   TEXT NOT NULL DEFAULT '',
    backup_name     TEXT NOT NULL DEFAULT '',
    backup_dest     TEXT NOT NULL DEFAULT '',
    backup_error    TEXT NOT NULL DEFAULT '',
    backed_up_at    TEXT,
    backup_attempts INTEGER NOT NULL DEFAULT 0,
    next_backup_at  TEXT
) STRICT;
CREATE INDEX property_documents_premise ON property_documents(premise_id);
CREATE INDEX property_documents_backup ON property_documents(next_backup_at) WHERE backed_up_at IS NULL AND deleted_at IS NULL;

-- Which records a document backs: exactly one of ownership_id and poa_id per row.
CREATE TABLE property_document_links (
    document_id  INTEGER NOT NULL REFERENCES property_documents(id),
    ownership_id INTEGER REFERENCES ownerships(id) ON DELETE CASCADE,
    poa_id       INTEGER REFERENCES powers_of_attorney(id) ON DELETE CASCADE,
    CHECK ((ownership_id IS NULL) <> (poa_id IS NULL))
) STRICT;
CREATE UNIQUE INDEX property_document_links_ownership ON property_document_links(document_id, ownership_id) WHERE ownership_id IS NOT NULL;
CREATE UNIQUE INDEX property_document_links_poa ON property_document_links(document_id, poa_id) WHERE poa_id IS NOT NULL;
CREATE INDEX property_document_links_o ON property_document_links(ownership_id);
CREATE INDEX property_document_links_p ON property_document_links(poa_id);
