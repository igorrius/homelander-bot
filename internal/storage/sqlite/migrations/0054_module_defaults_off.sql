-- New defaults (2026-12-09): only Pages, Penalties and Feed are on by default; every other built-in module
-- starts off. A community that already exists keeps what it had: where an admin never chose, the old default
-- is written down as the choice. A fresh database has no users yet and gets the new defaults.
INSERT INTO modules (code, enabled, settings, updated_by, updated_at)
SELECT m.code, m.enabled, '{}', NULL, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now')
FROM (SELECT 'polls' AS code, 1 AS enabled
      UNION ALL SELECT 'projects', 1
      UNION ALL SELECT 'questionnaires', 1
      UNION ALL SELECT 'property', 1
      UNION ALL SELECT 'penalties', 0) AS m
WHERE EXISTS (SELECT 1 FROM users)
  AND NOT EXISTS (SELECT 1 FROM modules WHERE modules.code = m.code);
