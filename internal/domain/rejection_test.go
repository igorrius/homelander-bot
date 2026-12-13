package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Rejecting an application (#407): the reason reaches the person in the bot and the audit, the date is kept and shown
// when they apply again, and an approval clears it.
func TestRejectWithReasonAndApplyAgain(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	r.journal()
	u := r.setStatus("+380500000011", domain.StatusPendingApproval)
	r.share("2001", "+380500000011")

	long := strings.Repeat("я", domain.MaxRejectReasonLen+1)
	var ve *domain.ValidationError
	if err := r.users.Reject(ctx, u.ID, long, actor(r.admin)); !errors.As(err, &ve) || ve.Fields["reason"] != "too_long" {
		t.Fatalf("long reason: %v", err)
	}
	r.must(r.users.Reject(ctx, u.ID, "  Не знайшли вас серед власників  ", actor(r.admin)))
	got := r.get(u.ID)
	if got.Status != domain.StatusRejected || got.RejectedAt == nil {
		t.Fatalf("user = %+v", got)
	}
	n := r.userNotices(u)
	want := r.tr.T("uk", "notify.rejected", nil, nil) + "\n\n" +
		r.tr.T("uk", "notify.rejectedReason", map[string]any{"Reason": "Не знайшли вас серед власників"}, nil)
	if len(n) != 1 || n[0].Msg.Text != want {
		t.Fatalf("notices = %+v", n)
	}
	entries, _, err := r.r.Audit.List(ctx, domain.AuditFilter{Target: domain.UserTarget(u.ID), Limit: 5})
	r.must(err)
	if len(entries) == 0 || entries[0].Action != domain.ActUserRejected || entries[0].Details["reason"] != "Не знайшли вас серед власників" {
		t.Fatalf("audit = %+v", entries)
	}

	// They apply again from the bot, with a note: the admins see the earlier rejection and that there is a note.
	a := r.withToken(tokenOf(t, r.share("2001", "+380500000011")))
	a.Note = "  Квартиру купили в листопаді  "
	r.must(r.users.Apply(ctx, a, public))
	got = r.get(u.ID)
	if got.Status != domain.StatusPendingApproval || got.RejectedAt == nil || got.ApplicationNote != "Квартиру купили в листопаді" {
		t.Fatalf("again = %+v", got)
	}
	g := r.groupNotices()
	if len(g) == 0 {
		t.Fatal("no application notice")
	}
	text := g[len(g)-1].Msg.Text
	if !strings.Contains(text, r.tr.T("uk", "notify.application.rejectedBefore", map[string]any{"Date": got.RejectedAt.Format(time.DateOnly)}, nil)) ||
		!strings.Contains(text, r.tr.T("uk", "notify.application.note", nil, nil)) || strings.Contains(text, "листопаді") {
		t.Fatalf("notice = %q", text)
	}

	r.must(r.users.Approve(ctx, u.ID, actor(r.admin)))
	if got = r.get(u.ID); got.RejectedAt != nil || got.Status != domain.StatusActive {
		t.Fatalf("approved = %+v", got)
	}
}

// An empty reason keeps the plain message; an over-long note is refused.
func TestRejectWithoutReasonAndLongNote(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	a := r.application("+380500000012")
	a.Note = strings.Repeat("x", domain.MaxApplicationNoteLen+1)
	var ve *domain.ValidationError
	if err := r.users.Apply(ctx, a, public); !errors.As(err, &ve) || ve.Fields["note"] != "too_long" {
		t.Fatalf("long note: %v", err)
	}
	a.Note = strings.Repeat("x", domain.MaxApplicationNoteLen)
	r.must(r.users.Apply(ctx, a, public))
	u, err := r.r.Users.GetByPhone(ctx, "+380500000012")
	r.must(err)
	if u.ApplicationNote != a.Note {
		t.Fatalf("note = %q", u.ApplicationNote)
	}
}

// Rejecting an application declines the person's pending requests to join the community's groups (#407).
func TestRejectDeclinesJoinRequests(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	adm := &fakeAdmitter{}
	chats := &domain.ChatService{R: e.r, Now: e.clock.Now, Admitters: map[string]domain.ChatAdmitter{"telegram": adm}}
	e.users.DeclineJoinRequests = chats.DeclineJoinRequestsOf
	boss := e.mkUser("+380500000099", admin)
	applicant := e.mkUser("+380500000003", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(applicant, "603")
	other := e.mkUser("+380500000004", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(other, "604")
	rt.OnJoinRequest(ctx, "telegram", "-100", "603", e.clock.t, domain.JoinRequester{Name: "Applicant", FormShown: true})
	rt.OnJoinRequest(ctx, "telegram", "-100", "604", e.clock.t, domain.JoinRequester{Name: "Other", FormShown: true})

	e.must(e.users.Reject(ctx, applicant.ID, "", actor(boss)))
	if len(adm.declined) != 1 || adm.declined[0] != "-100/603" {
		t.Fatalf("declined = %v", adm.declined)
	}
	list, err := chats.JoinRequests(ctx)
	e.must(err)
	if len(list) != 1 || list[0].Name != "Other" {
		t.Fatalf("left = %+v", list)
	}
	entries, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ChatTarget(ch.ID), Limit: 5})
	e.must(err)
	if len(entries) == 0 || entries[0].Action != domain.ActJoinRequestDeclined || entries[0].Details["reason"] != "user_rejected" {
		t.Fatalf("audit = %+v", entries)
	}

	// Telegram no longer has the request: it is forgotten all the same.
	adm.err = errors.New("Bad Request: HIDE_REQUESTER_MISSING")
	e.must(e.users.Reject(ctx, other.ID, "", actor(boss)))
	list, err = chats.JoinRequests(ctx)
	e.must(err)
	if len(list) != 0 {
		t.Fatalf("left = %+v", list)
	}
}

// Applicants still rejected after the kept time are erased (#407), without telling the modules they left; someone who
// applied again, and staff, stay. 0 days keeps them for good.
func TestEraseRejected(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	var topics []string
	r.users.Events = func(_ context.Context, topic string, _ map[string]any) { topics = append(topics, topic) }
	mk := func(phone string) domain.User {
		u := r.setStatus(phone, domain.StatusPendingApproval)
		r.must(r.users.Reject(ctx, u.ID, "", actor(r.admin)))
		return u
	}
	old := mk("+380500000021")
	again := mk("+380500000022")
	r.clock.Advance(20 * 24 * time.Hour)
	recent := mk("+380500000023")
	r.clock.Advance(11 * 24 * time.Hour)
	// The second one applied again: pending, not rejected.
	g := r.get(again.ID)
	g.Status = domain.StatusPendingApproval
	r.must(r.r.Users.Update(ctx, &g))

	n, err := r.users.EraseRejected(ctx)
	r.must(err)
	if n != 1 {
		t.Fatalf("erased = %d", n)
	}
	if got := r.get(old.ID); got.ErasedAt == nil || got.FirstName != "" || got.Phone != domain.ErasedPhone(old.ID) {
		t.Fatalf("old = %+v", got)
	}
	if got := r.get(again.ID); got.ErasedAt != nil {
		t.Fatal("an applicant who applied again was erased")
	}
	if got := r.get(recent.ID); got.ErasedAt != nil {
		t.Fatal("a recent rejection was erased")
	}
	for _, topic := range topics {
		if topic == domain.UserDeactivatedTopic {
			t.Fatal("a rejected applicant's erasure told the modules they left")
		}
	}

	zero := 0
	_, err = r.users.SaveApplicationSettings(ctx, domain.ApplicationSettings{PendingCap: 200, RejectedEraseDays: &zero}, actor(r.admin))
	r.must(err)
	r.clock.Advance(400 * 24 * time.Hour)
	if n, err = r.users.EraseRejected(ctx); err != nil || n != 0 {
		t.Fatalf("0 days: %d %v", n, err)
	}
}
