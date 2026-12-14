package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"testing"
)

// operatorPermissions mirrors the operator allowlist the old is_operator flag gave.
var operatorPermissions = []string{"applications.review", "chats.manage", "feed.publish", "invite.send",
	"pages.manage", "penalties.manage", "people.manage", "people.view", "polls.manage", "projects.manage",
	"property.manage", "questionnaires.manage", "reports.view", "vehicles.manage"}

// rolesCommunity builds a database at migration 70 with one house of three premises.
func rolesCommunity(t *testing.T) (*sql.DB, func(q string, args ...any)) {
	t.Helper()
	db := openTemp(t)
	if err := Migrate(context.Background(), db, upTo(t, 70)); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO houses (id, name) VALUES (1, 'A')`)
	for i := 1; i <= 3; i++ {
		exec(`INSERT INTO premises (id, house_id, number, type, sort_key, origin, created_at, updated_at)
			VALUES (?, 1, ?, 'apartment', ?, 'manual', ?, ?)`, i, fmt.Sprint(i), fmt.Sprint(i), premisesAt, premisesAt)
	}
	return db, exec
}

func addUser(exec func(string, ...any), id int, status string, resident, admin, operator int) {
	exec(`INSERT INTO users (id, phone, status, source, created_at, updated_at, is_resident, is_admin, is_operator)
		VALUES (?, ?, ?, 'admin', ?, ?, ?, ?, ?)`, id, fmt.Sprintf("+3805000000%02d", id), status, premisesAt, premisesAt,
		resident, admin, operator)
}

func addResidency(exec func(string, ...any), user, premise, status int) {
	exec(`INSERT INTO residencies (user_id, premise_id, status_id, created_at) VALUES (?, ?, ?, ?)`,
		user, premise, status, premisesAt)
}

func holds(t *testing.T, db *sql.DB, user int, role string) bool {
	t.Helper()
	return count(t, db, `SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = ? AND r.key = ?`, user, role) == 1
}

func rolePermissions(t *testing.T, db *sql.DB, role string) []string {
	t.Helper()
	rows, err := db.Query(`SELECT rp.permission FROM role_permissions rp JOIN roles r ON r.id = rp.role_id
		WHERE r.key = ? ORDER BY rp.permission`, role)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type auditRow struct {
	at, target string
	actor      sql.NullInt64
	details    map[string]any
}

func auditRows(t *testing.T, db *sql.DB, action string) []auditRow {
	t.Helper()
	rows, err := db.Query(`SELECT at, actor_user_id, target, details FROM audit_log WHERE action = ? ORDER BY target`, action)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		var details string
		if err := rows.Scan(&r.at, &r.actor, &r.target, &details); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(details), &r.details); err != nil {
			t.Fatalf("details %q: %v", details, err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func usersTableColumns(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM pragma_table_info('users')`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// checkRolesSchema checks what every database has after the migration, whatever its data.
func checkRolesSchema(t *testing.T, db *sql.DB) {
	t.Helper()
	if n := count(t, db, `SELECT count(*) FROM roles WHERE key = 'admin' AND system = 1 AND name = 'Administrator'`); n != 1 {
		t.Errorf("admin role rows = %d", n)
	}
	if got := rolePermissions(t, db, "admin"); !slices.Equal(got, []string{"*"}) {
		t.Errorf("admin permissions = %v", got)
	}
	for _, c := range usersTableColumns(t, db) {
		if c == "is_resident" || c == "is_admin" || c == "is_operator" {
			t.Errorf("users still has column %s", c)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_table_info('labels') WHERE name = 'role_id'`); n != 1 {
		t.Errorf("labels.role_id missing")
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_index_list('labels') WHERE name = 'labels_role' AND "unique" = 1 AND partial = 1`); n != 1 {
		t.Errorf("unique partial index labels_role missing")
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("foreign key violations = %d", n)
	}
}

func TestMigrateRoles(t *testing.T) {
	db, exec := rolesCommunity(t)
	const (
		a = iota + 1 // admin
		b            // operator
		c            // resident flag, no residency
		d            // residency, no resident flag
		e            // applicant with a residency
		f            // ordinary resident
		g            // admin and operator
		h            // disabled resident with a residency
		i            // rejected applicant with a residency
		j            // two residencies, no resident flag
	)
	addUser(exec, a, "active", 0, 1, 0)
	addUser(exec, b, "active", 0, 0, 1)
	addUser(exec, c, "active", 1, 0, 0)
	addUser(exec, d, "active", 0, 0, 0)
	addUser(exec, e, "pending_approval", 1, 0, 0)
	addUser(exec, f, "active", 1, 0, 0)
	addUser(exec, g, "active", 1, 1, 1)
	addUser(exec, h, "disabled", 1, 0, 0)
	addUser(exec, i, "rejected", 1, 0, 0)
	addUser(exec, j, "active", 0, 0, 0)
	addResidency(exec, d, 1, 2)
	addResidency(exec, e, 2, 1)
	addResidency(exec, f, 3, 1)
	addResidency(exec, g, 3, 2)
	addResidency(exec, h, 1, 1)
	addResidency(exec, i, 2, 2)
	addResidency(exec, j, 3, 1)
	addResidency(exec, j, 1, 2)

	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	checkRolesSchema(t, db)

	// Administrators.
	for _, u := range []int{a, g} {
		if !holds(t, db, u, "admin") {
			t.Errorf("user %d lost admin", u)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE r.key = 'admin'`); n != 2 {
		t.Errorf("admin holders = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM user_roles WHERE granted_by IS NULL AND granted_at <> ''`); n != 4 {
		t.Errorf("migrated grants = %d, want 4", n)
	}

	// Operators.
	if n := count(t, db, `SELECT count(*) FROM roles WHERE key = 'operator' AND system = 0 AND name = 'Operator'`); n != 1 {
		t.Errorf("operator role rows = %d", n)
	}
	if got := rolePermissions(t, db, "operator"); !slices.Equal(got, operatorPermissions) {
		t.Errorf("operator permissions = %v, want %v", got, operatorPermissions)
	}
	for _, u := range []int{b, g} {
		if !holds(t, db, u, "operator") {
			t.Errorf("user %d lost operator", u)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE r.key = 'operator'`); n != 2 {
		t.Errorf("operator holders = %d", n)
	}
	ops := auditRows(t, db, "migration.operator_role")
	if len(ops) != 2 || ops[0].target != fmt.Sprintf("user:%d", b) || ops[1].target != fmt.Sprintf("user:%d", g) {
		t.Errorf("migration.operator_role rows = %+v", ops)
	}

	// Residencies.
	for user, want := range map[int]int{c: 0, d: 1, e: 1, f: 1, g: 1, h: 1, i: 1, j: 2} {
		if n := count(t, db, `SELECT count(*) FROM residencies WHERE user_id = ?`, user); n != want {
			t.Errorf("user %d residencies = %d, want %d", user, n, want)
		}
	}
	noRes := auditRows(t, db, "migration.resident_without_residency")
	if len(noRes) != 1 || noRes[0].target != fmt.Sprintf("user:%d", c) {
		t.Errorf("migration.resident_without_residency rows = %+v", noRes)
	}
	if n := count(t, db, `SELECT count(*) FROM residencies`); n != 8 {
		t.Errorf("residencies = %d, want all 8 kept", n)
	}
	kept := map[string]string{}
	rows, err := db.Query(`SELECT target, details FROM audit_log WHERE action = 'migration.residency_kept' AND ip = ''`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var target, details string
		if err := rows.Scan(&target, &details); err != nil {
			t.Fatal(err)
		}
		kept[target] = details
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{fmt.Sprintf("user:%d", d): `{"premises":[1]}`, fmt.Sprintf("user:%d", j): `{"premises":[1,3]}`}
	if !maps.Equal(kept, want) || count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'migration.residency_kept'`) != 2 {
		t.Errorf("migration.residency_kept rows = %v, want %v", kept, want)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log WHERE action = 'migration.residency_closed'`); n != 0 {
		t.Errorf("migration.residency_closed rows = %d, want 0", n)
	}

	// Every migration audit row reads back like one the application wrote.
	for _, action := range []string{"migration.operator_role", "migration.resident_without_residency", "migration.residency_kept"} {
		for _, r := range auditRows(t, db, action) {
			if r.actor.Valid {
				t.Errorf("%s actor = %v, want none", action, r.actor)
			}
			if parseTime(r.at).IsZero() {
				t.Errorf("%s at = %q does not parse as a stored time", action, r.at)
			}
		}
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log`); n != 5 {
		t.Errorf("audit rows = %d, want 5", n)
	}
}

func TestMigrateRolesWithoutOperators(t *testing.T) {
	db, exec := rolesCommunity(t)
	addUser(exec, 1, "active", 1, 1, 0)
	addResidency(exec, 1, 1, 1)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	checkRolesSchema(t, db)
	if n := count(t, db, `SELECT count(*) FROM roles WHERE key <> 'resident'`); n != 1 {
		t.Errorf("roles = %d, want only admin (and Residents, 0074)", n)
	}
	if !holds(t, db, 1, "admin") {
		t.Errorf("admin lost")
	}
	if n := count(t, db, `SELECT count(*) FROM residencies WHERE user_id = 1`); n != 1 {
		t.Errorf("residencies = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM audit_log`); n != 0 {
		t.Errorf("audit rows = %d, want 0", n)
	}
}

func TestMigrateRolesFreshDatabase(t *testing.T) {
	db := openTemp(t)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	checkRolesSchema(t, db)
	if n := count(t, db, `SELECT count(*) FROM roles WHERE key <> 'resident'`); n != 1 {
		t.Errorf("roles = %d, want only admin (and Residents, 0074)", n)
	}
	if n := count(t, db, `SELECT count(*) FROM user_roles`); n != 0 {
		t.Errorf("user_roles = %d", n)
	}
}

// TestMigrateResidentRole: 0074 adds the Residents system role, with no permissions and no holder rows: who holds it
// is computed. Nothing else changes.
func TestMigrateResidentRole(t *testing.T) {
	db, exec := rolesCommunity(t)
	addUser(exec, 1, "active", 1, 1, 0)
	addResidency(exec, 1, 1, 1)
	if err := Migrate(context.Background(), db, upTo(t, 73)); err != nil {
		t.Fatal(err)
	}
	userRoles, audit := count(t, db, `SELECT count(*) FROM user_roles`), count(t, db, `SELECT count(*) FROM audit_log`)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM roles WHERE key = 'resident' AND name = 'Residents' AND system = 1`); n != 1 {
		t.Errorf("Residents rows = %d", n)
	}
	if p := rolePermissions(t, db, "resident"); len(p) != 0 {
		t.Errorf("Residents permissions = %v", p)
	}
	if holds(t, db, 1, "resident") || count(t, db, `SELECT count(*) FROM user_roles`) != userRoles {
		t.Error("the migration stored a holder")
	}
	if count(t, db, `SELECT count(*) FROM audit_log`) != audit || count(t, db, `SELECT count(*) FROM labels WHERE role_id IS NOT NULL`) != 0 {
		t.Error("the migration wrote more than the role")
	}
}
