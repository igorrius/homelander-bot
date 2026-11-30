package sqlite_test

import (
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func TestPinsAddActiveMarkAndClean(t *testing.T) {
	r := sqlite.Pins{DB: sqlitetest.New(t)}
	add := func(origin, thread, msg string) domain.PinnedMessage {
		t.Helper()
		p := domain.PinnedMessage{Origin: origin, Messenger: "telegram", To: domain.Destination{ChatID: "-100", ThreadID: thread},
			MessageID: msg, PinnedAt: t0}
		if err := r.Add(ctx, &p); err != nil {
			t.Fatal(err)
		}
		if p.ID == 0 {
			t.Fatal("Add did not set the id")
		}
		return p
	}
	a := add("feed:1", "", "10")
	b := add("feed:1", "9", "11")
	add("feed:2", "", "12")

	if act, err := r.Active(ctx, "feed:1"); err != nil || len(act) != 2 {
		t.Fatalf("Active = %+v, %v; want 2", act, err)
	}
	at, err := r.ActiveAt(ctx, "feed:1", "telegram", domain.Destination{ChatID: "-100", ThreadID: "9"})
	if err != nil || len(at) != 1 || at[0].ID != b.ID || at[0].MessageID != "11" {
		t.Fatalf("ActiveAt = %+v, %v; want b", at, err)
	}
	done := t0.Add(time.Minute)
	if err := r.MarkUnpinned(ctx, a.ID, done, "no rights"); err != nil {
		t.Fatal(err)
	}
	if act, _ := r.Active(ctx, "feed:1"); len(act) != 1 || act[0].ID != b.ID {
		t.Fatalf("Active after unpin = %+v; want b", act)
	}
	all, err := r.ByOrigin(ctx, "feed:1")
	if err != nil || len(all) != 2 || all[0].UnpinError != "no rights" || all[0].UnpinnedAt == nil || !all[0].UnpinnedAt.Equal(done) {
		t.Fatalf("ByOrigin = %+v, %v", all, err)
	}
	if n, err := r.DeleteUnpinnedBefore(ctx, done.Add(time.Second)); err != nil || n != 1 {
		t.Fatalf("DeleteUnpinnedBefore = %d, %v; want 1", n, err)
	}
	if all, _ := r.ByOrigin(ctx, "feed:1"); len(all) != 1 || all[0].ID != b.ID {
		t.Fatalf("after clean = %+v; want b", all)
	}
}

func TestPinsIndexOnOutbox(t *testing.T) {
	db := sqlitetest.New(t)
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_index_list('pinned_messages') WHERE name = 'pinned_messages_outbox'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("index = %d, %v", n, err)
	}
}
