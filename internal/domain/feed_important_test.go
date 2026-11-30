package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// lastAudit returns the newest audit entry with the action.
func (f *feedEnv) lastAudit(action string) domain.AuditEntry {
	f.t.Helper()
	list, _, err := f.r.Audit.List(ctx, domain.AuditFilter{Limit: 200})
	f.must(err)
	for _, e := range list {
		if e.Action == action {
			return e
		}
	}
	f.t.Fatalf("no %s audit", action)
	return domain.AuditEntry{}
}

// chatLabel makes an accepted chat carrying a fresh label and returns the label.
func (f *feedEnv) chatLabel() domain.Label {
	f.t.Helper()
	ch, _ := f.acceptedForum(superGroup, "9")
	l := f.mkLabel("residents")
	f.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})
	return l
}

func (f *feedEnv) importantDraft(body string, until *time.Time) domain.FeedPost {
	f.t.Helper()
	in := domain.PostInput{Body: body, Important: ptr(true)}
	if until != nil {
		in.RelevantUntil = &domain.OptionalTime{At: until}
	}
	p, err := f.feed.Create(ctx, in, f.a)
	f.must(err)
	return p
}

func wantField(t *testing.T, err error, field, reason string) {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields[field] != reason {
		t.Fatalf("err = %v; want %s:%s", err, field, reason)
	}
}

func TestFeedImportantValidation(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	soon, past := f.clock.t.Add(time.Hour), f.clock.t.Add(-time.Minute)
	p := f.importantDraft("water", &soon)
	if !p.Important || p.RelevantUntil == nil || !p.RelevantUntil.Equal(soon) {
		t.Fatalf("draft = %+v", p)
	}
	_, err := f.feed.Create(ctx, domain.PostInput{Body: "x", Important: ptr(true), RelevantUntil: &domain.OptionalTime{At: &past}}, f.a)
	wantField(t, err, "relevantUntil", "past")
	_, err = f.feed.Create(ctx, domain.PostInput{Body: "x", RelevantUntil: &domain.OptionalTime{At: &soon}}, f.a)
	wantField(t, err, "relevantUntil", "not_important")

	// A draft can change both; clearing the date works.
	got, err := f.feed.Update(ctx, p.ID, domain.PostInput{Body: "water", RelevantUntil: &domain.OptionalTime{}}, f.a)
	if err != nil || got.RelevantUntil != nil || !got.Important {
		t.Fatalf("clear date = %+v, %v", got, err)
	}
	if got, err = f.feed.Update(ctx, p.ID, domain.PostInput{Body: "water", RelevantUntil: &domain.OptionalTime{At: &soon}}, f.a); err != nil {
		t.Fatal(err)
	}
	if _, err := f.feed.Publish(ctx, p.ID, nil, f.a); err != nil {
		t.Fatal(err)
	}
	// Published: Important is fixed, the date may change while pinned.
	_, err = f.feed.Update(ctx, p.ID, domain.PostInput{Body: "water", Important: ptr(false)}, f.a)
	wantField(t, err, "important", "published")
	later := soon.Add(time.Hour)
	got, err = f.feed.Update(ctx, p.ID, domain.PostInput{Body: "water", RelevantUntil: &domain.OptionalTime{At: &later}}, f.a)
	if err != nil || !got.RelevantUntil.Equal(later) {
		t.Fatalf("move date = %+v, %v", got, err)
	}
	if !strings.Contains(strings.Join(anyStrings(f.lastAudit(domain.ActFeedPostUpdated).Details["fields"]), ","), "relevant_until") {
		t.Error("update audit should list relevant_until")
	}

	// A draft whose date passed cannot be published.
	d := f.importantDraft("power", &soon)
	f.clock.Advance(2 * time.Hour)
	_, err = f.feed.Publish(ctx, d.ID, nil, f.a)
	wantField(t, err, "relevantUntil", "past")
}

func anyStrings(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, s := range x {
			out = append(out, s.(string))
		}
		return out
	}
	return nil
}

func TestFeedImportantPublishPinsWithSign(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	l := f.chatLabel()
	p := f.importantDraft("Water is off", nil)
	if _, err := f.feed.Publish(ctx, p.ID, []int64{l.ID}, f.a); err != nil {
		t.Fatal(err)
	}
	rows := f.pending()
	if len(rows) != 1 || rows[0].Msg.Text != "⚠️ Water is off" || !rows[0].Msg.Pin {
		t.Fatalf("rows = %+v", rows)
	}
	if a := f.lastAudit(domain.ActFeedPostPublished); a.Details["important"] != true {
		t.Errorf("audit = %+v", a.Details)
	}
	e := f.post("Everyday", nil)
	if _, err := f.feed.Publish(ctx, e.ID, []int64{l.ID}, f.a); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.pending() {
		if r.Origin == "feed:"+strconv.FormatInt(e.ID, 10) && (r.Msg.Pin || r.Msg.Text != "Everyday") {
			t.Errorf("everyday row = %+v", r)
		}
	}
}

func TestFeedImportantCaptionFits(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	l := f.chatLabel()
	pic := f.asset("image/png")
	p, err := f.feed.Create(ctx, domain.PostInput{Body: strings.Repeat("я", 1000), ImageAssetID: &pic, Important: ptr(true)}, f.a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.feed.Publish(ctx, p.ID, []int64{l.ID}, f.a); err != nil {
		t.Fatal(err)
	}
	rows := f.pending()
	if n := utf8.RuneCountInString(rows[0].Msg.Text); len(rows) != 1 || n != 1003 || n > 1024 {
		t.Fatalf("caption runes = %d", n)
	}
}

func TestFeedPostsKeepsPinnedBeyond20(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	until := f.clock.t.Add(48 * time.Hour)
	p := f.importantDraft("Meeting", &until)
	if _, err := f.feed.Publish(ctx, p.ID, nil, f.a); err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		f.clock.Advance(time.Minute)
		e := f.post("news "+strconv.Itoa(i), nil)
		if _, err := f.feed.Publish(ctx, e.ID, nil, f.a); err != nil {
			t.Fatal(err)
		}
	}
	rs := f.feedRows()
	if len(rs) != 21 {
		t.Fatalf("rows = %d", len(rs))
	}
	last := rs[len(rs)-1]
	if last["text"] != "Meeting" || last["important"] != true || last["pinned"] != true || last["until"] != until.UTC().Format(time.RFC3339) {
		t.Fatalf("pinned row = %+v", last)
	}
	if rs[0]["important"] != false || rs[0]["pinned"] != false {
		t.Errorf("everyday row = %+v", rs[0])
	}
	if _, ok := rs[0]["until"]; ok {
		t.Errorf("everyday row has until: %+v", rs[0])
	}
}

func TestFeedRelevantUntilRoundsToTheMinute(t *testing.T) {
	f := newFeedEnv(t, "https://example.com")
	at := f.clock.t.Add(time.Hour + 42*time.Second + 5)
	p := f.importantDraft("water", &at)
	if want := at.Truncate(time.Minute); !p.RelevantUntil.Equal(want) {
		t.Fatalf("relevantUntil = %v; want %v", p.RelevantUntil, want)
	}
	// The same minute with other seconds is no change.
	same := at.Add(-30 * time.Second)
	before := f.auditCount(domain.ActFeedPostUpdated)
	if _, err := f.feed.Update(ctx, p.ID, domain.PostInput{Body: "water", RelevantUntil: &domain.OptionalTime{At: &same}}, f.a); err != nil {
		t.Fatal(err)
	}
	if f.auditCount(domain.ActFeedPostUpdated) != before {
		t.Error("same minute counted as a change")
	}
	// A time later in the current minute rounds into the past.
	soon := f.clock.t.Add(30 * time.Second)
	_, err := f.feed.Create(ctx, domain.PostInput{Body: "x", Important: ptr(true), RelevantUntil: &domain.OptionalTime{At: &soon}}, f.a)
	wantField(t, err, "relevantUntil", "past")
}
