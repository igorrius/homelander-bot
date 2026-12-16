-- Staff notes about a person (people.notes): one free text per person, seen and written only with people.notes. Kept apart
-- from users so no user listing, event or export carries it. search is the text as people search matches it.
-- Additive only.
CREATE TABLE person_notes (
    user_id    INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    body       TEXT NOT NULL,
    search     TEXT NOT NULL,
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at TEXT NOT NULL
);
