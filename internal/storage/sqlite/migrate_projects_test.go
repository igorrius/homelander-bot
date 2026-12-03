package sqlite

import (
	"context"
	"testing"
)

// Migration 27 keeps the collection on for projects with a target or a contribution and off for the rest.
func TestMigrationProjectParts(t *testing.T) {
	db := openTemp(t)
	if err := Migrate(context.Background(), db, upTo(t, 26)); err != nil {
		t.Fatal(err)
	}
	const at = "2026-12-01T10:00:00Z"
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO houses (id, name) VALUES (1, 'A')`)
	exec(`INSERT INTO premises (id, house_id, number, type, sort_key, origin, created_at, updated_at)
		VALUES (1, 1, '1', 'apartment', '1', 'manual', ?, ?)`, at, at)
	for id := 1; id <= 4; id++ {
		exec(`INSERT INTO projects (id, title, created_at, updated_at) VALUES (?, 'P', ?, ?)`, id, at, at)
	}
	// 1: a target; 2: a contribution, no target; 3: nothing but an open collection; 4: nothing.
	exec(`INSERT INTO project_stages (id, project_id, position, hidden, target, created_at, updated_at) VALUES (1, 1, 0, 1, 500, ?, ?)`, at, at)
	exec(`INSERT INTO project_stages (id, project_id, position, hidden, created_at, updated_at) VALUES (2, 2, 0, 1, ?, ?)`, at, at)
	exec(`INSERT INTO project_stages (id, project_id, position, hidden, collection_open, created_at, updated_at) VALUES (3, 3, 0, 1, 1, ?, ?)`, at, at)
	exec(`INSERT INTO project_stages (id, project_id, position, hidden, created_at, updated_at) VALUES (4, 4, 0, 1, ?, ?)`, at, at)
	exec(`INSERT INTO project_contributions (project_id, stage_id, premise_id, amount, day, way, state, origin, created_at, updated_at)
		VALUES (2, 2, 1, 100, '2026-12-01', 'cash', 'pending', 'resident', ?, ?)`, at, at)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]int{1: 1, 2: 1, 3: 0, 4: 0} {
		if n := count(t, db, `SELECT collection_on FROM projects WHERE id = ?`, id); n != want {
			t.Errorf("project %d collection_on = %d, want %d", id, n, want)
		}
	}
	if n := count(t, db, `SELECT count(*) FROM projects WHERE expenses_on = 1 OR progress IS NOT NULL`); n != 0 {
		t.Errorf("expenses or progress set on %d projects", n)
	}
	if n := count(t, db, `SELECT collection_open FROM project_stages WHERE id = 3`); n != 0 {
		t.Errorf("an open collection of a project left without one stays open")
	}
	if n := count(t, db, `SELECT count(*) FROM project_contributions`); n != 1 {
		t.Errorf("contributions = %d", n)
	}
}
