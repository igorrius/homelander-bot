package sqlite

import (
	"context"
	"testing"
)

// Migration 21 lets floor 0 (a ground or basement floor with flats) be stored,
// on premises and in rule exceptions, without rebuilding the tables: every
// premise, residency and legacy poll key stays, and every pooled connection
// sees the new schema.
func TestMigrationAllowsFloorZero(t *testing.T) {
	db := oldCommunity(t)
	if err := Migrate(context.Background(), db, upTo(t, 20)); err != nil {
		t.Fatal(err)
	}
	premises, residencies, legacy := count(t, db, `SELECT count(*) FROM premises`),
		count(t, db, `SELECT count(*) FROM residencies`), count(t, db, `SELECT count(*) FROM premise_legacy_units`)
	if _, err := db.Exec(`UPDATE premises SET floor = 0 WHERE id = 1`); err == nil {
		t.Fatal("floor 0 accepted before migration 21")
	}

	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if got := count(t, db, `SELECT count(*) FROM premises`); got != premises {
		t.Errorf("premises %d → %d", premises, got)
	}
	if got := count(t, db, `SELECT count(*) FROM residencies`); got != residencies {
		t.Errorf("residencies %d → %d", residencies, got)
	}
	if got := count(t, db, `SELECT count(*) FROM premise_legacy_units`); got != legacy {
		t.Errorf("legacy units %d → %d", legacy, got)
	}
	// Several connections at once: each must see the schema without the check.
	db.SetMaxOpenConns(4)
	conns := make([]interface{ Close() error }, 0, 4)
	for i := range 4 {
		c, err := db.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		if _, err := c.ExecContext(context.Background(), `UPDATE premises SET floor = 0 WHERE id = ?`, i+1); err != nil {
			t.Fatalf("connection %d: floor 0 on a premise: %v", i, err)
		}
	}
	for _, c := range conns {
		_ = c.Close()
	}
	if _, err := db.Exec(`INSERT INTO premise_rules (id, house_id, floor_from, floor_to, per_floor, type, start)
		VALUES (99, 1, 0, 5, 2, 'apartment', 1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO premise_rule_exceptions (rule_id, entrance, floor, count) VALUES (99, 0, 0, 3)`); err != nil {
		t.Fatalf("floor 0 in an exception: %v", err)
	}
	// Other checks stay.
	if _, err := db.Exec(`UPDATE premises SET number = '' WHERE id = 1`); err == nil {
		t.Error("empty number accepted: the migration dropped more than the floor check")
	}
	if _, err := db.Exec(`INSERT INTO premise_rule_exceptions (rule_id, entrance, floor, count) VALUES (99, 0, 1, -1)`); err == nil {
		t.Error("negative count accepted: the migration dropped more than the floor check")
	}
	var ok string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&ok); err != nil || ok != "ok" {
		t.Errorf("integrity_check = %q, %v", ok, err)
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("%d foreign key problems", n)
	}
}
