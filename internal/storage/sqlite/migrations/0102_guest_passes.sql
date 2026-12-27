-- Guest passes (#412, stage 2): a resident or an admin lets someone use some modules' actions for a while. A type says
-- what a pass gives, who may issue it and its limits; a pass is one link for one person. Additive only.
CREATE TABLE guest_pass_types (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    name          TEXT NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    enabled       INTEGER NOT NULL DEFAULT 1,
    by_residents  INTEGER NOT NULL DEFAULT 0, -- every resident may issue it
    max_active    INTEGER NOT NULL,           -- live passes of one issuer
    max_hours     INTEGER NOT NULL,
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
CREATE TABLE guest_pass_type_permissions (
    type_id    INTEGER NOT NULL REFERENCES guest_pass_types(id) ON DELETE CASCADE,
    permission TEXT NOT NULL,
    PRIMARY KEY (type_id, permission)
) WITHOUT ROWID;
CREATE TABLE guest_pass_type_roles (
    type_id INTEGER NOT NULL REFERENCES guest_pass_types(id) ON DELETE CASCADE,
    role_id INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (type_id, role_id)
) WITHOUT ROWID;
CREATE INDEX guest_pass_type_roles_role ON guest_pass_type_roles(role_id);
CREATE TABLE guest_pass_type_statuses (
    type_id   INTEGER NOT NULL REFERENCES guest_pass_types(id) ON DELETE CASCADE,
    status_id INTEGER NOT NULL REFERENCES residency_statuses(id) ON DELETE CASCADE,
    PRIMARY KEY (type_id, status_id)
) WITHOUT ROWID;
CREATE INDEX guest_pass_type_statuses_status ON guest_pass_type_statuses(status_id);

CREATE TABLE guest_passes (
    id               INTEGER PRIMARY KEY AUTOINCREMENT,
    type_id          INTEGER REFERENCES guest_pass_types(id) ON DELETE SET NULL,
    type_name        TEXT NOT NULL,
    issued_by        INTEGER NOT NULL REFERENCES users(id),
    note             TEXT NOT NULL DEFAULT '', -- the issuer's own words for whom it is
    phone            TEXT NOT NULL DEFAULT '', -- '' = whoever opens the link first
    code_hash        BLOB NOT NULL UNIQUE,
    status           TEXT NOT NULL CHECK (status IN ('open', 'accepted', 'ended')),
    created_at       TEXT NOT NULL,
    starts_at        TEXT NOT NULL,
    ends_at          TEXT NOT NULL,
    accepted_user_id INTEGER REFERENCES users(id),
    accepted_at      TEXT,
    begun            INTEGER NOT NULL DEFAULT 0, -- the guest's menu was refreshed when it started
    ended_at         TEXT,
    end_reason       TEXT NOT NULL DEFAULT ''
);
CREATE INDEX guest_passes_issuer ON guest_passes(issued_by);
CREATE INDEX guest_passes_guest ON guest_passes(accepted_user_id) WHERE accepted_user_id IS NOT NULL;
CREATE INDEX guest_passes_live ON guest_passes(ends_at) WHERE status <> 'ended';
CREATE INDEX guest_passes_type ON guest_passes(type_id);

-- The messenger account that opened a pass link and has yet to share its phone.
CREATE TABLE guest_pass_claims (
    channel_type TEXT NOT NULL,
    external_id  TEXT NOT NULL,
    pass_id      INTEGER NOT NULL REFERENCES guest_passes(id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    PRIMARY KEY (channel_type, external_id)
);
