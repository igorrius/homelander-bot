-- Premises register, step 4: cabinet submissions (design §11). A record says where it was entered: by an admin
-- in the panel or by a resident from the cabinet (then created_by is the resident, who is told the result).
-- Additive only.
ALTER TABLE ownerships ADD COLUMN source TEXT NOT NULL DEFAULT 'admin' CHECK (source IN ('admin', 'cabinet'));
ALTER TABLE powers_of_attorney ADD COLUMN source TEXT NOT NULL DEFAULT 'admin' CHECK (source IN ('admin', 'cabinet'));
CREATE INDEX ownerships_created_by ON ownerships(created_by, state);
CREATE INDEX poa_created_by ON powers_of_attorney(created_by, state);
CREATE INDEX poa_rep ON powers_of_attorney(rep_user_id);
