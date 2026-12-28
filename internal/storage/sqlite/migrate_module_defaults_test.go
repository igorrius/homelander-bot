package sqlite

import (
	"context"
	"strings"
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
		if err := Migrate(context.Background(), db, upTo(t, 68)); err != nil {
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

// Migration 69 folds questionnaires into the polls module: where questionnaires were on, polls turn on (an admin's
// polls settings stay); the questionnaires row goes either way.
func TestMigrationQuestionnairesInPolls(t *testing.T) {
	for _, tc := range []struct {
		name          string
		rows          string
		wantPolls     int
		wantPollsRows int
	}{
		{"questionnaires on, polls off", `('polls', 0, '{"x":1}'), ('questionnaires', 1, '{}')`, 1, 1},
		{"questionnaires on, no polls row", `('questionnaires', 1, '{}')`, 1, 1},
		{"questionnaires off, polls off", `('polls', 0, '{"x":1}'), ('questionnaires', 0, '{}')`, 0, 1},
		{"questionnaires off, no polls row", `('questionnaires', 0, '{}')`, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := openTemp(t)
			if err := Migrate(context.Background(), db, upTo(t, 68)); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO modules (code, enabled, settings, updated_by, updated_at)
				SELECT column1, column2, column3, NULL, '2026-12-01T00:00:00.000000000Z' FROM (VALUES ` + tc.rows + `)`); err != nil {
				t.Fatal(err)
			}
			if err := Migrate(context.Background(), db, Migrations); err != nil {
				t.Fatal(err)
			}
			if n := count(t, db, `SELECT count(*) FROM modules WHERE code = 'questionnaires'`); n != 0 {
				t.Errorf("questionnaires rows = %d, want 0", n)
			}
			if n := count(t, db, `SELECT count(*) FROM modules WHERE code = 'polls'`); n != tc.wantPollsRows {
				t.Fatalf("polls rows = %d, want %d", n, tc.wantPollsRows)
			}
			if tc.wantPollsRows == 1 {
				if got := count(t, db, `SELECT enabled FROM modules WHERE code = 'polls'`); got != tc.wantPolls {
					t.Errorf("polls enabled = %d, want %d", got, tc.wantPolls)
				}
			}
			if strings.Contains(tc.rows, `'polls'`) {
				if n := count(t, db, `SELECT count(*) FROM modules WHERE code = 'polls' AND settings = '{"x":1}'`); n != 1 {
					t.Error("the admin's polls settings were changed")
				}
			}
		})
	}
}

// Migration 106 makes guest passes a module: on where people already are, the default (off) in a new community.
func TestMigrationGuestPassesModule(t *testing.T) {
	db := oldCommunity(t)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if got := count(t, db, `SELECT enabled FROM modules WHERE code = 'guestpasses'`); got != 1 {
		t.Errorf("guest passes in an existing community = %d, want on", got)
	}
}
