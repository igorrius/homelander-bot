-- Owner's decision (2026-12-09, 1.13.1): a plate has one form, the normalised one (package plate), stored once
-- and shown everywhere: "ка 1609-тв" is kept and shown as "KA1609TB". The plates as typed go.
ALTER TABLE vehicles DROP COLUMN plate;
ALTER TABLE vehicle_calls DROP COLUMN plate;
ALTER TABLE vehicle_call_targets DROP COLUMN car_plate;
