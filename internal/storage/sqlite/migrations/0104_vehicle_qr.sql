-- Calls by a car's QR code: a resident prints a code for their car, and anyone who scans it may call them once the
-- bot has their own phone. qr_code is what the printed link carries ('' : no code). Additive only.
ALTER TABLE vehicles ADD COLUMN qr_code TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX vehicles_qr ON vehicles(qr_code) WHERE qr_code <> '';

-- People outside the community who called by a code. They are not users; the row goes 30 days after the last call.
CREATE TABLE vehicle_outsiders (
    id           INTEGER PRIMARY KEY,
    messenger    TEXT NOT NULL,
    external_id  TEXT NOT NULL,
    chat_id      TEXT NOT NULL,
    name         TEXT NOT NULL,
    phone        TEXT NOT NULL,
    last_call_at TEXT NOT NULL,
    UNIQUE (messenger, external_id)
) STRICT;

-- Whom a car's owner marked as spam: keyed hashes of the account and the phone, so the block outlives the data above.
CREATE TABLE vehicle_blocks (
    vehicle_id INTEGER NOT NULL REFERENCES vehicles(id) ON DELETE CASCADE,
    who        BLOB    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (vehicle_id, who)
) STRICT;

-- outsider says the call came by a code from outside; it stays when the person's data is erased (outsider_id NULL).
ALTER TABLE vehicle_calls ADD COLUMN outsider INTEGER NOT NULL DEFAULT 0;
ALTER TABLE vehicle_calls ADD COLUMN outsider_id INTEGER REFERENCES vehicle_outsiders(id) ON DELETE SET NULL;
CREATE INDEX vehicle_calls_outsider ON vehicle_calls(outsider_id, created_at) WHERE outsider_id IS NOT NULL;
