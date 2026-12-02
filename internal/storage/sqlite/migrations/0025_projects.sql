-- Projects module, step 1 (projects design §12): projects, their scope, team, linked polls and stages.
-- Additive only. Contributions and expenses (steps 2–3) will point at a stage.

-- A project. published_at NULL = a draft, seen only by admins and its team. Dates are YYYY-MM-DD.
-- pay_ways is a JSON list of {kind, url, recipient, iban, purpose, text}.
CREATE TABLE projects (
    id                INTEGER PRIMARY KEY,
    title             TEXT NOT NULL CHECK (title <> ''),
    summary           TEXT NOT NULL DEFAULT '',
    description       TEXT NOT NULL DEFAULT '',
    cover_asset_id    INTEGER REFERENCES assets(id) ON DELETE SET NULL,
    status            TEXT NOT NULL DEFAULT 'idea'
                      CHECK (status IN ('idea', 'preparation', 'execution', 'done', 'cancelled')),
    scope             TEXT NOT NULL DEFAULT 'community' CHECK (scope IN ('community', 'houses', 'entrances')),
    premise_types     TEXT NOT NULL DEFAULT '["apartment","nonresidential"]' CHECK (json_valid(premise_types)),
    planned_start     TEXT,
    planned_end       TEXT,
    actual_end        TEXT,
    pay_ways          TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(pay_ways)),
    show_contributors INTEGER NOT NULL DEFAULT 0 CHECK (show_contributors IN (0, 1)),
    show_expenses     INTEGER NOT NULL DEFAULT 0 CHECK (show_expenses IN (0, 1)),
    show_on_site      INTEGER NOT NULL DEFAULT 1 CHECK (show_on_site IN (0, 1)),
    site_page         TEXT NOT NULL DEFAULT '',
    published_at      TEXT,
    created_by        INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_by        INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at        TEXT NOT NULL,
    updated_at        TEXT NOT NULL
) STRICT;
CREATE INDEX projects_status ON projects(status, id);

-- The houses of a project whose scope is "houses".
CREATE TABLE project_houses (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    house_id   INTEGER NOT NULL REFERENCES houses(id) ON DELETE CASCADE,
    PRIMARY KEY (project_id, house_id)
) STRICT, WITHOUT ROWID;

-- The entrances of a project whose scope is "entrances" (from any houses).
CREATE TABLE project_entrances (
    project_id  INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    entrance_id INTEGER NOT NULL REFERENCES entrances(id) ON DELETE CASCADE,
    PRIMARY KEY (project_id, entrance_id)
) STRICT, WITHOUT ROWID;

-- Polls shown on the project's page ("Do we do it?"), in the order they were linked.
CREATE TABLE project_polls (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    poll_id    INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    PRIMARY KEY (project_id, poll_id)
) STRICT, WITHOUT ROWID;

-- The people who run a project and what each may do: money, work, manage ("Project").
CREATE TABLE project_team (
    project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    money      INTEGER NOT NULL DEFAULT 0 CHECK (money IN (0, 1)),
    work       INTEGER NOT NULL DEFAULT 0 CHECK (work IN (0, 1)),
    manage     INTEGER NOT NULL DEFAULT 0 CHECK (manage IN (0, 1)),
    added_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    added_at   TEXT NOT NULL,
    PRIMARY KEY (project_id, user_id),
    CHECK (money + work + manage > 0)
) STRICT, WITHOUT ROWID;
CREATE INDEX project_team_user ON project_team(user_id);

-- A project's stages. A project without stages has exactly one hidden stage, so its collection
-- (and later its contributions and expenses) still live on a stage. target is in minor units.
CREATE TABLE project_stages (
    id              INTEGER PRIMARY KEY,
    project_id      INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    position        INTEGER NOT NULL,
    hidden          INTEGER NOT NULL DEFAULT 0 CHECK (hidden IN (0, 1)),
    title           TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'idea'
                    CHECK (status IN ('idea', 'preparation', 'execution', 'done', 'cancelled')),
    target          INTEGER CHECK (target IS NULL OR target > 0),
    collection_open INTEGER NOT NULL DEFAULT 0 CHECK (collection_open IN (0, 1)),
    suggest         TEXT NOT NULL DEFAULT 'none' CHECK (suggest IN ('none', 'equal', 'area')),
    created_at      TEXT NOT NULL,
    updated_at      TEXT NOT NULL,
    CHECK (hidden = 1 OR title <> '')
) STRICT;
CREATE INDEX project_stages_project ON project_stages(project_id, position);
CREATE UNIQUE INDEX project_stages_one_hidden ON project_stages(project_id) WHERE hidden = 1;
-- One open collection per project at a time (owner's decision).
CREATE UNIQUE INDEX project_stages_one_open ON project_stages(project_id) WHERE collection_open = 1;
