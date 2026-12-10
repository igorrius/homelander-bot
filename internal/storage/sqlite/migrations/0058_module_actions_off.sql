-- Module actions (#239): the actions of an installed module an admin switched off, as a JSON list of names; ["*"]
-- switches off all of them. Additive only.
ALTER TABLE installed_modules ADD COLUMN actions_off TEXT NOT NULL DEFAULT '[]';
