-- General meetings (#109, #463), stage 1: a meeting with its agenda and voting settings, the voting sheet drawn from
-- them, and the list of voters with what each vote weighs. Additive only.

-- A meeting. settings is JSON: the answers' words, one sheet per premise or per owner, whose area counts, who sees the
-- results. rev grows with every save, so two editors never overwrite each other. Starting the voting freezes
-- everything here; total_area is then the area of all voting premises, in hundredths of m²,
-- and premises how many they are.
CREATE TABLE meetings (
    id            INTEGER PRIMARY KEY,
    title         TEXT    NOT NULL,
    organisation  TEXT    NOT NULL DEFAULT '',
    held_on       TEXT    NOT NULL DEFAULT '',
    held_at       TEXT    NOT NULL DEFAULT '',
    place         TEXT    NOT NULL DEFAULT '',
    survey_from   TEXT    NOT NULL DEFAULT '',
    survey_to     TEXT    NOT NULL DEFAULT '',
    intro         TEXT    NOT NULL DEFAULT '',
    surveyor      TEXT    NOT NULL DEFAULT '',
    state         TEXT    NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'open', 'cancelled')),
    settings      TEXT    NOT NULL DEFAULT '{}',
    rev           INTEGER NOT NULL DEFAULT 1,
    total_area    INTEGER,
    premises      INTEGER,
    created_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL,
    started_by    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    started_at    TEXT,
    cancelled_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    cancelled_at  TEXT,
    cancel_reason TEXT    NOT NULL DEFAULT ''
) STRICT;

-- The agenda. A question's number is its place in it. on_sheet 0: decided at the meeting itself, so it keeps its number
-- but is not on the sheet. withdrawn: on the sheet with a note instead of a vote. majority is in whole percent.
CREATE TABLE meeting_questions (
    id         INTEGER PRIMARY KEY,
    meeting_id INTEGER NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    title      TEXT    NOT NULL DEFAULT '',
    resolution TEXT    NOT NULL DEFAULT '',
    counting   TEXT    NOT NULL DEFAULT 'area' CHECK (counting IN ('area', 'owner')),
    majority   INTEGER NOT NULL DEFAULT 50 CHECK (majority BETWEEN 50 AND 99),
    on_sheet   INTEGER NOT NULL DEFAULT 1,
    withdrawn  INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX meeting_questions_meeting ON meeting_questions(meeting_id, position);

-- The files of a question (an estimate, a report), files of the file store (owner "meeting").
CREATE TABLE meeting_files (
    file_id     INTEGER PRIMARY KEY REFERENCES files(id),
    question_id INTEGER NOT NULL REFERENCES meeting_questions(id) ON DELETE CASCADE
) STRICT;
CREATE INDEX meeting_files_question ON meeting_files(question_id);

-- The voters as they were when the voting started: one row per confirmed ownership. ownership_id, owner_id and
-- premise_id say where the row came from; the rest are copies, so a later change of the register changes no vote.
-- area is the premise's, in hundredths of m²; the vote weighs area * share_num / share_den. fields is JSON of what the
-- sheet prints about the papers.
CREATE TABLE meeting_voters (
    meeting_id   INTEGER NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    ownership_id INTEGER NOT NULL,
    owner_id     INTEGER NOT NULL,
    premise_id   INTEGER NOT NULL,
    owner_name   TEXT    NOT NULL,
    house        TEXT    NOT NULL DEFAULT '',
    number       TEXT    NOT NULL,
    type         TEXT    NOT NULL,
    sort_key     TEXT    NOT NULL DEFAULT '',
    area         INTEGER NOT NULL,
    share_num    INTEGER NOT NULL,
    share_den    INTEGER NOT NULL,
    rep_name     TEXT    NOT NULL DEFAULT '',
    rep_from     TEXT    NOT NULL DEFAULT '',
    rep_to       TEXT    NOT NULL DEFAULT '',
    fields       TEXT    NOT NULL DEFAULT '[]',
    PRIMARY KEY (meeting_id, ownership_id)
) STRICT, WITHOUT ROWID;
