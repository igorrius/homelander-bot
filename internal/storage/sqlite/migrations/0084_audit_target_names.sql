-- The name an audit entry's target had when the entry was written (JSON {"<locale>": "..."}; a plain name under ""),
-- so the action log still names an object after it is deleted. People and other personal data are never kept here:
-- they are named live only. Additive only.
ALTER TABLE audit_log ADD COLUMN target_name TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(target_name));
