package sqlite

import (
	"context"
	"testing"
)

// Migration 54 turns most built-in modules off by default only in new communities: a community that
// already has people keeps what it had (polls, questionnaires, property and projects on, penalties off),
// and an admin's own choice is never touched.
func TestMigrationModuleDefaultsKeepExistingCommunity(t *testing.T) {
	t.Run("existing", func(t *testing.T) {
		db := oldCommunity(t)
		if err := Migrate(context.Background(), db, upTo(t, 53)); err != nil {
			t.Fatal(err)
		}
		// An admin turned polls off earlier: that choice stays.
		if _, err := db.Exec(`INSERT INTO modules (code, enabled, settings, updated_by, updated_at)
			VALUES ('polls', 0, '{"x":1}', NULL, '2026-12-01T00:00:00.000000000Z')`); err != nil {
			t.Fatal(err)
		}
		if err := Migrate(context.Background(), db, Migrations); err != nil {
			t.Fatal(err)
		}
		want := map[string]int{"polls": 0, "questionnaires": 1, "property": 1, "projects": 1, "penalties": 0}
		for code, on := range want {
			if got := count(t, db, `SELECT enabled FROM modules WHERE code = ?`, code); got != on {
				t.Errorf("%s enabled = %d, want %d", code, got, on)
			}
		}
		if n := count(t, db, `SELECT count(*) FROM modules WHERE code IN ('feed', 'pages')`); n != 0 {
			t.Errorf("feed/pages got %d rows; they keep their default", n)
		}
		if n := count(t, db, `SELECT count(*) FROM modules WHERE code = 'polls' AND settings = '{"x":1}'`); n != 1 {
			t.Error("the admin's polls row was changed")
		}
	})

	t.Run("new", func(t *testing.T) {
		db := openTemp(t)
		if err := Migrate(context.Background(), db, Migrations); err != nil {
			t.Fatal(err)
		}
		if n := count(t, db, `SELECT count(*) FROM modules`); n != 0 {
			t.Errorf("a new database got %d module rows; it must use the defaults", n)
		}
	})
}
