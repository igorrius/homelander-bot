-- The resident list (#370): phones admins know belong to residents, kept only as an HMAC with the server secret and a
-- masked form to show, with the premise and status the person may apply for (NULL: any). An application whose phone
-- Telegram proved and whose premises the list covers is approved at once.
CREATE TABLE resident_list (
    id           INTEGER PRIMARY KEY,
    phone_hash   TEXT    NOT NULL,
    phone_masked TEXT    NOT NULL,
    premise_id   INTEGER REFERENCES premises(id) ON DELETE CASCADE,
    status_id    INTEGER REFERENCES residency_statuses(id) ON DELETE SET NULL,
    note         TEXT    NOT NULL DEFAULT '',
    created_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at   TEXT    NOT NULL
) STRICT;
CREATE INDEX resident_list_phone ON resident_list (phone_hash);
