-- "Call the owner" (#343): a resident (or a module, caller_module) calls everyone who registered a plate.
-- Each owner reached is a target with their own answer; the call's answer is the first "coming" or "phone".
CREATE TABLE vehicle_calls (
    id            INTEGER PRIMARY KEY,
    caller_id     INTEGER REFERENCES users(id) ON DELETE SET NULL,
    caller_module TEXT    NOT NULL DEFAULT '',
    plate         TEXT    NOT NULL,
    plate_norm    TEXT    NOT NULL,
    reason        TEXT    NOT NULL,
    note          TEXT    NOT NULL DEFAULT '',
    state         TEXT    NOT NULL CHECK (state IN ('open', 'answered', 'declined', 'expired')),
    answer        TEXT    NOT NULL DEFAULT '' CHECK (answer IN ('', 'coming', 'phone')),
    answered_by   INTEGER REFERENCES users(id) ON DELETE SET NULL,
    answered_at   TEXT,
    escalated_at  TEXT,
    created_at    TEXT    NOT NULL,
    expires_at    TEXT    NOT NULL
) STRICT;

CREATE INDEX vehicle_calls_caller ON vehicle_calls(caller_id, created_at);
CREATE INDEX vehicle_calls_state ON vehicle_calls(state, created_at);

CREATE TABLE vehicle_call_targets (
    call_id     INTEGER NOT NULL REFERENCES vehicle_calls(id) ON DELETE CASCADE,
    user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    vehicle_id  INTEGER REFERENCES vehicles(id) ON DELETE SET NULL,
    car_name    TEXT    NOT NULL DEFAULT '',
    car_plate   TEXT    NOT NULL,
    answer      TEXT    NOT NULL DEFAULT '' CHECK (answer IN ('', 'coming', 'phone', 'cant', 'spam')),
    answered_at TEXT,
    PRIMARY KEY (call_id, user_id)
) STRICT;

CREATE INDEX vehicle_call_targets_user ON vehicle_call_targets(user_id);

-- The bot messages an owner got about a call, so that an answer elsewhere can edit them.
CREATE TABLE vehicle_call_messages (
    call_id    INTEGER NOT NULL REFERENCES vehicle_calls(id) ON DELETE CASCADE,
    user_id    INTEGER REFERENCES users(id) ON DELETE CASCADE,
    messenger  TEXT    NOT NULL,
    chat_id    TEXT    NOT NULL,
    message_id TEXT    NOT NULL,
    created_at TEXT    NOT NULL,
    PRIMARY KEY (call_id, messenger, chat_id, message_id)
) STRICT;
