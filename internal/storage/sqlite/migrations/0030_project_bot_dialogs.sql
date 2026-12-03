-- Projects, step 5 (projects design §9.1): the bot's step-by-step dialogs. One dialog per person at a time: what it
-- is (kind), its project, the step it waits at, the answers so far (JSON), its current message (to take its buttons
-- away when the next step comes as a new message) and seq, which every button of the dialog carries so a press on
-- an older step does nothing. Additive only.
CREATE TABLE project_bot_dialogs (
    messenger    TEXT    NOT NULL,
    external_id  TEXT    NOT NULL,
    user_id      INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    project_id   INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    kind         TEXT    NOT NULL,
    step         TEXT    NOT NULL,
    data         TEXT    NOT NULL DEFAULT '{}',
    chat_id      TEXT    NOT NULL,
    message_id   TEXT    NOT NULL DEFAULT '',
    message_text TEXT    NOT NULL DEFAULT '',
    seq          INTEGER NOT NULL,
    until        TEXT    NOT NULL,
    PRIMARY KEY (messenger, external_id)
) STRICT, WITHOUT ROWID;
