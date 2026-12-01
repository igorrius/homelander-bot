package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
)

const premisesAt = "2026-11-30T00:00:00Z"

// oldCommunity builds a database at migration 17 with two houses (1–72, 73–80),
// three residents and a poll with ballots, changes and ballot messages.
func oldCommunity(t *testing.T) *sql.DB {
	t.Helper()
	db := openTemp(t)
	if err := Migrate(context.Background(), db, upTo(t, 17)); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`INSERT INTO houses (id, name, apartment_from, apartment_to, floors) VALUES (1, 'A', 1, 72, 9), (2, 'B', 73, 80, NULL)`)
	for i := 1; i <= 3; i++ {
		exec(`INSERT INTO users (id, phone, status, source, created_at, updated_at, is_resident)
			VALUES (?, ?, 'active', 'admin', ?, ?, 1)`, i, fmt.Sprintf("+38050000000%d", i), premisesAt, premisesAt)
	}
	exec(`INSERT INTO residencies (user_id, house_id, apartment_number, status_id, created_at) VALUES
		(1, 1, 5, 1, ?), (2, 1, 5, 2, ?), (3, 2, 75, 1, ?)`, premisesAt, premisesAt, premisesAt)
	exec(`INSERT INTO polls (id, question, count_mode, ends_at, state, created_at, updated_at)
		VALUES (1, 'Q', 'apartment', ?, 'open', ?, ?)`, premisesAt, premisesAt, premisesAt)
	exec(`INSERT INTO poll_ballots (poll_id, unit, mask, cast_by, via, version, cast_at) VALUES
		(1, 'h1a5', 1, 1, 'cabinet', 2, ?), (1, 'h2a75', 2, 3, 'telegram', 1, ?)`, premisesAt, premisesAt)
	exec(`INSERT INTO poll_changes (poll_id, unit, from_mask, to_mask, by_user, via, at) VALUES
		(1, 'h1a5', 0, 2, 1, 'cabinet', ?), (1, 'h1a5', 2, 1, 2, 'cabinet', ?), (1, 'h2a75', 0, 2, 3, 'telegram', ?)`,
		premisesAt, premisesAt, premisesAt)
	exec(`INSERT INTO poll_messages (poll_id, kind, user_id, unit, messenger, chat_id, message_id, created_at) VALUES
		(1, 'ballot', 1, 'h1a5', 'telegram', '1', '10', ?), (1, 'ballot', 2, '', 'telegram', '2', '11', ?)`, premisesAt, premisesAt)
	return db
}

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func premiseID(t *testing.T, db *sql.DB, house int, number string) int64 {
	t.Helper()
	var id int64
	if err := db.QueryRow(`SELECT id FROM premises WHERE house_id = ? AND number = ?`, house, number).Scan(&id); err != nil {
		t.Fatalf("premise %d/%s: %v", house, number, err)
	}
	return id
}

func TestMigrationPremisesFromRanges(t *testing.T) {
	db := oldCommunity(t)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM premises`); n != 80 {
		t.Errorf("premises = %d, want 80", n)
	}
	if n := count(t, db, `SELECT count(*) FROM premises WHERE origin = 'migrated' AND type = 'apartment'
		AND floor IS NULL AND rule_id IS NULL`); n != 80 {
		t.Errorf("migrated apartments without floor = %d, want 80", n)
	}
	if n := count(t, db, `SELECT count(*) FROM premises WHERE house_id = 2 AND number BETWEEN '73' AND '80'`); n != 8 {
		t.Errorf("house B premises = %d, want 8", n)
	}
	var key string
	if err := db.QueryRow(`SELECT sort_key FROM premises WHERE house_id = 1 AND number = '5'`).Scan(&key); err != nil || key != "0000000005" {
		t.Errorf("sort key = %q, %v", key, err)
	}
	if n := count(t, db, `SELECT count(*) FROM houses WHERE kind = 'residential'`); n != 2 {
		t.Errorf("residential houses = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_table_info('houses') WHERE name IN ('apartment_from', 'apartment_to')`); n != 0 {
		t.Error("range columns still there")
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_table_info('residencies') WHERE name IN ('house_id', 'apartment_number')`); n != 0 {
		t.Error("old residency columns still there")
	}
	if n := count(t, db, `SELECT floors FROM houses WHERE id = 1`); n != 9 {
		t.Errorf("floors = %d", n)
	}
	// The schema holds: no floor 0, one number per house, foreign keys intact.
	if _, err := db.Exec(`INSERT INTO premises (house_id, floor, number, type, sort_key, origin, created_at, updated_at)
		VALUES (1, 0, 'x', 'apartment', 'x', 'manual', ?, ?)`, premisesAt, premisesAt); err == nil {
		t.Error("floor 0 accepted")
	}
	if _, err := db.Exec(`INSERT INTO premises (house_id, number, type, sort_key, origin, created_at, updated_at)
		VALUES (1, '5', 'apartment', 'x', 'manual', ?, ?)`, premisesAt, premisesAt); err == nil {
		t.Error("duplicate number accepted")
	}
	common := `INSERT INTO premises (house_id, number, type, sort_key, origin, created_at, updated_at)
		VALUES (NULL, 'K-1', 'technical', 'x', 'manual', ?, ?)`
	if _, err := db.Exec(common, premisesAt, premisesAt); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(common, premisesAt, premisesAt); err == nil {
		t.Error("duplicate community number accepted")
	}
	rows, err := db.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		t.Error("foreign key violations after the migration")
	}
}

func TestMigrationPremisesResidenciesAndBallots(t *testing.T) {
	db := oldCommunity(t)
	before := map[string]int{}
	for _, tbl := range []string{"residencies", "poll_ballots", "poll_changes", "poll_messages"} {
		before[tbl] = count(t, db, `SELECT count(*) FROM `+tbl)
	}
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	for tbl, n := range before {
		if got := count(t, db, `SELECT count(*) FROM `+tbl); got != n {
			t.Errorf("%s: %d after, %d before", tbl, got, n)
		}
	}
	p5, p75 := premiseID(t, db, 1, "5"), premiseID(t, db, 2, "75")
	if n := count(t, db, `SELECT count(*) FROM residencies WHERE premise_id = ? AND user_id IN (1, 2)`, p5); n != 2 {
		t.Errorf("residents of 1/5 = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM residencies WHERE premise_id = ? AND user_id = 3 AND status_id = 1`, p75); n != 1 {
		t.Errorf("resident of 2/75 = %d", n)
	}
	u5, u75 := fmt.Sprintf("p%d", p5), fmt.Sprintf("p%d", p75)
	if n := count(t, db, `SELECT count(*) FROM poll_ballots WHERE (unit = ? AND mask = 1 AND version = 2) OR (unit = ? AND mask = 2)`, u5, u75); n != 2 {
		t.Errorf("ballots rewritten = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM poll_changes WHERE unit = ?`, u5); n != 2 {
		t.Errorf("changes of %s = %d", u5, n)
	}
	if n := count(t, db, `SELECT count(*) FROM poll_messages WHERE (unit = ? AND message_id = '10') OR (unit = '' AND message_id = '11')`, u5); n != 2 {
		t.Errorf("messages = %d", n)
	}
	var mapped int64
	if err := db.QueryRow(`SELECT premise_id FROM premise_legacy_units WHERE unit = 'h1a5'`).Scan(&mapped); err != nil || mapped != p5 {
		t.Errorf("legacy h1a5 → %d, %v; want %d", mapped, err, p5)
	}
	if n := count(t, db, `SELECT count(*) FROM premise_legacy_units`); n != 80 {
		t.Errorf("legacy units = %d, want 80", n)
	}
	var types string
	if err := db.QueryRow(`SELECT premise_types FROM polls WHERE id = 1`).Scan(&types); err != nil || types != `["apartment","nonresidential"]` {
		t.Errorf("premise types = %s, %v", types, err)
	}
}

func TestMigrationPremisesKeepsOutOfRange(t *testing.T) {
	db := oldCommunity(t)
	if _, err := db.Exec(`INSERT INTO residencies (user_id, house_id, apartment_number, status_id, created_at)
		VALUES (3, 1, 1000, 1, ?)`, premisesAt); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO poll_ballots (poll_id, unit, mask, cast_by, via, version, cast_at)
		VALUES (1, 'h1a999', 1, 2, 'cabinet', 1, ?)`, premisesAt); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	p1000, p999 := premiseID(t, db, 1, "1000"), premiseID(t, db, 1, "999")
	if n := count(t, db, `SELECT count(*) FROM residencies WHERE premise_id = ? AND user_id = 3`, p1000); n != 1 {
		t.Errorf("residency in 1000 lost")
	}
	if n := count(t, db, `SELECT count(*) FROM poll_ballots WHERE unit = ?`, fmt.Sprintf("p%d", p999)); n != 1 {
		t.Errorf("ballot of 999 lost")
	}
	if n := count(t, db, `SELECT count(*) FROM poll_ballots WHERE unit LIKE 'h%'`); n != 0 {
		t.Errorf("%d old units left", n)
	}
}

func TestMigrationPremiseAreasKeepsRows(t *testing.T) {
	db := oldCommunity(t)
	if err := Migrate(context.Background(), db, upTo(t, 18)); err != nil {
		t.Fatal(err)
	}
	before := count(t, db, `SELECT count(*) FROM premises`)
	residencies := count(t, db, `SELECT count(*) FROM residencies`)
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if got := count(t, db, `SELECT count(*) FROM premises`); got != before || before == 0 {
		t.Errorf("premises %d → %d", before, got)
	}
	if got := count(t, db, `SELECT count(*) FROM residencies`); got != residencies {
		t.Errorf("residencies %d → %d", residencies, got)
	}
	if n := count(t, db, `SELECT count(*) FROM premises WHERE area_total IS NOT NULL OR area_living IS NOT NULL OR rooms IS NOT NULL`); n != 0 {
		t.Errorf("%d premises got areas", n)
	}
	if _, err := db.Exec(`UPDATE premises SET area_total = 0 WHERE id = (SELECT min(id) FROM premises)`); err == nil {
		t.Error("a zero area was accepted")
	}
}
