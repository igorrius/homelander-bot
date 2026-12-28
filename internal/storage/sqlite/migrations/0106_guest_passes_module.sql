-- Guest passes became a built-in module that can be turned off, off by default like most others. A community that
-- already exists keeps them on; a fresh database has no users yet and gets the default.
INSERT INTO modules (code, enabled, settings, updated_by, updated_at)
SELECT 'guestpasses', 1, '{}', NULL, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now')
WHERE EXISTS (SELECT 1 FROM users)
  AND NOT EXISTS (SELECT 1 FROM modules WHERE code = 'guestpasses');
