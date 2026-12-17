-- When each key of a module's private state was last written, for the admins'
-- view of it (the module's Data tab and module_kv). Keys written before this
-- have none.
ALTER TABLE module_kv ADD COLUMN updated_at TEXT;
