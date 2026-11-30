package domain_test

import (
	"io"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// pinnedPost publishes an important post to one chat label and delivers it,
// so its pin is recorded.
func (f *feedEnv) pinnedPost(until *time.Time) domain.FeedPost {
	f.t.Helper()
	l := f.chatLabel()
	p := f.importantDraft("Water is off", until)
	p, err := f.feed.Publish(ctx, p.ID, []int64{l.ID}, f.a)
	f.must(err)
	f.drain(f.worker())
	if len(f.activePins(origin(p))) != 1 {
		f.t.Fatal("pin not recorded")
	}
	return p
}

func origin(p domain.FeedPost) string { return "feed:" + strconv.FormatInt(p.ID, 10) }

func (f *feedEnv) unpinRows() int {
	n := 0
	for _, r := range f.pending() {
		if r.Msg.Unpin != "" {
			n++
		}
	}
	return n
}

func TestFeedUnpinByAdmin(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	p := f.pinnedPost(nil)
	got, err := f.feed.Unpin(ctx, p.ID, f.a)
	if err != nil || got.UnpinnedAt == nil || got.Pinned() {
		t.Fatalf("Unpin = %+v, %v", got, err)
	}
	if f.unpinRows() != 1 {
		t.Fatalf("unpin rows = %d", f.unpinRows())
	}
	f.drain(f.worker())
	if u := f.msgr.unpinnedMsgs(); len(u) != 1 {
		t.Fatalf("unpins = %+v", u)
	}
	a := f.lastAudit(domain.ActFeedPostUnpinned)
	if a.Details["by"] != "admin" || a.Details["places"] != float64(1) || a.ActorUserID == nil {
		t.Fatalf("audit = %+v", a)
	}
	if rs := f.feedRows(); rs[0]["pinned"] != false {
		t.Errorf("feed.posts = %+v", rs)
	}
}

func TestFeedUnpinTwiceIsNoop(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	p := f.pinnedPost(nil)
	if _, err := f.feed.Unpin(ctx, p.ID, f.a); err != nil {
		t.Fatal(err)
	}
	if _, err := f.feed.Unpin(ctx, p.ID, f.a); err != nil {
		t.Fatal(err)
	}
	if f.unpinRows() != 1 || f.auditCount(domain.ActFeedPostUnpinned) != 1 {
		t.Fatalf("rows = %d, audits = %d", f.unpinRows(), f.auditCount(domain.ActFeedPostUnpinned))
	}
}

func TestFeedUnpinDue(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	until := f.clock.t.Add(time.Hour)
	p := f.pinnedPost(&until)
	f.clock.t = until.Add(-30 * time.Minute)
	if n, err := f.feed.UnpinDue(ctx); err != nil || n != 0 {
		t.Fatalf("early UnpinDue = %d, %v", n, err)
	}
	f.clock.t = until
	if n, err := f.feed.UnpinDue(ctx); err != nil || n != 1 {
		t.Fatalf("UnpinDue = %d, %v", n, err)
	}
	a := f.lastAudit(domain.ActFeedPostUnpinned)
	if a.ActorService != domain.FeedCode || a.ActorUserID != nil || a.Details["by"] != "date" {
		t.Fatalf("audit = %+v", a)
	}
	if got, _ := f.feed.Get(ctx, p.ID); got.UnpinnedAt == nil {
		t.Fatal("post still pinned")
	}
}

func TestFeedUnpinDueWaitsWhileModuleOff(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	until := f.clock.t.Add(time.Hour)
	f.pinnedPost(&until)
	_, err := f.modules.SetEnabled(ctx, domain.FeedCode, false, f.a)
	f.must(err)
	f.clock.t = until.Add(time.Hour)
	if n, err := f.feed.UnpinDue(ctx); err != nil || n != 0 {
		t.Fatalf("off UnpinDue = %d, %v", n, err)
	}
	_, err = f.modules.SetEnabled(ctx, domain.FeedCode, true, f.a)
	f.must(err)
	if n, err := f.feed.UnpinDue(ctx); err != nil || n != 1 {
		t.Fatalf("UnpinDue after on = %d, %v", n, err)
	}
}

func TestFeedDeletePinnedUnpins(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	p := f.pinnedPost(nil)
	f.must(f.feed.Delete(ctx, p.ID, f.a))
	if f.unpinRows() != 1 {
		t.Fatalf("unpin rows = %d", f.unpinRows())
	}
	if a := f.lastAudit(domain.ActFeedPostUnpinned); a.Details["by"] != "delete" {
		t.Fatalf("audit = %+v", a)
	}
}

func TestFeedRelevantUntilReadOnlyAfterUnpin(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	p := f.pinnedPost(nil)
	_, err := f.feed.Unpin(ctx, p.ID, f.a)
	f.must(err)
	later := f.clock.t.Add(time.Hour)
	_, err = f.feed.Update(ctx, p.ID, domain.PostInput{Body: p.Body, RelevantUntil: &domain.OptionalTime{At: &later}}, f.a)
	wantField(t, err, "relevantUntil", "unpinned")
}

func TestFeedDeliveriesSkipUnpinRows(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	p := f.pinnedPost(nil)
	_, err := f.feed.Unpin(ctx, p.ID, f.a)
	f.must(err)
	d, err := f.feed.Deliveries(ctx, p.ID)
	if err != nil || len(d) != 1 || d[0].Msg.Unpin != "" {
		t.Fatalf("deliveries = %+v, %v", d, err)
	}
	pins, err := f.feed.Pins(ctx, p.ID)
	if err != nil || len(pins) != 1 {
		t.Fatalf("pins = %+v, %v", pins, err)
	}
}

func TestFeedPinTimerRunOnce(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	until := f.clock.t.Add(time.Hour)
	f.pinnedPost(&until)
	f.clock.t = until
	timer := domain.NewFeedPinTimer(f.feed, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if timer.Tick != time.Minute {
		t.Errorf("tick = %v", timer.Tick)
	}
	if n, err := timer.RunOnce(ctx); err != nil || n != 1 {
		t.Fatalf("RunOnce = %d, %v", n, err)
	}
}
