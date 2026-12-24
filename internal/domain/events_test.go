package domain_test

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestGroupEventSubject(t *testing.T) {
	t.Parallel()
	e := domain.GroupEvent{Messenger: "telegram", ChatID: "-1001234"}
	if got := e.Subject(); got != "group.message.telegram.-1001234" {
		t.Fatalf("subject = %q", got)
	}
	e = domain.GroupEvent{Messenger: "tele gram", ChatID: "a.b*>"}
	if got := e.Subject(); got != "group.message.tele_gram.a_b__" {
		t.Fatalf("subject with reserved characters = %q", got)
	}
	if got := (domain.GroupEvent{}).Subject(); got != "group.message._._" {
		t.Fatalf("empty subject = %q", got)
	}
}

func TestGroupPublisherPutsMessagesOnTheBus(t *testing.T) {
	t.Parallel()
	b := bus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	got := make(chan domain.GroupEvent, 1)
	bus.Subscribe(b, "test", func(_ context.Context, e domain.GroupEvent) { got <- e })
	domain.GroupPublisher{Bus: b}.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: "-1", Text: "hi"})
	b.Close(context.Background())
	if e := <-got; e.Text != "hi" {
		t.Fatalf("got %+v", e)
	}
}

// TestDataChangedAfterCommit: each saved change to the data space is
// published once, after it is saved; a refused change publishes nothing.
func TestDataChangedAfterCommit(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.dataAdmin()
	b := bus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	e.data.Bus = b
	var mu sync.Mutex
	var got []string
	bus.Subscribe(b, "test", func(ctx context.Context, c domain.DataChanged) {
		// The change is saved by the time the event arrives.
		_, err := e.data.Get(ctx, c.Key)
		mu.Lock()
		defer mu.Unlock()
		got = append(got, c.Subject()+" "+string(c.Op)+map[bool]string{true: "", false: " (missing)"}[err == nil || c.Op == domain.DataDeleted])
	})

	_, err := e.data.Create(ctx, textValue("house.address"), a)
	e.must(err)
	_, err = e.data.Patch(ctx, "house.address", domain.DataInput{Visibility: ptr(domain.VisPublic)}, a)
	e.must(err)
	_, err = e.data.Create(ctx, contactsTable(), a)
	e.must(err)
	// PatchRows saves through UpsertRows inside its own transaction: one event.
	_, err = e.data.PatchRows(ctx, "contacts", []domain.RowPatch{{Cells: cells("name", `"Office"`)}}, a)
	e.must(err)
	// Refused: an unknown column.
	_, err = e.data.UpsertRows(ctx, "contacts", []domain.DataRow{{Cells: cells("nope", `"x"`)}}, a)
	if err == nil {
		t.Fatal("unknown column accepted")
	}
	// Events arrive on their own goroutine: let those about house.address be read before it is deleted.
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 4 {
			break
		}
	}
	e.must(e.data.Delete(ctx, "house.address", a))
	b.Close(context.Background())

	want := []string{
		"data.changed.house.address created",
		"data.changed.house.address updated",
		"data.changed.contacts created",
		"data.changed.contacts rows",
		"data.changed.house.address deleted",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("events:\n%q\nwant:\n%q", got, want)
	}
}
