-- General meetings (#109), stage 3: voting in the cabinet. Additive only.

-- source: '' for a document an admin made; else the module that made it for one person to sign, such as "meeting" (a
-- voting sheet). Those stay out of the lists of documents for signature.
ALTER TABLE sign_documents ADD COLUMN source TEXT NOT NULL DEFAULT '';

-- A voting sheet made from the answers a person gave in the cabinet. document_id is its frozen PDF; the vote counts
-- (ballot_id) once the signature under it is checked. refused says why a signed sheet was not counted. shares are the
-- ownership records it votes with, answers {question id: answer}, both as JSON. signer is the representative ('' for the
-- owner). Rows are never deleted.
CREATE TABLE meeting_esheets (
    id          INTEGER PRIMARY KEY,
    meeting_id  INTEGER NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    document_id INTEGER NOT NULL UNIQUE REFERENCES sign_documents(id),
    user_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    signer      TEXT    NOT NULL DEFAULT '',
    shares      TEXT    NOT NULL,
    answers     TEXT    NOT NULL,
    created_at  TEXT    NOT NULL,
    ballot_id   INTEGER UNIQUE REFERENCES meeting_ballots(id),
    refused     TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX meeting_esheets_meeting ON meeting_esheets(meeting_id, id);

-- When the bot invited the voters, and last reminded those who had not voted. Votings that already run invite nobody.
ALTER TABLE meetings ADD COLUMN invited_at TEXT;
ALTER TABLE meetings ADD COLUMN reminded_at TEXT;
UPDATE meetings SET invited_at = started_at WHERE started_at IS NOT NULL;
