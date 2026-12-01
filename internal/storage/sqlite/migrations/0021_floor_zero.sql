-- Floor 0 becomes a normal floor: a ground or basement floor with flats ("цоколь"), as in a house on a
-- slope whose last entrances have a floor below the first. Only the two "floor <> 0" checks go, on
-- premises and on rule exceptions. Removing a CHECK constraint does not change how rows are stored, so
-- the table definitions are edited in place (sqlite.org/lang_altertable.html, "Making Other Kinds Of
-- Table Schema Changes") instead of rebuilding tables that residencies, poll keys and the rest point at.
PRAGMA writable_schema = ON;
UPDATE sqlite_schema SET sql = replace(sql, ' CHECK (floor IS NULL OR floor <> 0)', '')
    WHERE type = 'table' AND name = 'premises';
UPDATE sqlite_schema SET sql = replace(sql, ' CHECK (floor <> 0)', '')
    WHERE type = 'table' AND name = 'premise_rule_exceptions';
PRAGMA writable_schema = OFF;

-- Stop here if either definition was not as expected.
CREATE TABLE floor_zero_check (ok INTEGER NOT NULL CHECK (ok = 1)) STRICT;
INSERT INTO floor_zero_check SELECT count(*) = 2 FROM sqlite_schema
    WHERE type = 'table' AND name IN ('premises', 'premise_rule_exceptions') AND sql NOT LIKE '%floor <> 0%';
-- The runner bumps the schema version after a migration that uses writable_schema (migrate.go), so
-- every connection, the one that ran this too, reloads the edited definitions.
DROP TABLE floor_zero_check;
