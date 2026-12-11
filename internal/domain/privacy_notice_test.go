package domain_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/locales"
)

// noticeEnv is a privacy env with a notifier and two admins the bot can reach: one in English, one without a
// language (the community's, Ukrainian).
type noticeEnv struct {
	*privacyEnv
	admins []domain.User
}

func newNoticeEnv(t *testing.T) *noticeEnv {
	t.Helper()
	e := &noticeEnv{privacyEnv: newPrivacyEnv(t)}
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: func(context.Context) string { return "uk" }}
	for i, loc := range []string{"en", ""} {
		a := e.mkUser("+38050000010"+string(rune('0'+i)), func(u *domain.User) { u.IsAdmin, u.Locale = true, loc })
		e.link(a, "90"+string(rune('0'+i)))
		e.admins = append(e.admins, a)
	}
	// A disabled admin hears nothing.
	off := e.mkUser("+380500000109", func(u *domain.User) { u.IsAdmin, u.Status = true, domain.StatusDisabled })
	e.link(off, "909")
	return e
}

func (e *noticeEnv) withdrawAccount() {
	e.t.Helper()
	e.give(e.required(domain.PurposeAccount).Document, domain.ViaWeb)
	if _, err := e.svc.Withdraw(ctx, e.user, domain.PurposeAccount, domain.ViaWeb, domain.Actor{UserID: &e.user}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *noticeEnv) notices() []domain.OutboxItem {
	e.t.Helper()
	var out []domain.OutboxItem
	for _, to := range append([]int64{0}, e.admins[0].ID, e.admins[1].ID) {
		items, err := e.r.Outbox.ListByOrigin(ctx, domain.ConsentNoticeOrigin(e.user, to))
		if err != nil {
			e.t.Fatal(err)
		}
		out = append(out, items...)
	}
	return out
}

func (e *noticeEnv) route(kind string, r domain.NoticeRoute) {
	e.t.Helper()
	if err := e.r.Notifications.Save(ctx, domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{kind: r}}); err != nil {
		e.t.Fatal(err)
	}
}

func TestWithdrawingMembershipTellsEveryAdmin(t *testing.T) {
	e := newNoticeEnv(t)
	e.withdrawAccount()
	got := e.notices()
	if len(got) != 2 {
		t.Fatalf("notices = %+v", got)
	}
	en, uk := got[0], got[1]
	if *en.UserID != e.admins[0].ID || !strings.Contains(en.Msg.Text, "Олена Тест withdrew the consent") ||
		!strings.Contains(en.Msg.Text, "deactivates nobody") || strings.Contains(en.Msg.Text, "+380") {
		t.Errorf("English notice = %q", en.Msg.Text)
	}
	if *uk.UserID != e.admins[1].ID || !strings.Contains(uk.Msg.Text, "відкликано згоду «Участь у громаді»") {
		t.Errorf("Ukrainian notice = %q", uk.Msg.Text)
	}
	want := "https://h.example/admin/users/" + itoa(e.user) + "?tab=consents"
	if len(en.Msg.Buttons) != 1 || en.Msg.Buttons[0].URL != want {
		t.Errorf("button = %+v, want %s", en.Msg.Buttons, want)
	}
}

func TestConsentNoticeSaysWhenTheDataIsHandled(t *testing.T) {
	e := newNoticeEnv(t)
	// t.money: the module handles its data itself, here after a month.
	admin := domain.Actor{UserID: &e.user}
	if err := e.svc.Fill(ctx, "ua", admin); err != nil {
		t.Fatal(err)
	}
	v, _ := e.svc.Admin(ctx, "uk")
	rules := v.Draft.Rules
	r := rules.Categories[privacy.CategoryFinance]
	r.Retention, r.OnWithdraw = "P1M", privacy.WithdrawDelete
	rules.Categories[privacy.CategoryFinance] = r
	if err := e.svc.SaveDraft(ctx, domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: privacy.ControllerPerson, Name: "Admin", Contact: "a@b.c"}, Rules: rules}, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishDraft(ctx, false, admin); err != nil {
		t.Fatal(err)
	}
	e.give(e.required("t.money").Document, domain.ViaWeb)
	if _, err := e.svc.Withdraw(ctx, e.user, "t.money", domain.ViaWeb, admin); err != nil {
		t.Fatal(err)
	}
	got := e.notices()
	date := e.clock.Now().AddDate(0, 1, 0).Format("2006-01-02")
	if len(got) != 2 || !strings.Contains(got[0].Msg.Text, "(delete) on "+date) {
		t.Fatalf("notices = %+v", got)
	}
}

func TestOptionalConsentTellsNobody(t *testing.T) {
	e := newNoticeEnv(t)
	e.give(e.required("t.optional").Document, domain.ViaWeb)
	if _, err := e.svc.Withdraw(ctx, e.user, "t.optional", domain.ViaWeb, domain.Actor{UserID: &e.user}); err != nil {
		t.Fatal(err)
	}
	if got := e.notices(); len(got) != 0 {
		t.Fatalf("notices = %+v", got)
	}
	if list, _ := e.svc.ConsentsEnded(ctx); len(list) != 0 {
		t.Errorf("overview = %+v", list)
	}
}

func TestConsentNoticeFollowsTheRoute(t *testing.T) {
	e := newNoticeEnv(t)
	e.route(domain.NoticeConsent, domain.NoticeRoute{To: domain.NoticeToOff})
	e.withdrawAccount()
	if got := e.notices(); len(got) != 0 {
		t.Fatalf("off: notices = %+v", got)
	}

	// To a label: its people get it privately, in the community's language.
	e2 := newNoticeEnv(t)
	l := domain.Label{Name: "privacy", CreatedAt: e2.clock.Now(), UpdatedAt: e2.clock.Now()}
	if err := e2.r.Labels.Create(ctx, &l); err != nil {
		t.Fatal(err)
	}
	if err := e2.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: e2.admins[0].ID}, []int64{l.ID}); err != nil {
		t.Fatal(err)
	}
	e2.route(domain.NoticeConsent, domain.NoticeRoute{To: domain.NoticeToLabels, LabelIDs: []int64{l.ID}})
	e2.withdrawAccount()
	got := e2.notices()
	if len(got) != 1 || *got[0].UserID != e2.admins[0].ID || got[0].LabelID == nil || *got[0].LabelID != l.ID ||
		!strings.Contains(got[0].Msg.Text, "відкликано згоду") {
		t.Fatalf("label: notices = %+v", got)
	}
}

func TestExpiredMembershipTellsAdminsAndShowsOnOverview(t *testing.T) {
	e := newNoticeEnv(t)
	admin := domain.Actor{UserID: &e.user}
	if err := e.svc.Fill(ctx, "ua", admin); err != nil {
		t.Fatal(err)
	}
	v, _ := e.svc.Admin(ctx, "uk")
	rules := v.Draft.Rules
	r := rules.Categories[privacy.CategoryAccount]
	r.Expires = "P1Y"
	rules.Categories[privacy.CategoryAccount] = r
	if err := e.svc.SaveDraft(ctx, domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: privacy.ControllerPerson, Name: "Admin", Contact: "a@b.c"}, Rules: rules}, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishDraft(ctx, false, admin); err != nil {
		t.Fatal(err)
	}
	e.give(e.required(domain.PurposeAccount).Document, domain.ViaWeb)
	if list, _ := e.svc.ConsentsEnded(ctx); len(list) != 0 {
		t.Fatalf("overview before = %+v", list)
	}
	e.clock.Advance(366 * 24 * time.Hour)
	if _, err := e.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	got := e.notices()
	if len(got) != 2 || !strings.Contains(got[0].Msg.Text, "expired") {
		t.Fatalf("notices = %+v", got)
	}
	// The next sweep tells nobody again.
	if _, err := e.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if again := e.notices(); len(again) != 2 {
		t.Fatalf("after a second sweep: %d notices", len(again))
	}
	list, err := e.svc.ConsentsEnded(ctx)
	if err != nil || len(list) != 1 || list[0].UserID != e.user || list[0].Name != "Олена Тест" ||
		len(list[0].Purposes) != 1 || list[0].Purposes[0] != domain.PurposeAccount {
		t.Fatalf("overview = %+v, %v", list, err)
	}
	// Disabling the account takes them off the overview.
	u := e.get(e.user)
	u.Status = domain.StatusDisabled
	if err := e.r.Users.Update(ctx, &u); err != nil {
		t.Fatal(err)
	}
	if list, _ := e.svc.ConsentsEnded(ctx); len(list) != 0 {
		t.Errorf("overview after disabling = %+v", list)
	}
}
