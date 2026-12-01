package sqlite

import (
	"context"
	"testing"
)

func TestMigrationPropertyKeepsRows(t *testing.T) {
	db := openTemp(t)
	if err := Migrate(context.Background(), db, upTo(t, 20)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO houses (id, name) VALUES (1, 'A')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO premises (house_id, number, type, sort_key, origin, created_at, updated_at)
		VALUES (1, '1', 'apartment', '1', 'manual', ?, ?)`, premisesAt, premisesAt); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM premises`); n != 1 {
		t.Errorf("premises = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM ownerships`); n != 0 {
		t.Errorf("ownerships = %d", n)
	}
}
