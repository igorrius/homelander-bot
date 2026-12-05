-- Interface languages added without a release (#214): an admin's agent
-- translates the site's and the bot's texts into a language the system does
-- not ship. bot and web are flat JSON objects, key → text (plural forms of
-- the bot as "<key>.<form>").
CREATE TABLE language_packs (
    code       TEXT    PRIMARY KEY,
    name       TEXT    NOT NULL,
    bot        TEXT    NOT NULL DEFAULT '{}',
    web        TEXT    NOT NULL DEFAULT '{}',
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at TEXT    NOT NULL
) STRICT;
