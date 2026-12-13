-- Roles replace the user flags. is_admin becomes the system role Administrator, is_operator a role
-- "Operator" (only where someone had it), and the resident is computed: an active person with a
-- residency. No residency is deleted: where is_resident disagrees with the residencies, the audit
-- log notes it. Role labels are created by SyncRoleLabels at startup.

CREATE TABLE roles (
    id          INTEGER PRIMARY KEY,
    key         TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    system      INTEGER NOT NULL DEFAULT 0 CHECK (system IN (0, 1)),
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
) STRICT;

CREATE TABLE role_permissions (
    role_id    INTEGER NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission TEXT NOT NULL,
    PRIMARY KEY (role_id, permission)
) STRICT;

CREATE TABLE user_roles (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id    INTEGER NOT NULL REFERENCES roles(id),
    granted_by INTEGER,
    granted_at TEXT NOT NULL,
    PRIMARY KEY (user_id, role_id)
) STRICT;
CREATE INDEX user_roles_role ON user_roles(role_id);

ALTER TABLE labels ADD COLUMN role_id INTEGER REFERENCES roles(id);
CREATE UNIQUE INDEX labels_role ON labels(role_id) WHERE role_id IS NOT NULL;

-- Administrator: the system role with every permission, now and later.
INSERT INTO roles (key, name, system, created_at, updated_at) VALUES
    ('admin', 'Administrator', 1, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'));
INSERT INTO role_permissions (role_id, permission) SELECT id, '*' FROM roles WHERE key = 'admin';
INSERT INTO user_roles (user_id, role_id, granted_at)
    SELECT u.id, r.id, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now') FROM users u, roles r
    WHERE u.is_admin = 1 AND r.key = 'admin';

-- Operator: only where someone had the flag, with the permissions the operator allowlist gave.
INSERT INTO roles (key, name, created_at, updated_at)
    SELECT 'operator', 'Operator', strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now')
    WHERE EXISTS (SELECT 1 FROM users WHERE is_operator = 1);
INSERT INTO role_permissions (role_id, permission)
    SELECT r.id, p.value FROM roles r, json_each('["people.view", "people.manage", "applications.review",
        "property.manage", "chats.manage", "feed.publish", "polls.manage", "questionnaires.manage", "projects.manage",
        "vehicles.manage", "pages.manage", "penalties.manage", "reports.view", "invite.send"]') p
    WHERE r.key = 'operator';
INSERT INTO user_roles (user_id, role_id, granted_at)
    SELECT u.id, r.id, strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now') FROM users u, roles r
    WHERE u.is_operator = 1 AND r.key = 'operator';
INSERT INTO audit_log (at, action, target, details)
    SELECT strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), 'migration.operator_role', 'user:' || id, '{"role":"operator"}'
    FROM users WHERE is_operator = 1;

-- A resident flag without a residency: noted only; the person stops counting as a resident.
INSERT INTO audit_log (at, action, target)
    SELECT strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), 'migration.resident_without_residency', 'user:' || u.id
    FROM users u WHERE u.is_resident = 1 AND NOT EXISTS (SELECT 1 FROM residencies r WHERE r.user_id = u.id);

-- Residencies of people without the resident flag are kept (admins can give premises without
-- ticking Resident, so they may be real); such a person, if active, now counts as a resident. One
-- audit row each, with the premises. The residencies are counted first, for the check below.
CREATE TABLE roles_migration_kept (n INTEGER NOT NULL) STRICT;
INSERT INTO roles_migration_kept SELECT count(*) FROM residencies;
INSERT INTO audit_log (at, actor_user_id, action, target, details, ip)
    SELECT strftime('%Y-%m-%dT%H:%M:%S.000000000Z', 'now'), NULL, 'migration.residency_kept', 'user:' || u.id,
        json_object('premises', json((SELECT json_group_array(r.premise_id ORDER BY r.premise_id)
            FROM residencies r WHERE r.user_id = u.id))), ''
    FROM users u WHERE u.is_resident = 0 AND EXISTS (SELECT 1 FROM residencies r WHERE r.user_id = u.id)
    ORDER BY u.id;

-- Count checks before the flags go: every administrator and operator holds the role, and no
-- residency was deleted.
CREATE TABLE roles_migration_check (ok INTEGER NOT NULL CHECK (ok = 1)) STRICT;
INSERT INTO roles_migration_check VALUES ((SELECT count(*) FROM users WHERE is_admin = 1) =
    (SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE r.key = 'admin'));
INSERT INTO roles_migration_check VALUES ((SELECT count(*) FROM users WHERE is_operator = 1) =
    (SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE r.key = 'operator'));
INSERT INTO roles_migration_check VALUES ((SELECT count(*) FROM residencies) = (SELECT n FROM roles_migration_kept));
DROP TABLE roles_migration_check;
DROP TABLE roles_migration_kept;

ALTER TABLE users DROP COLUMN is_resident;
ALTER TABLE users DROP COLUMN is_admin;
ALTER TABLE users DROP COLUMN is_operator;
