-- Residents: the second system role, held automatically by every resident (an active person with a
-- residency). Who holds it is computed when a user is loaded and never stored: no user_roles row, no
-- label. It starts with no permissions; admins add modules' ordinary permissions to it. Add-only: one
-- new row, no existing row changes. Its English name is stored, as Administrator's is; the panel names
-- it in the viewer's language.
INSERT INTO roles (key, name, system, created_at, updated_at) VALUES
    ('resident', 'Residents', 1, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'));
