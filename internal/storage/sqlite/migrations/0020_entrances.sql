-- Premises register: entrances (entrances addendum §2, §3, §5, §7). An entrance is an optional part of a
-- house: premises may point at one, rules may number entrance by entrance with exceptions, and a poll
-- may be limited to entrances. Additive only: existing houses get no entrances and nothing else
-- changes, so the upgrade is safe on a live database.

-- Entrances of a house: number 1, 2, 3… (order and default name "Entrance N"), an optional name.
CREATE TABLE entrances (
    id         INTEGER PRIMARY KEY,
    house_id   INTEGER NOT NULL REFERENCES houses(id) ON DELETE CASCADE,
    number     INTEGER NOT NULL CHECK (number BETWEEN 1 AND 50),
    name       TEXT NOT NULL DEFAULT '',
    sort_order INTEGER NOT NULL DEFAULT 0,
    UNIQUE (house_id, number)
) STRICT;

-- A premise's entrance (one of its house's); NULL = none. An entrance with premises cannot be deleted.
ALTER TABLE premises ADD COLUMN entrance_id INTEGER REFERENCES entrances(id);
CREATE INDEX premises_entrance ON premises(entrance_id);

-- A rule numbers entrances entrance_from..entrance_to one after another (NULL = no entrances).
ALTER TABLE premise_rules ADD COLUMN entrance_from INTEGER CHECK (entrance_from IS NULL OR entrance_from >= 1);
ALTER TABLE premise_rules ADD COLUMN entrance_to INTEGER CHECK (entrance_to IS NULL OR entrance_to >= 1);

-- A rule's exceptions: on this entrance (0 when the rule has no entrances) and floor it makes count
-- premises instead of per_floor (0: an entrance hall, a pram room).
CREATE TABLE premise_rule_exceptions (
    rule_id  INTEGER NOT NULL REFERENCES premise_rules(id) ON DELETE CASCADE,
    entrance INTEGER NOT NULL DEFAULT 0,
    floor    INTEGER NOT NULL CHECK (floor <> 0),
    count    INTEGER NOT NULL CHECK (count >= 0),
    PRIMARY KEY (rule_id, entrance, floor)
) STRICT;

-- A poll may be limited to entrances next to houses (eligibility only).
ALTER TABLE polls ADD COLUMN entrances TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(entrances));
