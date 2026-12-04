-- Every version of a module a model built that was installed (#187), so an
-- admin can roll back; and shadow mode: until an admin switches it off, the
-- module's messages go to admins privately instead of the groups.
CREATE TABLE module_versions (
    code         TEXT    NOT NULL REFERENCES installed_modules(code) ON DELETE CASCADE,
    version      TEXT    NOT NULL,
    manifest     TEXT    NOT NULL,
    source       TEXT    NOT NULL,
    hash         TEXT    NOT NULL,
    installed_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    installed_at TEXT    NOT NULL,
    PRIMARY KEY (code, version)
) STRICT;

ALTER TABLE installed_modules ADD COLUMN shadow INTEGER NOT NULL DEFAULT 1;

INSERT INTO module_versions (code, version, manifest, source, hash, installed_by, installed_at)
SELECT code, version, manifest, source, '', installed_by, installed_at FROM installed_modules;
