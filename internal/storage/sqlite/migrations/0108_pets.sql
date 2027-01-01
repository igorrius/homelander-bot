-- The Pets module: residents' animals, and calls to their owners by a code or a photo. Photos are in the one file store
-- (table files, owner "pets"). tag is the code of another service's tag the pet wears ('' : none), qr_code our own.
CREATE TABLE pets (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL CHECK (kind IN ('dog', 'cat', 'other')),
    about      TEXT    NOT NULL,
    photo_id   INTEGER REFERENCES files(id),
    tag        TEXT    NOT NULL DEFAULT '',
    qr_code    TEXT    NOT NULL DEFAULT '',
    show_phone INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
) STRICT;
CREATE INDEX pets_user ON pets(user_id);
CREATE INDEX pets_photo ON pets(photo_id);
CREATE UNIQUE INDEX pets_qr ON pets(qr_code) WHERE qr_code <> '';

CREATE TABLE pet_calls (
    id           INTEGER PRIMARY KEY,
    via          TEXT    NOT NULL CHECK (via IN ('code', 'tag', 'photo')),
    caller_id    INTEGER REFERENCES users(id) ON DELETE SET NULL,
    outsider     INTEGER NOT NULL DEFAULT 0,
    outsider_id  INTEGER REFERENCES vehicle_outsiders(id) ON DELETE SET NULL,
    kind         TEXT    NOT NULL,
    note         TEXT    NOT NULL DEFAULT '',
    photo_id     INTEGER REFERENCES files(id),
    lat          REAL,
    lon          REAL,
    state        TEXT    NOT NULL CHECK (state IN ('open', 'answered', 'declined', 'expired')),
    answer       TEXT    NOT NULL DEFAULT '',
    answered_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    answered_at  TEXT,
    waited_at    TEXT,
    announced    INTEGER NOT NULL DEFAULT 0,
    created_at   TEXT    NOT NULL,
    expires_at   TEXT    NOT NULL
) STRICT;
CREATE INDEX pet_calls_caller ON pet_calls(caller_id, created_at);
CREATE INDEX pet_calls_outsider ON pet_calls(outsider_id, created_at);
CREATE INDEX pet_calls_created ON pet_calls(created_at);
CREATE INDEX pet_calls_photo ON pet_calls(photo_id);

CREATE TABLE pet_call_targets (
    call_id     INTEGER NOT NULL REFERENCES pet_calls(id) ON DELETE CASCADE,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    pet_id      INTEGER REFERENCES pets(id) ON DELETE SET NULL,
    about       TEXT    NOT NULL DEFAULT '',
    answer      TEXT    NOT NULL DEFAULT '',
    answered_at TEXT,
    PRIMARY KEY (call_id, user_id)
) STRICT;
CREATE INDEX pet_call_targets_user ON pet_call_targets(user_id);
CREATE INDEX pet_call_targets_pet ON pet_call_targets(pet_id);

-- The bot's messages about a call; user_id NULL: an announcement in a chat.
CREATE TABLE pet_call_messages (
    call_id    INTEGER NOT NULL REFERENCES pet_calls(id) ON DELETE CASCADE,
    user_id    INTEGER REFERENCES users(id) ON DELETE CASCADE,
    messenger  TEXT    NOT NULL,
    chat_id    TEXT    NOT NULL,
    message_id TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (call_id, messenger, chat_id, message_id)
) STRICT;

-- Whom a pet's owner marked as spam: keyed hashes of the account and the phone.
CREATE TABLE pet_blocks (
    pet_id     INTEGER NOT NULL REFERENCES pets(id) ON DELETE CASCADE,
    who        BLOB    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (pet_id, who)
) STRICT;
