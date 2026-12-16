-- Qualified e-signatures, stage 1 (#464): documents for signature. An admin uploads a PDF and names the people who
-- must sign it; each signs it elsewhere (Diia, any КЕП) and uploads the signature; the server checks it. Additive only.

-- A document for signature. Its PDF is frozen: sha256 is the PDF's, kept here too so a signature is always checked
-- against the bytes people were shown.
CREATE TABLE sign_documents (
    id           INTEGER PRIMARY KEY,
    title        TEXT    NOT NULL,
    note         TEXT    NOT NULL DEFAULT '',
    state        TEXT    NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'signed', 'cancelled')),
    sha256       TEXT    NOT NULL,
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT    NOT NULL,
    completed_at TEXT,
    cancelled_at TEXT,
    cancelled_by INTEGER REFERENCES users(id) ON DELETE SET NULL
) STRICT;

-- The people who must sign. The list is frozen when the document is made (labels are expanded then); name is a copy
-- of the person's name at that time, kept when the account is erased (user_id becomes NULL).
CREATE TABLE sign_signers (
    id          INTEGER PRIMARY KEY,
    document_id INTEGER NOT NULL REFERENCES sign_documents(id) ON DELETE CASCADE,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    name        TEXT    NOT NULL,
    added_at    TEXT    NOT NULL
) STRICT;
CREATE UNIQUE INDEX sign_signers_person ON sign_signers(document_id, user_id);
CREATE INDEX sign_signers_user ON sign_signers(user_id);

-- The files: each document's PDF (kind 'document') and every uploaded signature (kind 'signature'). Backed up once,
-- encrypted, like the other stored files.
CREATE TABLE sign_files (
    id              INTEGER PRIMARY KEY,
    document_id     INTEGER NOT NULL REFERENCES sign_documents(id) ON DELETE CASCADE,
    kind            TEXT    NOT NULL CHECK (kind IN ('document', 'signature')),
    file_name       TEXT    NOT NULL,
    content_type    TEXT    NOT NULL,
    size            INTEGER NOT NULL CHECK (size > 0),
    sha256          TEXT    NOT NULL,
    stored_name     TEXT    NOT NULL DEFAULT '',
    uploaded_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_at     TEXT    NOT NULL,
    backup_name     TEXT    NOT NULL DEFAULT '',
    backup_dest     TEXT    NOT NULL DEFAULT '',
    backup_error    TEXT    NOT NULL DEFAULT '',
    backed_up_at    TEXT,
    backup_attempts INTEGER NOT NULL DEFAULT 0,
    next_backup_at  TEXT
) STRICT;
CREATE INDEX sign_files_document ON sign_files(document_id);
CREATE INDEX sign_files_backup ON sign_files(next_backup_at) WHERE backed_up_at IS NULL AND stored_name <> '';

-- An uploaded signature and what the check found. status: checking (the check could not finish, e.g. a revocation
-- server did not answer; it is tried again), confirm (valid, but the person's first: an admin confirms the certificate
-- is theirs), valid, rejected (reason says why). tax_hash is a keyed hash of the certificate's tax number, never the
-- number. report is the engine's validation report.
CREATE TABLE sign_signatures (
    id             INTEGER PRIMARY KEY,
    document_id    INTEGER NOT NULL REFERENCES sign_documents(id) ON DELETE CASCADE,
    signer_id      INTEGER NOT NULL REFERENCES sign_signers(id) ON DELETE CASCADE,
    file_id        INTEGER NOT NULL REFERENCES sign_files(id),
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
CREATE INDEX sign_signatures_document ON sign_signatures(document_id);
CREATE INDEX sign_signatures_signer ON sign_signatures(signer_id);
CREATE INDEX sign_signatures_due ON sign_signatures(next_check_at) WHERE status = 'checking';

-- Whose certificate a person signs with: the keyed hash of the tax number an admin confirmed on the person's first
-- signature. Later signatures must carry the same number; one number belongs to one person.
CREATE TABLE sign_identities (
    user_id      INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    tax_hash     TEXT    NOT NULL UNIQUE,
    cert_name    TEXT    NOT NULL,
    confirmed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    confirmed_at TEXT    NOT NULL
) STRICT;
