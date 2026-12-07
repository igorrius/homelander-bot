-- The third default status reads "Resident" ("Мешканець") instead of
-- "Registered" ("Зареєстрований"): clearer for the people it describes.
-- Each name changes only while it is still the one migration 0017 seeded, so
-- a name an admin already changed (in that language) stays. The code stays
-- "registered", as modules and polls may refer to it. The status's label
-- follows its name on the next label sync, at start.
UPDATE residency_statuses SET names = json_set(names, '$.uk', 'Мешканець')
    WHERE code = 'registered' AND json_extract(names, '$.uk') = 'Зареєстрований';
UPDATE residency_statuses SET names = json_set(names, '$.en', 'Resident')
    WHERE code = 'registered' AND json_extract(names, '$.en') = 'Registered';
