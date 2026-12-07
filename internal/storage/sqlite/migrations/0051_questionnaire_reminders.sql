-- Questionnaires (#289): when those who haven't answered were last reminded. Additive only.
ALTER TABLE questionnaires ADD COLUMN reminded_at TEXT;
