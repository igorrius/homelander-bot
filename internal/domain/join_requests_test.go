package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The panel lists pending join requests with how far each person got, and lets them in or declines (#391).
func TestJoinRequestsInThePanel(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	adm := &fakeAdmitter{}
	chats := &domain.ChatService{R: e.r, Now: e.clock.Now, Admitters: map[string]domain.ChatAdmitter{"telegram": adm}}
	boss := e.mkUser("+380500000099", admin)
	ask := func(external, name string, shown bool) {
		t.Helper()
		rt.OnJoinRequest(ctx, "telegram", "-100", external, e.clock.t, domain.JoinRequester{Name: name, Username: "u" + external, FormShown: shown})
	}
	pending := e.mkUser("+380500000003", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(pending, "603")
	ask("603", "Applicant", true)
	ask("701", "No form", false)
	ask("702", "Shown", true)
	ask("703", "Opened", true)
	chats.JoinFormOpened(ctx, "telegram", "703")
	chats.JoinFormOpened(ctx, "telegram", "701") // no form shown: stays no_form
	ask("704", "Phone", true)
	e.must(e.r.RegTokens.Create(ctx, &domain.RegistrationToken{TokenHash: []byte("h704"), ChannelType: "telegram", ExternalID: "704",
		ChatID: "704", Phone: "+380500000704", ExpiresAt: e.clock.t.Add(time.Hour), CreatedAt: e.clock.t}))
	// Another chat's request, and one older than requests are kept: not listed.
	rt.OnJoinRequest(ctx, "telegram", "-999", "705", e.clock.t, domain.JoinRequester{Name: "Unknown chat"})
	ask("706", "Old", false)
	e.must(e.r.JoinRequests.Save(ctx, domain.JoinRequest{ChatID: ch.ID, UserExternalID: "706", Name: "Old", At: e.clock.t.Add(-31 * 24 * time.Hour)}))

	list, err := chats.JoinRequests(ctx)
	e.must(err)
	got := map[string]domain.JoinRequestView{}
	for _, v := range list {
		got[v.Name] = v
	}
	want := map[string]domain.JoinStage{"Applicant": domain.JoinRegistered, "No form": domain.JoinNoForm, "Shown": domain.JoinFormShown,
		"Opened": domain.JoinFormOpened, "Phone": domain.JoinPhoneShared}
	if len(got) != len(want) {
		t.Fatalf("list = %+v", list)
	}
	for name, stage := range want {
		if got[name].Stage != stage || got[name].ChatTitle != "House" {
			t.Errorf("%s: %+v", name, got[name])
		}
	}
	if u := got["Applicant"].User; u == nil || u.ID != pending.ID || got["Applicant"].Username != "u603" {
		t.Errorf("applicant = %+v", got["Applicant"])
	}

	// Let in: Telegram is asked, the request is forgotten, the audit says who did it.
	e.must(chats.DecideJoinRequest(ctx, got["Applicant"].ID, true, actor(boss)))
	if len(adm.approved) != 1 || adm.approved[0] != "-100/603" {
		t.Fatalf("approved = %v", adm.approved)
	}
	e.must(chats.DecideJoinRequest(ctx, got["Shown"].ID, false, actor(boss)))
	if len(adm.declined) != 1 || adm.declined[0] != "-100/702" {
		t.Fatalf("declined = %v", adm.declined)
	}
	entries, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ChatTarget(ch.ID), Limit: 10})
	e.must(err)
	var actions []string
	for _, a := range entries {
		actions = append(actions, a.Action)
	}
	if len(actions) < 2 || actions[0] != domain.ActJoinRequestDeclined || actions[1] != domain.ActJoinRequestApproved {
		t.Errorf("audit = %v", actions)
	}
	if err := chats.DecideJoinRequest(ctx, got["Applicant"].ID, true, actor(boss)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("decided twice: %v", err)
	}
	// Telegram has no such request any more: it is forgotten and the panel says so.
	adm.err = errors.New("Bad Request: HIDE_REQUESTER_MISSING")
	if err := chats.DecideJoinRequest(ctx, got["Opened"].ID, true, actor(boss)); !errors.Is(err, domain.ErrJoinRequestGone) {
		t.Errorf("missing: %v", err)
	}
	adm.err = &domain.ModerationError{Kind: domain.ModNoRights, Err: errors.New("not enough rights")}
	if err := chats.DecideJoinRequest(ctx, got["Phone"].ID, true, actor(boss)); !errors.Is(err, domain.ErrNoInviteRights) {
		t.Errorf("no rights: %v", err)
	}
	list, err = chats.JoinRequests(ctx)
	e.must(err)
	if len(list) != 2 {
		t.Errorf("left = %+v", list)
	}
	// A new request replaces the old one and starts over.
	ask("704", "Phone", false)
	list, err = chats.JoinRequests(ctx)
	e.must(err)
	for _, v := range list {
		if v.Name == "Phone" && (v.FormShownAt != nil || v.Stage != domain.JoinPhoneShared) {
			t.Errorf("again = %+v", v)
		}
	}
}

// Someone who got the registration form with their join request and didn't send it in time is declined, so they ask
// again (#391); people who applied, and requests without the form, wait for the admins.
func TestExpireJoinForms(t *testing.T) {
	t.Parallel()
	e, rt, ch, _ := messagesEnv(t)
	adm := &fakeAdmitter{}
	chats := &domain.ChatService{R: e.r, Now: e.clock.Now, Admitters: map[string]domain.ChatAdmitter{"telegram": adm}}
	boss := e.mkUser("+380500000099", admin)
	ask := func(external string, shown bool) {
		t.Helper()
		rt.OnJoinRequest(ctx, "telegram", "-100", external, e.clock.t, domain.JoinRequester{Name: "N" + external, FormShown: shown})
	}
	applied := e.mkUser("+380500000003", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	e.link(applied, "603")
	ask("603", true)
	ask("701", false)
	ask("702", true)

	e.clock.Advance(59 * time.Minute)
	n, err := chats.ExpireJoinForms(ctx)
	e.must(err)
	if n != 0 || len(adm.declined) != 0 {
		t.Fatalf("too early: %d %v", n, adm.declined)
	}
	e.clock.Advance(2 * time.Minute)
	n, err = chats.ExpireJoinForms(ctx)
	e.must(err)
	if n != 1 || len(adm.declined) != 1 || adm.declined[0] != "-100/702" {
		t.Fatalf("expired: %d %v", n, adm.declined)
	}
	list, err := chats.JoinRequests(ctx)
	e.must(err)
	if len(list) != 2 {
		t.Errorf("left = %+v", list)
	}
	entries, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.ChatTarget(ch.ID), Limit: 5})
	e.must(err)
	if len(entries) == 0 || entries[0].Action != domain.ActJoinRequestExpired {
		t.Errorf("audit = %+v", entries)
	}

	// 0 hours: nobody is declined.
	zero := 0
	_, err = e.users.SaveApplicationSettings(ctx, domain.ApplicationSettings{PendingCap: 200, JoinFormHours: &zero}, actor(boss))
	e.must(err)
	ask("704", true)
	e.clock.Advance(80 * time.Hour)
	n, err = chats.ExpireJoinForms(ctx)
	e.must(err)
	if n != 0 {
		t.Errorf("off: %d", n)
	}
	// Out of range is refused; leaving the hours out keeps them.
	big := domain.MaxJoinFormHours + 1
	if _, err := e.users.SaveApplicationSettings(ctx, domain.ApplicationSettings{PendingCap: 200, JoinFormHours: &big}, actor(boss)); err == nil {
		t.Error("too many hours accepted")
	}
	_, err = e.users.SaveApplicationSettings(ctx, domain.ApplicationSettings{PendingCap: 150}, actor(boss))
	e.must(err)
	st, err := e.users.ApplicationSettings(ctx)
	e.must(err)
	if st.JoinFormHours == nil || *st.JoinFormHours != 0 || st.PendingCap != 150 {
		t.Errorf("settings = %+v", st)
	}
}
