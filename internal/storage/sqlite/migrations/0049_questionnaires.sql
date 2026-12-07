-- Questionnaires (#284): forms residents or premises fill in. The form (pages, questions, conditions) is one JSON
-- document, validated by the service; scope lists are JSON arrays of ids, as in polls. Additive only.
CREATE TABLE questionnaires (
    id               INTEGER PRIMARY KEY,
    title            TEXT NOT NULL,
    description      TEXT NOT NULL DEFAULT '',
    schema           TEXT NOT NULL DEFAULT '{"pages":[]}' CHECK (json_valid(schema)),
    audience         TEXT NOT NULL CHECK (audience IN ('premise', 'person', 'labels')),
    houses           TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(houses)),
    entrances        TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(entrances)),
    statuses         TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(statuses)),
    premise_types    TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(premise_types)),
    target_labels    TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(target_labels)),
    labels           TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(labels)),
    allow_edit       INTEGER NOT NULL DEFAULT 1 CHECK (allow_edit IN (0, 1)),
    results_visible  INTEGER NOT NULL DEFAULT 0 CHECK (results_visible IN (0, 1)),
    ends_at          TEXT,
    state            TEXT NOT NULL CHECK (state IN ('draft', 'open', 'closed', 'cancelled')),
    published_at     TEXT,
    closed_at        TEXT,
    cancel_reason    TEXT NOT NULL DEFAULT '',
    created_by       INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_by       INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL
) STRICT;
CREATE INDEX questionnaires_due ON questionnaires(ends_at) WHERE state = 'open' AND ends_at IS NOT NULL;

-- One response per unit: "p<premise>" or "u<user>". answers maps question ids to answers.
CREATE TABLE questionnaire_responses (
    id               INTEGER PRIMARY KEY,
    questionnaire_id INTEGER NOT NULL REFERENCES questionnaires(id) ON DELETE CASCADE,
    unit             TEXT NOT NULL,
    premise_id       INTEGER REFERENCES premises(id) ON DELETE SET NULL,
    answers          TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(answers)),
    state            TEXT NOT NULL CHECK (state IN ('draft', 'submitted')),
    by_user          INTEGER REFERENCES users(id) ON DELETE SET NULL,
    via              TEXT NOT NULL DEFAULT '',
    created_at       TEXT NOT NULL,
    updated_at       TEXT NOT NULL,
    submitted_at     TEXT,
    UNIQUE (questionnaire_id, unit)
) STRICT;
