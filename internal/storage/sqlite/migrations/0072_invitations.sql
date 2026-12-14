-- Invitations (roles and access, spec §6): an administrator invites a person who is not a resident. Only new
-- tables; no existing row changes. The code is stored only hashed (HashSecret). Premises and statuses an
-- invitation names cascade away with them, so an invitation never blocks a change to the housing stock.

CREATE TABLE invitations (
    id               INTEGER PRIMARY KEY,
    code_hash        BLOB NOT NULL UNIQUE,
    first_name       TEXT NOT NULL,
    last_name        TEXT NOT NULL DEFAULT '',
    phone            TEXT,
    created_by       INTEGER NOT NULL REFERENCES users(id),
    created_at       TEXT NOT NULL,
    expires_at       TEXT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'accepted', 'revoked', 'expired')),
    closed_at        TEXT,
    accepted_user_id INTEGER REFERENCES users(id)
) STRICT;
CREATE INDEX invitations_open ON invitations(status, expires_at);

CREATE TABLE invitation_roles (
    invitation_id INTEGER NOT NULL REFERENCES invitations(id) ON DELETE CASCADE,
    role_id       INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    PRIMARY KEY (invitation_id, role_id)
) STRICT;
CREATE INDEX invitation_roles_role ON invitation_roles(role_id);

CREATE TABLE invitation_premises (
    invitation_id INTEGER NOT NULL REFERENCES invitations(id) ON DELETE CASCADE,
    premise_id    INTEGER NOT NULL REFERENCES premises(id) ON DELETE CASCADE,
    status_id     INTEGER NOT NULL REFERENCES residency_statuses(id) ON DELETE CASCADE,
    PRIMARY KEY (invitation_id, premise_id)
) STRICT;
CREATE INDEX invitation_premises_premise ON invitation_premises(premise_id);
CREATE INDEX invitation_premises_status ON invitation_premises(status_id);

-- A messenger account that opened an invitation link and is asked for its phone: one claim per account.
CREATE TABLE invitation_claims (
    channel_type  TEXT NOT NULL,
    external_id   TEXT NOT NULL,
    invitation_id INTEGER NOT NULL REFERENCES invitations(id) ON DELETE CASCADE,
    created_at    TEXT NOT NULL,
    PRIMARY KEY (channel_type, external_id)
) STRICT;
CREATE INDEX invitation_claims_invitation ON invitation_claims(invitation_id);
