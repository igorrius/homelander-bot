-- A pet shared with the people its owner lives with: they see it and are called too.
ALTER TABLE pets ADD COLUMN household INTEGER NOT NULL DEFAULT 0;
