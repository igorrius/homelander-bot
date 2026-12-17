-- Owners' taxpayer numbers (РНОКПП, property.tax_id): one per owner card, kept apart from property_owners so no owner
-- listing, export or event carries it. sealed is the number encrypted with a key derived from APP_SECRET; hash is a
-- keyed hash of it (the same one qualified signatures compute), so an exact search and the one-card-per-number rule
-- work without decrypting. Additive only.
CREATE TABLE owner_tax_ids (
    owner_id   INTEGER PRIMARY KEY REFERENCES property_owners(id) ON DELETE CASCADE,
    sealed     BLOB NOT NULL,
    hash       TEXT NOT NULL UNIQUE,
    updated_by INTEGER REFERENCES users(id) ON DELETE SET NULL,
    updated_at TEXT NOT NULL
);

-- Custom fields marked sensitive (property.sensitive): their values are sealed in sealed (same key family as the tax
-- numbers), value holds a keyed hash of the text (so uniqueness and an exact find still work) and search stays
-- empty (no partial search).
ALTER TABLE custom_fields ADD COLUMN sensitive INTEGER NOT NULL DEFAULT 0;
ALTER TABLE custom_field_values ADD COLUMN sealed BLOB;
