-- Rejected applications (#407): when the application was turned down, so the admins see that a person who
-- applies again was rejected before, and the system can erase the data of rejected applicants after a while.
ALTER TABLE users ADD COLUMN rejected_at TEXT;
-- What the applicant wrote in the form's optional "additional information" field.
ALTER TABLE users ADD COLUMN application_note TEXT NOT NULL DEFAULT '';
UPDATE users SET rejected_at = updated_at WHERE status = 'rejected';
