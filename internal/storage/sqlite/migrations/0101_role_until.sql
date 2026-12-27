-- Temporary access (#412): a role may be held until a time. active_user_roles is every role held now: whoever reads
-- who holds what reads the view, so a role ends on time whether or not the sweep has taken its row out yet. Times are
-- text of one form (2006-01-02T15:04:05.000000000Z), so they compare as text. Additive only.
ALTER TABLE user_roles ADD COLUMN expires_at TEXT;
CREATE INDEX user_roles_expires ON user_roles(expires_at) WHERE expires_at IS NOT NULL;
CREATE VIEW active_user_roles AS
    SELECT user_id, role_id, granted_by, granted_at, expires_at FROM user_roles
    WHERE expires_at IS NULL OR expires_at > strftime('%Y-%m-%dT%H:%M:%fZ', 'now');

-- An invitation's roles are held until this time (null: with no end).
ALTER TABLE invitations ADD COLUMN access_until TEXT;

-- When the person's last temporary role ended and left them with nothing: their data is erased some time after.
ALTER TABLE users ADD COLUMN access_ended_at TEXT;
