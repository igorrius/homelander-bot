-- The vehicles module (#342): residents' cars. plate is as the person typed it; plate_norm its one form
-- (package plate), which searches and calls match. One person has a plate once; several people may share one.
CREATE TABLE vehicles (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name       TEXT    NOT NULL DEFAULT '',
    plate      TEXT    NOT NULL,
    plate_norm TEXT    NOT NULL CHECK (plate_norm <> ''),
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL,
    UNIQUE (user_id, plate_norm)
) STRICT;

CREATE INDEX vehicles_plate ON vehicles(plate_norm);
