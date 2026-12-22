package sqlite

import (
	"context"
	"testing"
)

// Migration 91 starts the daily counts from the 48-hour log of message ids.
func TestMigrationCountsRecentMessages(t *testing.T) {
	db := oldCommunity(t)
	if err := Migrate(context.Background(), db, upTo(t, 90)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO chats (id, messenger, external_id, kind, title, state, bot_status, first_seen_at, last_seen_at)
		VALUES (901, 'telegram', '-901', 'supergroup', 'Yard', 'accepted', 'administrator', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO chat_recent_messages (chat_id, message_id, thread_id, from_external_id, at) VALUES
		(901, '1', '', '1', '2026-12-21T10:00:00Z'), (901, '2', '', '2', '2026-12-21T11:00:00Z'), (901, '3', '7', '1', '2026-12-22T10:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(context.Background(), db, Migrations); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT messages FROM chat_activity WHERE day = '2026-12-21' AND chat_id = 901 AND thread_id = ''`); n != 2 {
		t.Errorf("21 December = %d", n)
	}
	if n := count(t, db, `SELECT messages FROM chat_activity WHERE day = '2026-12-22' AND thread_id = '7'`); n != 1 {
		t.Errorf("the topic = %d", n)
	}
}
