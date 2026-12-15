-- Requests and dispatch, stage 1 (spec 2026-12-15, epic #445): the catalog (categories with their teams,
-- urgencies), requests, their timeline (public and team entries), "me too" followers and files. The bytes of files
-- are in the documents folder as r<id>-<sha256[:16]>.<ext>, backed up once, encrypted. Additive only.
CREATE TABLE request_urgencies (
    id       INTEGER PRIMARY KEY,
    name     TEXT    NOT NULL,
    color    TEXT    NOT NULL DEFAULT 'gray',
    position INTEGER NOT NULL DEFAULT 0,
    archived INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE request_categories (
    id                 INTEGER PRIMARY KEY,
    name               TEXT    NOT NULL,
    icon               TEXT    NOT NULL DEFAULT 'other',
    default_urgency_id INTEGER REFERENCES request_urgencies(id) ON DELETE SET NULL,
    residents_may_file INTEGER NOT NULL DEFAULT 1,
    process            TEXT    NOT NULL DEFAULT 'basic',
    position           INTEGER NOT NULL DEFAULT 0,
    archived           INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE request_category_roles (
    category_id INTEGER NOT NULL REFERENCES request_categories(id) ON DELETE CASCADE,
    role_id     INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (category_id, role_id)
) STRICT;

CREATE TABLE requests (
    id                INTEGER PRIMARY KEY,
    number            INTEGER NOT NULL UNIQUE,
    title             TEXT    NOT NULL,
    category_id       INTEGER NOT NULL REFERENCES request_categories(id),
    urgency_id        INTEGER NOT NULL REFERENCES request_urgencies(id),
    scope             TEXT    NOT NULL CHECK (scope IN ('premise', 'entrance', 'house', 'community')),
    premise_id        INTEGER REFERENCES premises(id) ON DELETE SET NULL,
    entrance_id       INTEGER REFERENCES entrances(id) ON DELETE SET NULL,
    house_id          INTEGER REFERENCES houses(id) ON DELETE SET NULL,
    place_text        TEXT    NOT NULL DEFAULT '',
    author_user_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    author_module     TEXT    NOT NULL DEFAULT '',
    on_behalf_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    caller_name       TEXT    NOT NULL DEFAULT '',
    caller_phone      TEXT    NOT NULL DEFAULT '',
    source            TEXT    NOT NULL,
    process           TEXT    NOT NULL,
    state             TEXT    NOT NULL,
    created_at        TEXT    NOT NULL,
    updated_at        TEXT    NOT NULL,
    closed_at         TEXT
) STRICT;
CREATE INDEX requests_state ON requests(closed_at, state);
CREATE INDEX requests_author ON requests(author_user_id, created_at);
CREATE INDEX requests_premise ON requests(premise_id);
CREATE INDEX requests_entrance ON requests(entrance_id);

CREATE TABLE request_assignees (
    request_id INTEGER NOT NULL REFERENCES requests(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (request_id, user_id)
) STRICT;
CREATE INDEX request_assignees_user ON request_assignees(user_id);

CREATE TABLE request_entries (
    id             INTEGER PRIMARY KEY,
    request_id     INTEGER NOT NULL REFERENCES requests(id) ON DELETE CASCADE,
    kind           TEXT    NOT NULL,
    public         INTEGER NOT NULL DEFAULT 0,
    author_user_id INTEGER REFERENCES users(id) ON DELETE SET NULL,
    author_module  TEXT    NOT NULL DEFAULT '',
    text           TEXT    NOT NULL DEFAULT '',
    data           TEXT    NOT NULL DEFAULT '{}',
    created_at     TEXT    NOT NULL,
    erased_at      TEXT
) STRICT;
CREATE INDEX request_entries_request ON request_entries(request_id, id);
CREATE INDEX request_entries_author ON request_entries(author_user_id);

CREATE TABLE request_followers (
    request_id INTEGER NOT NULL REFERENCES requests(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (request_id, user_id)
) STRICT;

CREATE TABLE request_files (
    id              INTEGER PRIMARY KEY,
    request_id      INTEGER REFERENCES requests(id) ON DELETE CASCADE,
    entry_id        INTEGER REFERENCES request_entries(id) ON DELETE CASCADE,
    file_name       TEXT    NOT NULL,
    content_type    TEXT    NOT NULL,
    size            INTEGER NOT NULL CHECK (size > 0),
    sha256          TEXT    NOT NULL,
    stored_name     TEXT    NOT NULL DEFAULT '',
    uploaded_by     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    uploaded_at     TEXT    NOT NULL,
    deleted_at      TEXT,
    backup_name     TEXT    NOT NULL DEFAULT '',
    backup_dest     TEXT    NOT NULL DEFAULT '',
    backup_error    TEXT    NOT NULL DEFAULT '',
    backed_up_at    TEXT,
    backup_attempts INTEGER NOT NULL DEFAULT 0,
    next_backup_at  TEXT
) STRICT;
CREATE INDEX request_files_entry ON request_files(entry_id);
CREATE INDEX request_files_name ON request_files(stored_name);
CREATE INDEX request_files_orphans ON request_files(uploaded_at) WHERE request_id IS NULL AND deleted_at IS NULL;
CREATE INDEX request_files_backup ON request_files(next_backup_at) WHERE backed_up_at IS NULL AND deleted_at IS NULL AND request_id IS NOT NULL;
