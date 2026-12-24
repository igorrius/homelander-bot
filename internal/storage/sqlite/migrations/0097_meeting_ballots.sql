-- General meetings (#109), stage 2: votes given on paper sheets and at the meeting itself, and closing a voting.
-- Additive only.

-- closed_at: the count is final. state stays 'open' under it (the column's CHECK predates closing) and the code reads
-- the two as "closed". owners_total is how many co-owners there are, for the questions counted one owner, one vote.
ALTER TABLE meetings ADD COLUMN closed_by INTEGER REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE meetings ADD COLUMN closed_at TEXT;
ALTER TABLE meetings ADD COLUMN owners_total INTEGER CHECK (owners_total > 0);

-- The premises that vote, as they were when the voting started. area is in hundredths of m².
CREATE TABLE meeting_premises (
    meeting_id INTEGER NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    premise_id INTEGER NOT NULL,
    house      TEXT    NOT NULL DEFAULT '',
    number     TEXT    NOT NULL,
    type       TEXT    NOT NULL,
    sort_key   TEXT    NOT NULL DEFAULT '',
    area       INTEGER NOT NULL,
    PRIMARY KEY (meeting_id, premise_id)
) STRICT, WITHOUT ROWID;

-- What one voter answered: on a signed sheet, or at the meeting itself. invalid is a reason code: the sheet is kept and
-- not counted. An annulled one is kept too: nothing here is ever deleted or rewritten. signer is the representative who
-- signed ('' for the owner); document is what the board checked when the owner is not in the list of voters.
CREATE TABLE meeting_ballots (
    id           INTEGER PRIMARY KEY,
    meeting_id   INTEGER NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    way          TEXT    NOT NULL CHECK (way IN ('sheet', 'meeting')),
    signed_on    TEXT    NOT NULL DEFAULT '',
    signer       TEXT    NOT NULL DEFAULT '',
    document     TEXT    NOT NULL DEFAULT '',
    invalid      TEXT    NOT NULL DEFAULT '',
    note         TEXT    NOT NULL DEFAULT '',
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT    NOT NULL,
    annulled_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    annulled_at  TEXT,
    annul_reason TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX meeting_ballots_meeting ON meeting_ballots(meeting_id, id);

-- The shares a ballot votes with, copied: a later change of the register changes no vote. ownership_id and owner_id are
-- NULL for an owner who is not in the list of voters.
CREATE TABLE meeting_ballot_shares (
    ballot_id    INTEGER NOT NULL REFERENCES meeting_ballots(id) ON DELETE CASCADE,
    position     INTEGER NOT NULL,
    ownership_id INTEGER,
    owner_id     INTEGER,
    premise_id   INTEGER NOT NULL,
    owner_name   TEXT    NOT NULL,
    house        TEXT    NOT NULL DEFAULT '',
    number       TEXT    NOT NULL,
    type         TEXT    NOT NULL,
    area         INTEGER NOT NULL,
    share_num    INTEGER NOT NULL,
    share_den    INTEGER NOT NULL,
    PRIMARY KEY (ballot_id, position)
) STRICT, WITHOUT ROWID;

CREATE TABLE meeting_ballot_answers (
    ballot_id   INTEGER NOT NULL REFERENCES meeting_ballots(id) ON DELETE CASCADE,
    question_id INTEGER NOT NULL REFERENCES meeting_questions(id) ON DELETE CASCADE,
    answer      TEXT    NOT NULL CHECK (answer IN ('for', 'against', 'abstain')),
    PRIMARY KEY (ballot_id, question_id)
) STRICT, WITHOUT ROWID;
CREATE INDEX meeting_ballot_answers_question ON meeting_ballot_answers(question_id);

-- The scans of a sheet, files of the file store (owner "meeting-vote").
CREATE TABLE meeting_ballot_files (
    file_id   INTEGER PRIMARY KEY REFERENCES files(id),
    ballot_id INTEGER NOT NULL REFERENCES meeting_ballots(id) ON DELETE CASCADE
) STRICT;
CREATE INDEX meeting_ballot_files_ballot ON meeting_ballot_files(ballot_id);
