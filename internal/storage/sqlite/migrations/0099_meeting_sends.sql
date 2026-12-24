-- General meetings (#109), stage 4: rules that send a voting's reports to chats. Additive only.

-- report: all, section or public. at is "HH:MM" of the daily report ('' for none); on_close sends the final one. label_ids
-- is a JSON list; sections [{"section": "e12", "labelIds": [..]}] for the sections' own reports. sent_on is the day the
-- daily report was last handled, closed_for the closing the final one was sent for.
CREATE TABLE meeting_sends (
    id          INTEGER PRIMARY KEY,
    meeting_id  INTEGER NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    position    INTEGER NOT NULL,
    report      TEXT    NOT NULL,
    at          TEXT    NOT NULL DEFAULT '',
    on_close    INTEGER NOT NULL DEFAULT 0,
    active      INTEGER NOT NULL DEFAULT 1,
    label_ids   TEXT    NOT NULL DEFAULT '[]',
    sections    TEXT    NOT NULL DEFAULT '[]',
    sent_on     TEXT    NOT NULL DEFAULT '',
    closed_for  TEXT    NOT NULL DEFAULT '',
    last_at     TEXT,
    last_places INTEGER NOT NULL DEFAULT 0,
    last_error  TEXT    NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX meeting_sends_meeting ON meeting_sends(meeting_id, position);
