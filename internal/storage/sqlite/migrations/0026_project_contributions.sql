-- Projects module, step 2 (projects design §5): contributions to a collection. Additive only.

-- A contribution from a premise or another source (exactly one), always on a stage (the project's hidden stage
-- when it has no stages). amount is in minor units, day is YYYY-MM-DD. A resident's "I contributed" starts
-- pending; one the team records is confirmed at once. Withdrawn, rejected and cancelled rows stay for history.
-- A premise with contributions cannot be deleted from the stock (no ON DELETE), like Property's records.
CREATE TABLE project_contributions (
    id           INTEGER PRIMARY KEY,
    project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    stage_id     INTEGER NOT NULL REFERENCES project_stages(id) ON DELETE CASCADE,
    premise_id   INTEGER REFERENCES premises(id),
    other_name   TEXT    NOT NULL DEFAULT '',
    amount       INTEGER NOT NULL CHECK (amount > 0),
    day          TEXT    NOT NULL,
    way          TEXT    NOT NULL CHECK (way IN ('jar', 'account', 'cash', 'other')),
    note         TEXT    NOT NULL DEFAULT '',
    state        TEXT    NOT NULL CHECK (state IN ('pending', 'confirmed', 'rejected', 'withdrawn', 'cancelled')),
    reason       TEXT    NOT NULL DEFAULT '',
    origin       TEXT    NOT NULL CHECK (origin IN ('resident', 'team')),
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    confirmed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT    NOT NULL,
    decided_at   TEXT,
    updated_at   TEXT    NOT NULL,
    CHECK ((premise_id IS NULL) <> (other_name = ''))
) STRICT;
CREATE INDEX project_contributions_project ON project_contributions(project_id, state);
CREATE INDEX project_contributions_stage ON project_contributions(stage_id, state);
CREATE INDEX project_contributions_premise ON project_contributions(premise_id);
CREATE INDEX project_contributions_creator ON project_contributions(created_by, state);

-- Every version of a contribution: what happened, who, when, why, and the fields as they became.
CREATE TABLE project_contribution_history (
    id              INTEGER PRIMARY KEY,
    contribution_id INTEGER NOT NULL REFERENCES project_contributions(id) ON DELETE CASCADE,
    at              TEXT    NOT NULL,
    by_user         INTEGER REFERENCES users(id) ON DELETE SET NULL,
    action          TEXT    NOT NULL,
    snapshot        TEXT    NOT NULL CHECK (json_valid(snapshot)),
    reason          TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX project_contribution_history_of ON project_contribution_history(contribution_id, id);

-- The team's bot messages about a pending contribution, so a decision edits every one of them.
CREATE TABLE project_contribution_messages (
    contribution_id INTEGER NOT NULL REFERENCES project_contributions(id) ON DELETE CASCADE,
    messenger       TEXT    NOT NULL,
    chat_id         TEXT    NOT NULL,
    message_id      TEXT    NOT NULL,
    user_id         INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at      TEXT    NOT NULL,
    PRIMARY KEY (messenger, chat_id, message_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX project_contribution_messages_of ON project_contribution_messages(contribution_id);

-- The bot waits for a team member's reason to reject a contribution: their next private text until `until`.
CREATE TABLE project_reason_waits (
    messenger       TEXT    NOT NULL,
    external_id     TEXT    NOT NULL,
    contribution_id INTEGER NOT NULL REFERENCES project_contributions(id) ON DELETE CASCADE,
    chat_id         TEXT    NOT NULL,
    message_id      TEXT    NOT NULL,
    until           TEXT    NOT NULL,
    PRIMARY KEY (messenger, external_id)
) STRICT, WITHOUT ROWID;
