package sqlite

import (
	"context"
	"testing"
)

// Migration 70: a running poll or questionnaire limited to a house and some of its entrances keeps only the
// entrances; another house stays, and finished ones are not touched.
func TestMigrationScopeEntrancesNarrowHouses(t *testing.T) {
	db := openTemp(t)
	if err := Migrate(context.Background(), db, upTo(t, 69)); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO houses (id, name) VALUES (1, 'A'), (2, 'B')`,
		`INSERT INTO entrances (id, house_id, number) VALUES (6, 1, 2), (7, 1, 1)`,
		`INSERT INTO polls (id, question, count_mode, ends_at, state, created_at, updated_at, houses, entrances)
			VALUES (1, 'Q', 'apartment', 'x', 'open', 'x', 'x', '[1,2]', '[6,7]'),
			       (2, 'Q', 'apartment', 'x', 'closed', 'x', 'x', '[1]', '[6]'),
			       (3, 'Q', 'apartment', 'x', 'draft', 'x', 'x', '[1]', '[]')`,
		`INSERT INTO questionnaires (id, title, audience, state, created_at, updated_at, houses, entrances)
			VALUES (1, 'T', 'premise', 'open', 'x', 'x', '[1]', '[6,7]')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ query, want string }{
		{`SELECT houses FROM polls WHERE id = 1`, `[2]`},
		{`SELECT houses FROM polls WHERE id = 2`, `[1]`},
		{`SELECT houses FROM polls WHERE id = 3`, `[1]`},
		{`SELECT houses FROM questionnaires WHERE id = 1`, `[]`},
		{`SELECT entrances FROM questionnaires WHERE id = 1`, `[6,7]`},
	} {
		var got string
		if err := db.QueryRow(c.query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s = %s, want %s", c.query, got, c.want)
		}
	}
}
