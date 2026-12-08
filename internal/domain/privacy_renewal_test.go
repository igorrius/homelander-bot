package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/locales"
)

// A material edition sends everyone who agreed before the new text in the bot; the Overview counts who still has
// to agree, and an admin can remind them again, at most once in the gap.
func TestConsentRenewalReachesPeopleInTheBot(t *testing.T) {
	e := newPrivacyEnv(t)
	tr, _ := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	e.svc.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: e.svc.DefaultLocale}
	if err := e.r.Channels.Create(ctx, &domain.Channel{UserID: e.user, Type: "telegram", ExternalID: "77", ChatID: "77",
		LinkedAt: e.clock.Now()}); err != nil {
		t.Fatal(err)
	}
	// Someone who agreed but has no bot, and someone who never agreed: only the first is counted.
	other := domain.User{Phone: "+380501112244", FirstName: "Ігор", Status: domain.StatusActive, Source: domain.SourceAdmin,
		CreatedAt: e.clock.Now(), UpdatedAt: e.clock.Now()}
	never := other
	never.Phone = "+380501112255"
	for _, u := range []*domain.User{&other, &never} {
		if err := e.r.Users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	doc := e.required("t.money").Document
	e.give(doc, domain.ViaWeb)
	if _, err := e.svc.Give(ctx, domain.GiveInput{UserID: &other.ID, DocumentID: doc.ID, Via: domain.ViaWeb},
		domain.Actor{UserID: &other.ID}); err != nil {
		t.Fatal(err)
	}
	if st, err := e.svc.Renewals(ctx); err != nil || st.People != 0 {
		t.Fatalf("before a new edition: %+v, %v", st, err)
	}

	// A new controller changes the consent texts; the admin marks it material.
	admin := domain.Actor{UserID: &e.user}
	e.clock.Advance(time.Hour)
	if err := e.svc.Fill(ctx, "ua", admin); err != nil {
		t.Fatal(err)
	}
	v, _ := e.svc.Admin(ctx, "uk")
	in := domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: privacy.ControllerOrganization, Name: "ОСББ Нове",
		Contact: "a@example.org"}, Rules: v.Draft.Rules}
	if err := e.svc.SaveDraft(ctx, in, admin); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(time.Minute)
	if _, err := e.svc.PublishDraft(ctx, true, admin); err != nil {
		t.Fatal(err)
	}
	items, _ := e.r.Outbox.ListByOrigin(ctx, "privacy:t.money")
	if len(items) != 1 || !strings.HasPrefix(items[0].Msg.Text, "🔔 Текст згоди змінився") ||
		!strings.Contains(items[0].Msg.Text, "ОСББ Нове") || !strings.HasPrefix(items[0].Msg.Keyboard[0][0].Data, "prv:g:") {
		t.Fatalf("renewal message = %+v", items)
	}
	st, err := e.svc.Renewals(ctx)
	if err != nil || st.People != 2 || st.Reachable != 1 || st.LastReminded == nil || st.NextReminder != nil {
		t.Fatalf("after publishing: %+v, %v", st, err)
	}

	// The reminder sent on publishing doesn't hold the admin's button back; the button does, for the gap.
	e.clock.Advance(time.Minute)
	if n, err := e.svc.RemindRenewals(ctx, admin); err != nil || n != 1 {
		t.Fatalf("remind = %d, %v", n, err)
	}
	var ve *domain.ValidationError
	if _, err := e.svc.RemindRenewals(ctx, admin); !errors.As(err, &ve) || ve.Fields["remind"] != "too_soon" {
		t.Fatalf("second remind = %v", err)
	}
	if st, _ := e.svc.Renewals(ctx); st.NextReminder == nil {
		t.Error("no next reminder time within the gap")
	}

	// Agreeing in the bot takes the person off the count.
	items, _ = e.r.Outbox.ListByOrigin(ctx, "privacy:t.money")
	if _, err := e.svc.OnButton(ctx, "telegram", "77", "", items[len(items)-1].Msg.Keyboard[0][0].Data); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.svc.Renewals(ctx); st.People != 1 || st.Reachable != 0 {
		t.Errorf("after agreeing: %+v", st)
	}
	e.clock.Advance(domain.RenewalRemindGap)
	if n, err := e.svc.RemindRenewals(ctx, admin); err != nil || n != 0 {
		t.Errorf("after the gap = %d, %v", n, err)
	}
}
