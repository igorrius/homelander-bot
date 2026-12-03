-- Reports, step 1 (reports design §5.1): closing a poll keeps who could vote, so a closed poll's report (sections,
-- grid) still matches its frozen counts after people move. One row per unit that could vote at closing: its key
-- (PollUnit.Key: "p<premise>" or "u<user>") and the premise it counts in (a person: their first residency in the
-- poll's scope). polls.eligible_kept tells a poll closed with nobody eligible from one closed before this. Additive only.
CREATE TABLE poll_eligible (
    poll_id    INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE,
    unit       TEXT    NOT NULL,
    premise_id INTEGER,
    PRIMARY KEY (poll_id, unit)
) STRICT, WITHOUT ROWID;

ALTER TABLE polls ADD COLUMN eligible_kept INTEGER NOT NULL DEFAULT 0;
