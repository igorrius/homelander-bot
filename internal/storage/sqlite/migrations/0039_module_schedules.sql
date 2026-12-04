-- When each schedule event of an installed module was last looked at (#188):
-- a schedule fires once per matching minute, also across a restart, and a
-- minute missed while the server was down is caught up within an hour.
CREATE TABLE module_schedules (
    code     TEXT NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    event    TEXT NOT NULL,
    last_at  TEXT NOT NULL,
    PRIMARY KEY (code, event)
) STRICT;
