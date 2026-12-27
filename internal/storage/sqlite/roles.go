package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	msqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Roles implements domain.RoleRepo.
type Roles struct{ DB DB }

var _ domain.RoleRepo = Roles{}

// roleSelect reads a role with its permissions (a JSON array, in key order).
const roleSelect = `SELECT r.id, r.key, r.name, r.description, r.system, r.created_at, r.updated_at,
	(SELECT json_group_array(rp.permission ORDER BY rp.permission) FROM role_permissions rp WHERE rp.role_id = r.id)
	FROM roles r`

func scanRole(s scanner) (domain.Role, error) {
	var (
		r                domain.Role
		system           int
		created, updated string
		perms            string
	)
	if err := s.Scan(&r.ID, &r.Key, &r.Name, &r.Description, &system, &created, &updated, &perms); err != nil {
		return domain.Role{}, mapErr(err)
	}
	r.System, r.CreatedAt, r.UpdatedAt = system == 1, parseTime(created), parseTime(updated)
	if err := json.Unmarshal([]byte(perms), &r.Permissions); err != nil {
		return domain.Role{}, err
	}
	return r, nil
}

// Get returns the role with id, or domain.ErrNotFound.
func (r Roles) Get(ctx context.Context, id int64) (domain.Role, error) {
	return scanRole(r.DB.Q(ctx).QueryRowContext(ctx, roleSelect+` WHERE r.id = ?`, id))
}

// GetByKey returns the role with key, or domain.ErrNotFound.
func (r Roles) GetByKey(ctx context.Context, key string) (domain.Role, error) {
	return scanRole(r.DB.Q(ctx).QueryRowContext(ctx, roleSelect+` WHERE r.key = ?`, key))
}

// List returns every role: Administrator first, then Residents, then by name.
func (r Roles) List(ctx context.Context) ([]domain.Role, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, roleSelect+` ORDER BY r.key = ? DESC, r.system DESC, r.name, r.id`,
		domain.RoleKeyAdmin)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Role
	for rows.Next() {
		x, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Create inserts the role and its permissions and sets ID and the timestamps; a taken key is domain.ErrConflict.
func (r Roles) Create(ctx context.Context, x *domain.Role) error {
	return r.DB.InTx(ctx, func(ctx context.Context) error {
		t := now()
		res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO roles (key, name, description, system, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?)`, x.Key, x.Name, x.Description, boolInt(x.System), fmtTime(t), fmtTime(t))
		if err != nil {
			return mapErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := r.setPermissions(ctx, id, x.Permissions); err != nil {
			return err
		}
		x.ID, x.CreatedAt, x.UpdatedAt = id, t, t
		return nil
	})
}

// Update writes the role's name, description and permissions; the key and System stay as created.
func (r Roles) Update(ctx context.Context, x *domain.Role) error {
	return r.DB.InTx(ctx, func(ctx context.Context) error {
		t := now()
		res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE roles SET name = ?, description = ?, updated_at = ? WHERE id = ?`,
			x.Name, x.Description, fmtTime(t), x.ID)
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return domain.ErrNotFound
		}
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM role_permissions WHERE role_id = ?`, x.ID); err != nil {
			return err
		}
		if err := r.setPermissions(ctx, x.ID, x.Permissions); err != nil {
			return err
		}
		x.UpdatedAt = t
		return nil
	})
}

func (r Roles) setPermissions(ctx context.Context, roleID int64, perms []domain.Permission) error {
	for _, p := range slices.Compact(slices.Sorted(slices.Values(perms))) {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO role_permissions (role_id, permission) VALUES (?, ?)`,
			roleID, p); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Delete removes the role and its permissions. A role someone still holds, or whose label is still there, is
// domain.ErrConflict: the holders and the label go first.
func (r Roles) Delete(ctx context.Context, id int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM roles WHERE id = ?`, id)
	var se *msqlite.Error
	if errors.As(err, &se) && se.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		return errors.Join(domain.ErrConflict, err)
	}
	return mapErr(err)
}

// Assign gives the role to the user until `until` (nil: with no end), granted by `by` (nil: the system); a role
// already held stays as it was, one that has ended is given anew.
func (r Roles) Assign(ctx context.Context, userID, roleID int64, by *int64, until *time.Time) error {
	t := fmtTime(now())
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO user_roles (user_id, role_id, granted_by, granted_at, expires_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (user_id, role_id) DO UPDATE SET granted_by = excluded.granted_by,
			granted_at = excluded.granted_at, expires_at = excluded.expires_at
		WHERE user_roles.expires_at <= ?`, userID, roleID, nullInt(by), t, fmtTimePtr(until), t)
	return mapErr(err)
}

// SetUntil changes when the role the user holds ends (nil: never); one they don't hold changes nothing.
func (r Roles) SetUntil(ctx context.Context, userID, roleID int64, until *time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE user_roles SET expires_at = ? WHERE user_id = ? AND role_id = ?`,
		fmtTimePtr(until), userID, roleID)
	return mapErr(err)
}

// Ended returns the roles whose time ended at or before at and that are still stored, oldest end first.
func (r Roles) Ended(ctx context.Context, at time.Time) ([]domain.RoleGrant, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT user_id, role_id, expires_at FROM user_roles
		WHERE expires_at <= ? ORDER BY expires_at, user_id, role_id`, fmtTime(at))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.RoleGrant
	for rows.Next() {
		var (
			g     domain.RoleGrant
			until string
		)
		if err := rows.Scan(&g.UserID, &g.RoleID, &until); err != nil {
			return nil, err
		}
		g.Until = parseTime(until)
		out = append(out, g)
	}
	return out, rows.Err()
}

// Unassign takes the role from the user; one they don't hold changes nothing.
func (r Roles) Unassign(ctx context.Context, userID, roleID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM user_roles WHERE user_id = ? AND role_id = ?`, userID, roleID)
	return err
}

// CountHolders counts the users holding the role; with activeOnly, the active ones. Residents is held by the
// residents, who are active by definition.
func (r Roles) CountHolders(ctx context.Context, roleID int64, activeOnly bool) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT CASE WHEN r.key = ?
			THEN (SELECT count(*) FROM users u WHERE `+isResident+`)
			ELSE (SELECT count(*) FROM active_user_roles ur JOIN users u ON u.id = ur.user_id
				WHERE ur.role_id = r.id AND (? = 0 OR u.status = 'active')) END
		FROM roles r WHERE r.id = ?`, domain.RoleKeyResident, boolInt(activeOnly), roleID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// assignRefs gives a new user the roles of refs, each found by ID, or by Key when ID is 0; an unknown role is
// domain.ErrNotFound.
func (r Roles) assignRefs(ctx context.Context, userID int64, refs []domain.RoleRef) error {
	for _, ref := range refs {
		id := ref.ID
		if id == 0 {
			if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id FROM roles WHERE key = ?`, ref.Key).Scan(&id); err != nil {
				return mapErr(err)
			}
		} else if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id FROM roles WHERE id = ?`, id).Scan(&id); err != nil {
			return mapErr(err)
		}
		if err := r.Assign(ctx, userID, id, nil, ref.Until); err != nil {
			return err
		}
	}
	return nil
}

// userAccess is what a user's row loads besides its columns: their roles, each with its permissions, as a JSON
// array, whether they have a residency, and the Residents role's permissions (a JSON array). It reads the users row
// aliased u, in the same statement: one query per user, never one per role.
const userAccess = `(SELECT json_group_array(json_object('id', ro.id, 'key', ro.key, 'name', ro.name, 'system', ro.system, 'until', ur.expires_at,
		'perms', json((SELECT json_group_array(rp.permission) FROM role_permissions rp WHERE rp.role_id = ro.id))) ORDER BY ro.id)
		FROM active_user_roles ur JOIN roles ro ON ro.id = ur.role_id WHERE ur.user_id = u.id),
	EXISTS (SELECT 1 FROM residencies rs WHERE rs.user_id = u.id),
	(SELECT json_group_array(rp.permission) FROM role_permissions rp JOIN roles ro ON ro.id = rp.role_id
		WHERE ro.key = '` + domain.RoleKeyResident + `')`

// accessRow scans userAccess.
type accessRow struct {
	roles     string
	residency int
	residents string
}

func (a *accessRow) dest() []any { return []any{&a.roles, &a.residency, &a.residents} }

// fill sets the user's roles, effective permissions, residency and, with a residency, the Residents role's
// permissions.
func (a *accessRow) fill(u *domain.User) error {
	var roles []struct {
		ID     int64               `json:"id"`
		Key    string              `json:"key"`
		Name   string              `json:"name"`
		System int                 `json:"system"`
		Until  *string             `json:"until"`
		Perms  []domain.Permission `json:"perms"`
	}
	if err := json.Unmarshal([]byte(a.roles), &roles); err != nil {
		return err
	}
	u.Roles = nil
	var granted []domain.Permission
	for _, r := range roles {
		ref := domain.RoleRef{ID: r.ID, Key: r.Key, Name: r.Name, System: r.System == 1}
		if r.Until != nil {
			t := parseTime(*r.Until)
			ref.Until = &t
		}
		u.Roles = append(u.Roles, ref)
		granted = append(granted, r.Perms...)
	}
	u.Perms = domain.EffectivePerms(granted)
	u.HasResidency = a.residency == 1
	u.ResidentPerms = nil
	if u.HasResidency {
		var perms []domain.Permission
		if err := json.Unmarshal([]byte(a.residents), &perms); err != nil {
			return err
		}
		u.ResidentPerms = domain.EffectivePerms(perms)
	}
	return nil
}

// loadAccess reads userAccess for one user into u.
func loadAccess(ctx context.Context, q Querier, u *domain.User) error {
	var a accessRow
	if err := q.QueryRowContext(ctx, `SELECT `+userAccess+` FROM users u WHERE u.id = ?`, u.ID).Scan(a.dest()...); err != nil {
		return mapErr(err)
	}
	return a.fill(u)
}
