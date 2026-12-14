package sqlite_test

import (
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

// Later, like Done, leaves a row alone that was queued again since Due returned it.
func TestMenusLaterKeepsRequeuedRow(t *testing.T) {
	db := sqlitetest.New(t)
	users, chans, menus := sqlite.Users{DB: db}, sqlite.Channels{DB: db}, sqlite.Menus{DB: db}
	a := mkUser(t, users, "+380500000001", "A", "A")
	if err := chans.Create(ctx, &domain.Channel{UserID: a.ID, Type: "telegram", ExternalID: "111", ChatID: "111"}); err != nil {
		t.Fatal(err)
	}
	if err := menus.Enqueue(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	due := func() domain.MenuJob {
		t.Helper()
		jobs, err := menus.Due(ctx, time.Now().Add(time.Hour), 10)
		if err != nil || len(jobs) != 1 {
			t.Fatalf("Due = %v, %v", jobs, err)
		}
		return jobs[0]
	}
	first := due()
	later := time.Now().Add(30 * time.Second)

	// Queued again meanwhile (fresh, attempts 0): the stale job's Later changes nothing.
	time.Sleep(2 * time.Millisecond)
	if err := menus.Enqueue(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	fresh := due()
	if err := menus.Later(ctx, first, later); err != nil {
		t.Fatal(err)
	}
	if got := due(); got.Attempts != 0 || !got.NotBefore.Equal(fresh.NotBefore) {
		t.Fatalf("a requeued row was put off: %+v, was %+v", got, fresh)
	}

	// The job being retried: put off, one failure counted.
	if err := menus.Later(ctx, fresh, later); err != nil {
		t.Fatal(err)
	}
	if got := due(); got.Attempts != 1 || got.NotBefore.Sub(later).Abs() > time.Millisecond {
		t.Fatalf("after Later: %+v", got)
	}
}
