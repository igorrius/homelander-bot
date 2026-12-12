-- Questionnaires became the second type of the polls module (one "Polls" section with quick votes and
-- multi-question forms). A community that had questionnaires on keeps them: polls turn on too. The old
-- questionnaires row goes; the module no longer exists on its own.
INSERT INTO modules (code, enabled, settings, updated_by, updated_at)
SELECT 'polls', 1, '{}', NULL, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now')
FROM modules WHERE code = 'questionnaires' AND enabled = 1
ON CONFLICT (code) DO UPDATE SET enabled = 1, updated_at = excluded.updated_at;
DELETE FROM modules WHERE code = 'questionnaires';
