-- Data readers (module pages, 2026-12-14): an admins-only item may also be read, on the site and in the cabinet, by
-- the holders of one module permission ("module:<code>.<key>"). Empty: admins only, as before.
ALTER TABLE data_items ADD COLUMN readers TEXT NOT NULL DEFAULT '';
