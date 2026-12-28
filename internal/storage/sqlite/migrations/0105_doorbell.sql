-- The doorbell: QR codes at doors by which a visitor rings a flat through the bot. Additive only.
-- The people from outside stay in vehicle_outsiders: cars and doors share it (the name is from before doors).

-- What a printed code belongs to. Exactly one place: an entrance, a house, a premise, or none of them (the community).
CREATE TABLE qr_points (
    id          INTEGER PRIMARY KEY,
    code        TEXT    NOT NULL UNIQUE,
    kind        TEXT    NOT NULL CHECK (kind IN ('entrance', 'house', 'community', 'premise')),
    entrance_id INTEGER UNIQUE REFERENCES entrances(id) ON DELETE CASCADE,
    house_id    INTEGER UNIQUE REFERENCES houses(id) ON DELETE CASCADE,
    premise_id  INTEGER UNIQUE REFERENCES premises(id) ON DELETE CASCADE,
    name        TEXT    NOT NULL DEFAULT '',
    rings       INTEGER NOT NULL DEFAULT 1,     -- a visitor may ring a flat
    actions     TEXT    NOT NULL DEFAULT '[]',  -- modules' actions at the place: [{"module", "action", "opens"}]
    created_at  TEXT    NOT NULL,
    CHECK ((kind = 'entrance') = (entrance_id IS NOT NULL) AND (kind = 'house') = (house_id IS NOT NULL)
        AND (kind = 'premise') = (premise_id IS NOT NULL))
) STRICT;

-- One ring of a flat. outsider stays when the visitor's data is erased (outsider_id NULL).
CREATE TABLE door_calls (
    id          INTEGER PRIMARY KEY,
    point_id    INTEGER REFERENCES qr_points(id) ON DELETE SET NULL,
    premise_id  INTEGER NOT NULL REFERENCES premises(id) ON DELETE CASCADE,
    outsider    INTEGER NOT NULL,
    outsider_id INTEGER REFERENCES vehicle_outsiders(id) ON DELETE SET NULL,
    caller_id   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    who         TEXT    NOT NULL,
    state       TEXT    NOT NULL,
    answer      TEXT    NOT NULL DEFAULT '',
    answered_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL,
    expires_at  TEXT    NOT NULL
) STRICT;
CREATE INDEX door_calls_created ON door_calls(created_at);
CREATE INDEX door_calls_outsider ON door_calls(outsider_id, created_at) WHERE outsider_id IS NOT NULL;
CREATE INDEX door_calls_caller ON door_calls(caller_id, created_at) WHERE caller_id IS NOT NULL;
CREATE INDEX door_calls_premise ON door_calls(premise_id);
CREATE INDEX door_calls_open ON door_calls(expires_at) WHERE state = 'open';

-- The residents a ring reached, and the bot message each got.
CREATE TABLE door_call_targets (
    call_id    INTEGER NOT NULL REFERENCES door_calls(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    answer     TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (call_id, user_id)
) STRICT;
CREATE INDEX door_call_targets_user ON door_call_targets(user_id);

CREATE TABLE door_call_messages (
    call_id    INTEGER NOT NULL REFERENCES door_calls(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    messenger  TEXT    NOT NULL,
    chat_id    TEXT    NOT NULL,
    message_id TEXT    NOT NULL,
    PRIMARY KEY (messenger, chat_id, message_id)
) STRICT;
CREATE INDEX door_call_messages_call ON door_call_messages(call_id);

-- Whom a resident marked as spam: keyed hashes of the account and the phone.
CREATE TABLE door_blocks (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    who        BLOB    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (user_id, who)
) STRICT;

-- A resident's own choice for one flat: rings on or off (NULL: by the rule for owners and tenants), and a quiet spell.
CREATE TABLE door_rings (
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    premise_id  INTEGER NOT NULL REFERENCES premises(id) ON DELETE CASCADE,
    ring        INTEGER,
    muted_until TEXT,
    PRIMARY KEY (user_id, premise_id)
) STRICT;
CREATE INDEX door_rings_premise ON door_rings(premise_id);

-- The community's own designs of signs, SVG. house_id NULL: for every house.
CREATE TABLE sign_templates (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL,
    kind       TEXT    NOT NULL,
    house_id   INTEGER REFERENCES houses(id) ON DELETE CASCADE,
    svg        TEXT    NOT NULL,
    enabled    INTEGER NOT NULL,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
) STRICT;
