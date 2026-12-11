-- Custom fields (#382): fields an admin defines (code, type, rules) and attaches to one kind of record, and their
-- values. v1 offers them on ownership records; person and premise are reserved for the same mechanism.
-- Additive only.

CREATE TABLE custom_fields (
    id          INTEGER PRIMARY KEY,
    code        TEXT    NOT NULL UNIQUE CHECK (length(code) BETWEEN 1 AND 40),
    entity      TEXT    NOT NULL CHECK (entity IN ('ownership', 'person', 'premise')),
    names       TEXT    NOT NULL CHECK (json_valid(names)),
    hint        TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(hint)),
    type        TEXT    NOT NULL CHECK (type IN ('text', 'number', 'date', 'yes_no', 'single', 'multiple', 'phone', 'email', 'url')),
    options     TEXT    NOT NULL DEFAULT '[]' CHECK (json_valid(options)),
    rules       TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(rules)),
    visibility  TEXT    NOT NULL DEFAULT 'admins' CHECK (visibility IN ('admins', 'self')),
    searchable  INTEGER NOT NULL DEFAULT 1 CHECK (searchable IN (0, 1)),
    list_column INTEGER NOT NULL DEFAULT 0 CHECK (list_column IN (0, 1)),
    export      INTEGER NOT NULL DEFAULT 1 CHECK (export IN (0, 1)),
    sort_order  INTEGER NOT NULL DEFAULT 0,
    archived    INTEGER NOT NULL DEFAULT 0 CHECK (archived IN (0, 1)),
    created_by  INTEGER REFERENCES users(id) ON DELETE SET NULL,
    created_at  TEXT    NOT NULL,
    updated_at  TEXT    NOT NULL
) STRICT;
CREATE INDEX custom_fields_entity ON custom_fields(entity, archived, sort_order);

-- A value of a field on one record (entity_id is the id of the record the field's entity names). value is the
-- canonical text (a number as a decimal, yes/no as true/false, several choices as a JSON array); search is its
-- lower-cased form for search.
CREATE TABLE custom_field_values (
    field_id   INTEGER NOT NULL REFERENCES custom_fields(id) ON DELETE CASCADE,
    entity_id  INTEGER NOT NULL,
    value      TEXT    NOT NULL,
    search     TEXT    NOT NULL,
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at TEXT    NOT NULL,
    PRIMARY KEY (field_id, entity_id)
) STRICT;
CREATE INDEX custom_field_values_search ON custom_field_values(field_id, search);
CREATE INDEX custom_field_values_entity ON custom_field_values(entity_id);

-- A deleted record takes its values with it.
CREATE TRIGGER ownerships_custom_fields AFTER DELETE ON ownerships BEGIN
    DELETE FROM custom_field_values WHERE entity_id = OLD.id
        AND field_id IN (SELECT id FROM custom_fields WHERE entity = 'ownership');
END;
CREATE TRIGGER users_custom_fields AFTER DELETE ON users BEGIN
    DELETE FROM custom_field_values WHERE entity_id = OLD.id
        AND field_id IN (SELECT id FROM custom_fields WHERE entity = 'person');
END;
CREATE TRIGGER premises_custom_fields AFTER DELETE ON premises BEGIN
    DELETE FROM custom_field_values WHERE entity_id = OLD.id
        AND field_id IN (SELECT id FROM custom_fields WHERE entity = 'premise');
END;
