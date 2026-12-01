-- Premises register, step 1 (premises register design §9): the apartment range of a house becomes a
-- stored housing stock. Every number of every range, and every number a residency or a poll unit uses
-- outside its range, becomes a premise (type apartment, no floor, origin migrated). Residencies point at
-- premises, poll units "h<house>a<number>" become "p<premise>", and the old keys are kept so bot buttons
-- already sent keep working. Count checks abort the migration if anything would be lost.

-- Houses without the range, with a kind.
CREATE TABLE houses_new (
    id         INTEGER PRIMARY KEY,
    name       TEXT NOT NULL,
    address    TEXT NOT NULL DEFAULT '',
    latitude   REAL,
    longitude  REAL,
    floors     INTEGER,
    kind       TEXT NOT NULL DEFAULT 'residential' CHECK (kind IN ('residential', 'other')),
    sort_order INTEGER NOT NULL DEFAULT 0,
    archived   INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1))
) STRICT;
INSERT INTO houses_new (id, name, address, latitude, longitude, floors, sort_order, archived)
    SELECT id, name, address, latitude, longitude, floors, sort_order, archived FROM houses;

-- Floor rules of a house: floors floor_from..floor_to (0 skipped), per_floor premises each, numbered
-- prefix + start, start + 1, … floor by floor upwards.
CREATE TABLE premise_rules (
    id         INTEGER PRIMARY KEY,
    house_id   INTEGER NOT NULL REFERENCES houses_new(id) ON DELETE CASCADE,
    floor_from INTEGER NOT NULL,
    floor_to   INTEGER NOT NULL,
    per_floor  INTEGER NOT NULL CHECK (per_floor >= 1),
    type       TEXT NOT NULL CHECK (type IN ('apartment', 'nonresidential', 'technical', 'parking', 'storage')),
    prefix     TEXT NOT NULL DEFAULT '',
    start      INTEGER NOT NULL CHECK (start >= 0),
    sort_order INTEGER NOT NULL DEFAULT 0,
    CHECK (floor_to >= floor_from)
) STRICT;
CREATE INDEX premise_rules_house ON premise_rules(house_id, sort_order);

-- One premise. No house = it belongs to the whole community.
CREATE TABLE premises (
    id         INTEGER PRIMARY KEY,
    house_id   INTEGER REFERENCES houses_new(id),
    floor      INTEGER CHECK (floor IS NULL OR floor <> 0),
    number     TEXT NOT NULL CHECK (number <> ''),
    type       TEXT NOT NULL CHECK (type IN ('apartment', 'nonresidential', 'technical', 'parking', 'storage')),
    sort_key   TEXT NOT NULL,
    notes      TEXT NOT NULL DEFAULT '',
    origin     TEXT NOT NULL CHECK (origin IN ('rule', 'manual', 'migrated')),
    rule_id    INTEGER REFERENCES premise_rules(id) ON DELETE SET NULL,
    created_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (house_id, number)
) STRICT;
CREATE UNIQUE INDEX premises_common_number ON premises(number) WHERE house_id IS NULL;
CREATE INDEX premises_floor ON premises(house_id, floor, sort_key);
CREATE INDEX premises_rule ON premises(rule_id);

-- Numbers of a rule that an admin removed, so the next Apply does not make them again.
CREATE TABLE premise_rule_skips (
    rule_id INTEGER NOT NULL REFERENCES premise_rules(id) ON DELETE CASCADE,
    number  TEXT NOT NULL,
    PRIMARY KEY (rule_id, number)
) STRICT;

-- Every house and number the old data used: the ranges, residencies, and poll units.
CREATE TABLE premises_migration_units (house_id INTEGER NOT NULL, number INTEGER NOT NULL) STRICT;
WITH RECURSIVE ranged(house_id, number, last) AS (
    SELECT id, apartment_from, apartment_to FROM houses
    UNION ALL
    SELECT house_id, number + 1, last FROM ranged WHERE number < last
)
INSERT INTO premises_migration_units SELECT house_id, number FROM ranged;
INSERT INTO premises_migration_units SELECT house_id, apartment_number FROM residencies;
INSERT INTO premises_migration_units
    SELECT CAST(substr(unit, 2, instr(unit, 'a') - 2) AS INTEGER), CAST(substr(unit, instr(unit, 'a') + 1) AS INTEGER)
    FROM (SELECT unit FROM poll_ballots UNION SELECT unit FROM poll_changes UNION SELECT unit FROM poll_messages)
    WHERE unit GLOB 'h[0-9]*a[0-9]*';

INSERT INTO premises (house_id, floor, number, type, sort_key, origin, created_at, updated_at)
    SELECT DISTINCT house_id, NULL, CAST(number AS TEXT), 'apartment', printf('%010d', number), 'migrated',
        strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now')
    FROM premises_migration_units ORDER BY house_id, number;
DROP TABLE premises_migration_units;

-- The old poll unit keys, for ballot buttons in messages sent before the upgrade.
CREATE TABLE premise_legacy_units (
    unit       TEXT PRIMARY KEY,
    premise_id INTEGER NOT NULL REFERENCES premises(id) ON DELETE CASCADE
) STRICT;
INSERT INTO premise_legacy_units (unit, premise_id)
    SELECT 'h' || house_id || 'a' || number, id FROM premises;

-- Residencies point at premises.
CREATE TABLE residencies_new (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    premise_id INTEGER NOT NULL REFERENCES premises(id),
    status_id  INTEGER NOT NULL REFERENCES residency_statuses(id),
    created_at TEXT NOT NULL,
    UNIQUE (user_id, premise_id)
) STRICT;
INSERT INTO residencies_new (id, user_id, premise_id, status_id, created_at)
    SELECT r.id, r.user_id, p.id, r.status_id, r.created_at
    FROM residencies r JOIN premises p ON p.house_id = r.house_id AND p.number = CAST(r.apartment_number AS TEXT);

-- Poll units. A unit that maps to nothing becomes NULL and the NOT NULL column stops the migration.
UPDATE poll_ballots SET unit = 'p' || (SELECT premise_id FROM premise_legacy_units l WHERE l.unit = poll_ballots.unit)
    WHERE unit GLOB 'h*';
UPDATE poll_changes SET unit = 'p' || (SELECT premise_id FROM premise_legacy_units l WHERE l.unit = poll_changes.unit)
    WHERE unit GLOB 'h*';
UPDATE poll_messages SET unit = 'p' || (SELECT premise_id FROM premise_legacy_units l WHERE l.unit = poll_messages.unit)
    WHERE unit GLOB 'h*';

-- Count checks: every residency moved, no old unit key is left.
CREATE TABLE premises_migration_check (ok INTEGER NOT NULL CHECK (ok = 1)) STRICT;
INSERT INTO premises_migration_check VALUES ((SELECT count(*) FROM residencies) = (SELECT count(*) FROM residencies_new));
INSERT INTO premises_migration_check VALUES ((SELECT count(*) FROM poll_ballots WHERE unit NOT GLOB 'p[0-9]*' AND unit NOT GLOB 'u[0-9]*') = 0);
INSERT INTO premises_migration_check VALUES ((SELECT count(*) FROM poll_changes WHERE unit NOT GLOB 'p[0-9]*' AND unit NOT GLOB 'u[0-9]*') = 0);
INSERT INTO premises_migration_check VALUES ((SELECT count(*) FROM poll_messages WHERE unit <> '' AND unit NOT GLOB 'p[0-9]*' AND unit NOT GLOB 'u[0-9]*') = 0);
DROP TABLE premises_migration_check;

-- Swap the tables. Nothing references the old residencies; once they are gone nothing references the
-- old houses either. Renaming rewrites the new tables' references to "houses".
DROP TABLE residencies;
DROP TABLE houses;
ALTER TABLE houses_new RENAME TO houses;
ALTER TABLE residencies_new RENAME TO residencies;
CREATE INDEX residencies_premise ON residencies(premise_id);

-- Which premise types vote in a "one apartment, one vote" poll.
ALTER TABLE polls ADD COLUMN premise_types TEXT NOT NULL DEFAULT '["apartment","nonresidential"]' CHECK (json_valid(premise_types));
