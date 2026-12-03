-- Personal data consent: the community's rules (versioned), the texts people agree to (versioned,
-- frozen once published) and an append-only log of consent events with a snapshot of the rule each
-- was given under.

CREATE TABLE privacy_rulesets (
    id           INTEGER PRIMARY KEY,
    version      INTEGER NOT NULL UNIQUE,
    source_pack  TEXT NOT NULL DEFAULT '',
    pack_version TEXT NOT NULL DEFAULT '',
    controller   TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(controller)),
    rules        TEXT NOT NULL CHECK (json_valid(rules)),
    state        TEXT NOT NULL CHECK (state IN ('draft', 'published', 'superseded')),
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    -- NULL with state 'published': the system published the built-in default, no admin did
    published_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    published_at TEXT
) STRICT;
CREATE UNIQUE INDEX privacy_rulesets_one_published ON privacy_rulesets(state) WHERE state = 'published';
-- an admin edits one draft at a time
CREATE UNIQUE INDEX privacy_rulesets_one_draft ON privacy_rulesets(state) WHERE state = 'draft';

CREATE TABLE privacy_documents (
    id           INTEGER PRIMARY KEY,
    ruleset_id   INTEGER NOT NULL REFERENCES privacy_rulesets(id),
    kind         TEXT NOT NULL CHECK (kind IN ('consent', 'attestation', 'policy', 'notice')),
    purpose      TEXT NOT NULL DEFAULT '',
    locale       TEXT NOT NULL,
    version      INTEGER NOT NULL,
    body         TEXT NOT NULL,
    sha256       TEXT NOT NULL,
    material     INTEGER NOT NULL DEFAULT 0 CHECK (material IN (0, 1)),
    state        TEXT NOT NULL CHECK (state IN ('draft', 'published', 'superseded')),
    -- the admin who wrote it by hand; NULL when it was rendered from a pack
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT NOT NULL,
    published_at TEXT,
    UNIQUE (kind, purpose, locale, version)
) STRICT;
CREATE UNIQUE INDEX privacy_documents_one_published ON privacy_documents(kind, purpose, locale) WHERE state = 'published';
CREATE UNIQUE INDEX privacy_documents_one_draft ON privacy_documents(kind, purpose, locale) WHERE state = 'draft';
CREATE INDEX privacy_documents_published_at ON privacy_documents(kind, purpose, published_at) WHERE state <> 'draft';

CREATE TABLE consent_events (
    id          INTEGER PRIMARY KEY,
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    -- who it is before they are a user (an application), or after they were anonymized
    subject_ref TEXT NOT NULL DEFAULT '',
    purpose     TEXT NOT NULL,
    action      TEXT NOT NULL CHECK (action IN ('given', 'withdrawn', 'expired', 'attested')),
    document_id INTEGER REFERENCES privacy_documents(id),
    rule        TEXT NOT NULL CHECK (json_valid(rule)),
    ruleset_id  INTEGER NOT NULL REFERENCES privacy_rulesets(id),
    target      TEXT NOT NULL DEFAULT '',
    via         TEXT NOT NULL CHECK (via IN ('web', 'bot', 'paper', 'import')),
    by_user     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    evidence    TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(evidence)),
    at          TEXT NOT NULL
) STRICT;
CREATE INDEX consent_events_user ON consent_events(user_id, purpose, id);
CREATE INDEX consent_events_subject ON consent_events(subject_ref, purpose, id) WHERE subject_ref <> '';
CREATE INDEX consent_events_purpose ON consent_events(purpose, action);

-- A withdrawn or expired consent whose data was handled (deleted or anonymized) after its retention.
CREATE TABLE consent_handled (
    event_id   INTEGER PRIMARY KEY REFERENCES consent_events(id),
    mode       TEXT NOT NULL,
    handled_at TEXT NOT NULL
) STRICT;
