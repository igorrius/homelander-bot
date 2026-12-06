package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

func draftText(t *testing.T, v domain.PrivacyAdminView, kind, purpose, locale string) domain.PrivacyText {
	t.Helper()
	for _, x := range v.Texts {
		if x.Kind == kind && x.Purpose == purpose && x.Locale == locale {
			return x
		}
	}
	t.Fatalf("no text %s %s %s", kind, purpose, locale)
	return domain.PrivacyText{}
}

func TestPrivacyAdminFillEditPublish(t *testing.T) {
	e := newPrivacyEnv(t)
	admin := domain.Actor{UserID: &e.user}
	v, err := e.svc.Admin(ctx, "uk")
	if err != nil || v.Configured || v.Draft != nil || len(v.Purposes) == 0 {
		t.Fatalf("view = %+v, %v", v, err)
	}
	if x := draftText(t, v, domain.DocConsent, "t.money", "uk"); x.Current == nil || x.Draft != nil {
		t.Fatalf("text before a draft = %+v", x)
	}
	if err := e.svc.Fill(ctx, "nope", admin); err == nil {
		t.Fatal("an unknown pack filled")
	}
	if err := e.svc.Fill(ctx, "ua", admin); err != nil {
		t.Fatal(err)
	}
	// The draft changes nothing in force.
	before := e.required("t.money")

	// Moderation by consent: the pack has no text for it, so the admin must write one.
	rules := privacy.Rules{NoticeFields: []string{"controller"}, Categories: map[string]privacy.Rule{}}
	v, _ = e.svc.Admin(ctx, "uk")
	for c, r := range v.Draft.Rules.Categories {
		rules.Categories[c] = r
	}
	rules.Categories[privacy.CategoryModeration] = privacy.Rule{Basis: privacy.BasisConsent, Ask: privacy.AskFirstUse}
	in := domain.PrivacyDraftInput{Controller: privacy.Controller{Name: " ОСББ Тест ", Contact: ""}, Rules: rules}
	if err := e.svc.SaveDraft(ctx, in, admin); err != nil {
		t.Fatal(err)
	}
	v, _ = e.svc.Admin(ctx, "uk")
	if v.Draft.Controller.Name != "ОСББ Тест" {
		t.Errorf("controller = %+v", v.Draft.Controller)
	}
	if x := draftText(t, v, domain.DocConsent, domain.PurposeModeration, "uk"); x.Draft == nil || x.Draft.Body != "" {
		t.Fatalf("moderation text = %+v", x)
	}
	if x := draftText(t, v, domain.DocPolicy, "", "uk"); !strings.Contains(x.Draft.Body, "ОСББ Тест") {
		t.Errorf("the draft policy does not follow the controller")
	}
	var ve *domain.ValidationError
	if _, err := e.svc.PublishDraft(ctx, false, admin); !errors.As(err, &ve) || ve.Fields["contact"] != "required" ||
		ve.Fields["kind"] != "required" || ve.Fields["texts"] != "missing" {
		t.Fatalf("publish without kind, contact and texts = %v", err)
	}
	in.Controller.Contact, in.Controller.Kind = "admin@example.org", privacy.ControllerOrganization
	if err := e.svc.SaveDraft(ctx, in, admin); err != nil {
		t.Fatal(err)
	}
	for _, loc := range []string{"uk", "en"} {
		if err := e.svc.SaveDraftText(ctx, domain.DocConsent, domain.PurposeModeration, loc, "Згода на модерацію.", admin); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.svc.SaveDraftText(ctx, domain.DocConsent, "t.money", "uk", "Мій текст про внески.", admin); err != nil {
		t.Fatal(err)
	}
	// A hand-written text survives the next save of the rules.
	if err := e.svc.SaveDraft(ctx, in, admin); err != nil {
		t.Fatal(err)
	}
	v, _ = e.svc.Admin(ctx, "uk")
	if x := draftText(t, v, domain.DocConsent, "t.money", "uk"); x.Draft.Body != "Мій текст про внески.\n" || x.Draft.CreatedBy == nil {
		t.Fatalf("hand-written text = %+v", x.Draft)
	}
	if err := e.svc.SaveDraftText(ctx, domain.DocConsent, "nope", "uk", "x", admin); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("text of an unknown purpose: %v", err)
	}
	rs, err := e.svc.PublishDraft(ctx, true, admin)
	if err != nil {
		t.Fatal(err)
	}
	if rs.PublishedBy == nil || rs.Version != 2 || rs.Controller.Contact != "admin@example.org" {
		t.Errorf("published = %+v", rs)
	}
	v, _ = e.svc.Admin(ctx, "uk")
	if !v.Configured || v.Draft != nil {
		t.Errorf("after publish: configured %v, draft %v", v.Configured, v.Draft)
	}
	// The changed consent text asks again; the moderation now asks for consent.
	after := e.required("t.money")
	if after.Document.ID == before.Document.ID || after.Document.Body != "Мій текст про внески.\n" || !after.Document.Material {
		t.Errorf("consent after publish = %+v", after.Document)
	}
	if cr := e.required(domain.PurposeModeration); cr.Document.Body != "Згода на модерацію.\n" {
		t.Errorf("moderation text = %q", cr.Document.Body)
	}
	// A new draft keeps the hand-written texts; one that changes nothing publishes no text.
	if err := e.svc.SaveDraft(ctx, in, admin); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.PublishDraft(ctx, false, admin); err != nil {
		t.Fatal(err)
	}
	if d, _ := e.r.Privacy.CurrentDocument(ctx, domain.DocConsent, "t.money", "uk"); d.ID != after.Document.ID {
		t.Errorf("an unchanged text got a new version %d", d.Version)
	}
	// Ensure under the admin's rules leaves their texts alone.
	if err := e.svc.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if d, _ := e.r.Privacy.CurrentDocument(ctx, domain.DocConsent, "t.money", "uk"); d.ID != after.Document.ID {
		t.Errorf("Ensure replaced the admin's text")
	}
}

func TestPrivacyAdminDiscardAndReset(t *testing.T) {
	e := newPrivacyEnv(t)
	admin := domain.Actor{UserID: &e.user}
	if err := e.svc.DiscardDraft(ctx, admin); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("discard without a draft: %v", err)
	}
	if err := e.svc.SaveDraftText(ctx, domain.DocPolicy, "", "uk", "Політика.", admin); err != nil {
		t.Fatal(err)
	}
	v, _ := e.svc.Admin(ctx, "uk")
	if v.Draft == nil || v.Draft.SourcePack != "ua" {
		t.Fatalf("draft = %+v", v.Draft)
	}
	if err := e.svc.SaveDraftText(ctx, domain.DocPolicy, "", "uk", "  ", admin); err != nil {
		t.Fatal(err)
	}
	v, _ = e.svc.Admin(ctx, "uk")
	if x := draftText(t, v, domain.DocPolicy, "", "uk"); x.Draft.CreatedBy != nil || x.Draft.SHA256 != x.Current.SHA256 {
		t.Errorf("reset text = %+v", x.Draft)
	}
	if err := e.svc.DiscardDraft(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if v, _ = e.svc.Admin(ctx, "uk"); v.Draft != nil {
		t.Error("the draft is still there")
	}
	if err := e.svc.Fill(ctx, privacy.EmptyPack, admin); err != nil {
		t.Fatal(err)
	}
	v, _ = e.svc.Admin(ctx, "uk")
	if v.Draft.SourcePack != privacy.EmptyPack || v.Ruleset.SourcePack != "ua" {
		t.Errorf("draft %s, in force %s", v.Draft.SourcePack, v.Ruleset.SourcePack)
	}
}

func TestPrivacyAdminShowsOnlyLanguagesInUse(t *testing.T) {
	e := newPrivacyEnv(t)
	tr := e.svc.I18n.(*i18n.Bundle)
	langs := func() map[string]bool {
		v, err := e.svc.Admin(ctx, "uk")
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, x := range v.Texts {
			m[x.Locale] = true
		}
		return m
	}
	if got := langs(); !got["uk"] || !got["en"] {
		t.Fatalf("both languages on = %v", got)
	}
	tr.SetEnabled([]string{"uk"}, "uk")
	if got := langs(); !got["uk"] || got["en"] {
		t.Errorf("english off = %v", got)
	}
	// Turned back on, its texts are there again.
	tr.SetEnabled(nil, "")
	if got := langs(); !got["en"] {
		t.Errorf("english back = %v", got)
	}
}

// Natural persons running the site are the controller; processors get their own section.
func TestPrivacyControllerIsAPersonWithProcessors(t *testing.T) {
	e := newPrivacyEnv(t)
	admin := domain.Actor{UserID: &e.user}
	if err := e.r.Site.Save(ctx, domain.SiteSettings{CommunityName: domain.LocalizedText{"uk": "Громада будинку 7"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Fill(ctx, "ua", admin); err != nil {
		t.Fatal(err)
	}
	v, _ := e.svc.Admin(ctx, "uk")
	bad := domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: "club", Name: "X", Contact: "x"}, Rules: v.Draft.Rules}
	var ve *domain.ValidationError
	if err := e.svc.SaveDraft(ctx, bad, admin); !errors.As(err, &ve) || ve.Fields["kind"] != "invalid" {
		t.Fatalf("unknown kind saved: %v", err)
	}
	in := domain.PrivacyDraftInput{Controller: privacy.Controller{Kind: privacy.ControllerPerson, Name: "Олена Приклад",
		Code: "12345678", Contact: "olena@example.org", Processors: []privacy.Processor{
			{Name: " Хостинг Приклад ", Purpose: "сервер сайту", Country: "ЄС"}, {Name: "  "}}}, Rules: v.Draft.Rules}
	if err := e.svc.SaveDraft(ctx, in, admin); err != nil {
		t.Fatal(err)
	}
	v, _ = e.svc.Admin(ctx, "uk")
	if c := v.Draft.Controller; c.Code != "" || len(c.Processors) != 1 || c.Processors[0].Name != "Хостинг Приклад" {
		t.Fatalf("controller = %+v", c)
	}
	pol := draftText(t, v, domain.DocPolicy, "", "uk").Draft.Body
	for _, want := range []string{"**Олена Приклад**, фізична особа", "«Громада будинку 7»", "за дорученням володільця",
		"- **Хостинг Приклад**: сервер сайту (ЄС)"} {
		if !strings.Contains(pol, want) {
			t.Errorf("policy has no %q:\n%s", want, pol)
		}
	}
	if strings.Contains(pol, "12345678") {
		t.Errorf("a person's policy shows a registration code")
	}
	consent := draftText(t, v, domain.DocConsent, "t.money", "uk").Draft.Body
	if !strings.HasPrefix(consent, "Я даю згоду володільцю персональних даних (Олена Приклад)") {
		t.Errorf("consent = %s", consent)
	}
}
