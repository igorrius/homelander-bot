-- General meetings (#109), stage 5: the surveyor's signature under the sheets signed in the cabinet, and the protocol.

-- role: '' for whoever a document asks to sign, 'surveyor' for the person who ran the survey and signs a voting sheet
-- after its voter. The same person may be both.
ALTER TABLE sign_signers ADD COLUMN role TEXT NOT NULL DEFAULT '';
DROP INDEX sign_signers_person;
CREATE UNIQUE INDEX sign_signers_person ON sign_signers(document_id, user_id, role);

-- protocol: JSON with what the board writes in the protocol itself; everything else in it is counted.
ALTER TABLE meetings ADD COLUMN protocol TEXT NOT NULL DEFAULT '{}';
