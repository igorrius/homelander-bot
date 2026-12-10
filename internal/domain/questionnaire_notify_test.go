package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type qEvent struct {
	topic   string
	payload map[string]any
}

func (q *qEnv) withMessages() *[]qEvent {
	n := q.notifier()
	q.qs.Notifier, q.qs.I18n, q.qs.PublicURL = n, n.I18n, "https://home.example"
	q.qs.DefaultLocale = func(context.Context) string { return "en" }
	q.qs.BotURL = func() string { return "https://t.me/test_bot" }
	var events []qEvent
	q.qs.Events = func(_ context.Context, topic string, payload map[string]any) { events = append(events, qEvent{topic, payload}) }
	return &events
}

func TestQuestionnaireMessages(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	events := q.withMessages()
	a := q.resident("+380501000001", q.house, 5, q.owner)
	b := q.resident("+380501000002", q.house, 6, q.owner)
	co := q.resident("+380501000003", q.house, 5, q.tenant)
	for i, u := range []domain.User{a, b, co} {
		q.link(u, "70"+string(rune('1'+i)))
	}
	ch, _ := q.acceptedForum("-100555", "7")
	l := q.mkLabel("Neighbours")
	q.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})
	before := len(q.pending())
	x := q.publish(func(in *domain.QuestionnaireInput) {
		in.LabelIDs = ptr([]int64{l.ID})
		in.HouseIDs = ptr([]int64{q.house.ID})
		in.EndsAt = ptr(q.clock.t.Add(96 * time.Hour))
	})
	sent := q.pending()[before:]
	if len(sent) != 4 {
		t.Fatalf("published: %d messages, want the chat and three people", len(sent))
	}
	for _, it := range sent {
		if len(it.Msg.Buttons) != 1 || it.Msg.Buttons[0].URL != "https://t.me/test_bot?start=q_"+itoa(x.ID) {
			t.Fatalf("button = %+v", it.Msg.Buttons)
		}
	}
	if !strings.Contains(sent[0].Msg.Text, "New questionnaire") || !strings.Contains(sent[1].Msg.Text, "Please fill in") {
		t.Fatalf("texts = %q / %q", sent[0].Msg.Text, sent[1].Msg.Text)
	}
	if len(*events) != 1 || (*events)[0].topic != domain.QEventPublished {
		t.Fatalf("events = %+v", *events)
	}

	// Flat 5 answers: only flat 6 is reminded, and not twice in a row.
	_, err := q.qs.Respond(ctx, x.ID, a.ID, domain.ResponseInput{Unit: q.unit(q.house, 5), Submit: true,
		Answers: map[string]domain.QAnswer{"phone": {Text: "+380501234567"}, "windows": {Choices: []string{"no"}}}})
	q.must(err)
	if ev := (*events)[1]; ev.topic != domain.QEventResponse || ev.payload["unit"] != q.unit(q.house, 5).Key() {
		t.Fatalf("response event = %+v", ev)
	}
	before = len(q.pending())
	n, err := q.qs.Remind(ctx, x.ID, q.a)
	q.must(err)
	if n != 1 || len(q.pending()) != before+1 || !strings.Contains(q.pending()[before].Msg.Text, "premises") {
		t.Fatalf("reminded %d", n)
	}
	if _, err := q.qs.Remind(ctx, x.ID, q.a); err == nil {
		t.Fatal("reminded twice in a row")
	}

	// The automatic reminder a day before the end, once.
	q.clock.Advance(73 * time.Hour)
	r, err := q.qs.RemindDue(ctx)
	q.must(err)
	again, _ := q.qs.RemindDue(ctx)
	if r != 1 || again != 0 {
		t.Fatalf("auto reminders = %d then %d", r, again)
	}

	// Closing tells the chat how many answered.
	before = len(q.pending())
	q.must(q.qs.Close(ctx, x.ID, q.a))
	last := q.pending()[before:]
	if len(last) != 1 || !strings.Contains(last[0].Msg.Text, "Responses sent: 1") {
		t.Fatalf("closing = %+v", last)
	}
	if ev := (*events)[len(*events)-1]; ev.topic != domain.QEventClosed {
		t.Fatalf("last event = %+v", ev)
	}
	if _, err := q.qs.Remind(ctx, x.ID, q.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("reminded a closed questionnaire: %v", err)
	}
}

// A person the announcement reaches privately through a label gets only it, not a second invitation; everyone
// else who answers still gets the invitation.
func TestQuestionnaireAnnouncedPersonNotInvitedTwice(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	q.withMessages()
	a := q.resident("+380501000011", q.house, 5, q.owner)
	b := q.resident("+380501000012", q.house, 6, q.owner)
	q.link(a, "811")
	q.link(b, "812")
	l := q.mkLabel("Me")
	q.bind(l, userT(a))
	before := len(q.pending())
	q.publish(func(in *domain.QuestionnaireInput) {
		in.LabelIDs = ptr([]int64{l.ID})
		in.HouseIDs = ptr([]int64{q.house.ID})
	})
	per := map[int64][]string{}
	for _, it := range q.pending()[before:] {
		if it.UserID == nil {
			t.Fatalf("unexpected chat message %+v", it)
		}
		per[*it.UserID] = append(per[*it.UserID], it.Msg.Text)
	}
	if got := per[a.ID]; len(got) != 1 || !strings.Contains(got[0], "New questionnaire") {
		t.Fatalf("labelled person got %q, want only the announcement", got)
	}
	if got := per[b.ID]; len(got) != 1 || !strings.Contains(got[0], "Please fill in") {
		t.Fatalf("other person got %q, want the invitation", got)
	}
}

func TestQuestionnaireFillLink(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	q.withMessages()
	q.qs.Messengers = domain.Messengers{"telegram": q.msgr}
	var next string
	q.qs.LoginLink = func(_ context.Context, _ int64, path string) (string, error) {
		next = path
		return "https://home.example/login/link?t=secret", nil
	}
	a := q.resident("+380501000001", q.house, 5, q.owner)
	q.link(a, "701")
	x := q.publish()
	ok, err := q.qs.OnStart(ctx, "telegram", "701", "701", "q_"+itoa(x.ID))
	q.must(err)
	if !ok || next != "/my/questionnaires/"+itoa(x.ID) {
		t.Fatalf("taken %v, next %q", ok, next)
	}
	last := q.msgr.sends[len(q.msgr.sends)-1]
	if len(last.Msg.Buttons) != 1 || !strings.Contains(last.Msg.Buttons[0].URL, "login/link") {
		t.Fatalf("sent = %+v", last)
	}
	// Someone the bot doesn't know gets the usual /start.
	if ok, _ := q.qs.OnStart(ctx, "telegram", "999", "999", "q_"+itoa(x.ID)); ok {
		t.Fatal("an unknown account got a link")
	}
}

// Announce only: the chosen chats get the announcement, residents get no personal invitation and no automatic
// reminder; it can't be published without somewhere to announce it.
func TestQuestionnaireAnnounceOnly(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	q.withMessages()
	a := q.resident("+380501000021", q.house, 5, q.owner)
	q.link(a, "821")
	ch, _ := q.acceptedForum("-100777", "7")
	l := q.mkLabel("House chat")
	q.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})

	nowhere := q.create(func(in *domain.QuestionnaireInput) { in.AnnounceOnly = ptr(true) })
	qFieldErr(t, q.qs.Publish(ctx, nowhere.ID, q.a), "labelIds", "required")

	before := len(q.pending())
	x := q.publish(func(in *domain.QuestionnaireInput) {
		in.AnnounceOnly = ptr(true)
		in.LabelIDs = ptr([]int64{l.ID})
		in.EndsAt = ptr(q.clock.t.Add(96 * time.Hour))
	})
	if !x.AnnounceOnly {
		t.Fatal("announce only not saved")
	}
	sent := q.pending()[before:]
	if len(sent) != 1 || sent[0].UserID != nil || !strings.Contains(sent[0].Msg.Text, "New questionnaire") {
		t.Fatalf("published: %+v, want only the chat's announcement", sent)
	}
	q.clock.Advance(73 * time.Hour)
	if n, err := q.qs.RemindDue(ctx); err != nil || n != 0 {
		t.Fatalf("auto reminders = %d, %v", n, err)
	}
}
