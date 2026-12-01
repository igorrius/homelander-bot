-- Premises register, step 2 (premises register design §8): areas and rooms. Additive only: the
-- columns start empty (NULL = not known) and nothing else changes, so the upgrade is safe on a live
-- database. Areas are integer hundredths of m² (4550 = 45,50 m²).
ALTER TABLE premises ADD COLUMN area_total INTEGER CHECK (area_total IS NULL OR area_total > 0);
ALTER TABLE premises ADD COLUMN area_living INTEGER CHECK (area_living IS NULL OR area_living > 0);
ALTER TABLE premises ADD COLUMN rooms INTEGER CHECK (rooms IS NULL OR rooms >= 0);
