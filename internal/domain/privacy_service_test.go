package domain_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/locales"
)

type privacyEnv struct {
	*env
	svc       *domain.PrivacyService
	withdrawn []string // "<purpose>:<user>:<mode>"
	user      int64
}

func newPrivacyEnv(t *testing.T) *privacyEnv {
	t.Helper()
	e := &privacyEnv{env: newEnv(t)}
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	packs, err := privacy.Builtin()
	if err != nil {
		t.Fatal(err)
	}
	onWithdraw := func(code string) func(context.Context, int64, string) error {
		return func(_ context.Context, user int64, mode string) error {
			e.withdrawn = append(e.withdrawn, code+":"+strings.TrimSpace(string(rune('0'+user)))+":"+mode)
			return nil
		}
	}
	modules := &domain.ModuleService{R: e.r, Now: e.clock.Now, Defs: []domain.ModuleDef{{Code: "t", DefaultEnabled: true,
		Purposes: []domain.Purpose{
			{Code: "t.money", Category: privacy.CategoryFinance, TitleKey: "privacy.purpose.contributions.title",
				DataKeys: []string{"privacy.data.amount"}, OnWithdraw: onWithdraw("t.money")},
			{Code: "t.papers", Category: privacy.CategoryVerification, TitleKey: "privacy.purpose.propertyVerification.title",
				DataKeys: []string{"privacy.data.ownershipDocuments"}, ThirdParty: true, OnWithdraw: onWithdraw("t.papers")},
			{Code: domain.PurposeOpenVote, Category: privacy.CategoryVisibility, TitleKey: "privacy.purpose.openVote.title"},
			{Code: domain.PurposeModeration, Category: privacy.CategoryModeration, TitleKey: "privacy.purpose.moderation.title"},
			{Code: "t.optional", Category: privacy.CategoryFinance, TitleKey: "privacy.purpose.contributions.title",
				DataKeys: []string{"privacy.data.amount"}, Optional: true},
		}}}}
	e.svc = &domain.PrivacyService{R: e.r, Now: e.clock.Now, Modules: modules, I18n: tr, Packs: packs, DefaultPack: "ua",
		Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://h.example/",
		DefaultLocale: func(context.Context) string { return "uk" }}
	if err := e.svc.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	u := domain.User{Phone: "+380501112233", FirstName: "Олена", LastName: "Тест", Status: domain.StatusActive,
		Source: domain.SourceAdmin, CreatedAt: e.clock.Now(), UpdatedAt: e.clock.Now()}
	if err := e.r.Users.Create(ctx, &u); err != nil {
		t.Fatal(err)
	}
	e.user = u.ID
	return e
}

// required asks for consent and returns the text to show; it fails when no consent is required.
func (e *privacyEnv) required(purpose string) *domain.ConsentRequiredError {
	e.t.Helper()
	err := e.svc.Require(ctx, e.user, purpose, "uk")
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) {
		e.t.Fatalf("Require(%s) = %v, want consent required", purpose, err)
	}
	return cr
}

func (e *privacyEnv) give(doc domain.PrivacyDocument, via string) domain.ConsentEvent {
	e.t.Helper()
	ev, err := e.svc.Give(ctx, domain.GiveInput{UserID: &e.user, DocumentID: doc.ID, Via: via,
		Evidence: map[string]any{"ip": "10.0.0.1"}}, domain.Actor{UserID: &e.user, IP: "10.0.0.1"})
	if err != nil {
		e.t.Fatal(err)
	}
	return ev
}

func TestPrivacyEnsurePublishesTheDefaultPackOnce(t *testing.T) {
	e := newPrivacyEnv(t)
	rs, err := e.r.Privacy.PublishedRuleset(ctx)
	if err != nil || rs.SourcePack != "ua" || rs.PublishedBy != nil || rs.Version != 1 {
		t.Fatalf("ruleset = %+v, %v", rs, err)
	}
	for _, want := range []struct{ kind, purpose string }{
		{domain.DocConsent, "users.account"}, {domain.DocConsent, "t.money"}, {domain.DocConsent, "t.papers"},
		{domain.DocAttestation, "t.papers"}, {domain.DocPolicy, ""}, {domain.DocNotice, domain.NoticeBotStart},
	} {
		for _, loc := range []string{"uk", "en"} {
			d, err := e.r.Privacy.CurrentDocument(ctx, want.kind, want.purpose, loc)
			if err != nil || d.Version != 1 || d.SHA256 == "" {
				t.Errorf("%s %s %s = %+v, %v", want.kind, want.purpose, loc, d, err)
			}
		}
	}
	for _, none := range []string{domain.PurposeOpenVote, domain.PurposeModeration, "auth.security", "backup.offsite"} {
		if _, err := e.r.Privacy.CurrentDocument(ctx, domain.DocConsent, none, "uk"); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("consent text for %s: %v", none, err)
		}
	}
	pol, _ := e.r.Privacy.CurrentDocument(ctx, domain.DocPolicy, "", "uk")
	for _, want := range []string{"адміністратори цього сайту", "Облік внесків", "законний інтерес", "ombudsman.gov.ua"} {
		if !strings.Contains(pol.Body, want) {
			t.Errorf("policy has no %q", want)
		}
	}
	if err := e.svc.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	if d, _ := e.r.Privacy.CurrentDocument(ctx, domain.DocPolicy, "", "uk"); d.Version != 1 {
		t.Errorf("a second Ensure made policy version %d", d.Version)
	}
}

// A community is not a legal person, so the default texts never name it as the controller.
func TestPrivacyDefaultTextsDoNotNameTheCommunityAsController(t *testing.T) {
	e := newPrivacyEnv(t)
	if err := e.r.Site.Save(ctx, domain.SiteSettings{CommunityName: domain.LocalizedText{"uk": "ЖК Сонячний"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct{ kind, purpose string }{{domain.DocConsent, "t.money"}, {domain.DocPolicy, ""}} {
		d, _ := e.r.Privacy.CurrentDocument(ctx, k.kind, k.purpose, "uk")
		if strings.Contains(d.Body, "ЖК Сонячний") || !strings.Contains(d.Body, "адміністратори цього сайту") {
			t.Fatalf("%s text = v%d\n%s", k.kind, d.Version, d.Body)
		}
	}
}

func TestPrivacyRequireGiveWithdraw(t *testing.T) {
	e := newPrivacyEnv(t)
	cr := e.required("t.money")
	if cr.Renewal || cr.Document.Locale != "uk" || !strings.Contains(cr.Document.Body, "Облік внесків") {
		t.Fatalf("required = %+v", cr)
	}
	ev := e.give(cr.Document, domain.ViaBot)
	if ev.Rule.OnWithdraw != privacy.WithdrawAnonymize || ev.RulesetID == 0 || ev.Evidence["ip"] != "10.0.0.1" {
		t.Fatalf("event = %+v", ev)
	}
	if err := e.svc.Require(ctx, e.user, "t.money", "uk"); err != nil {
		t.Fatalf("after consent: %v", err)
	}
	if _, err := e.svc.Withdraw(ctx, e.user, "t.money", domain.ViaWeb, domain.Actor{UserID: &e.user}); err != nil {
		t.Fatal(err)
	}
	if len(e.withdrawn) != 1 || !strings.HasSuffix(e.withdrawn[0], ":anonymize") {
		t.Fatalf("module saw %v", e.withdrawn)
	}
	if cr := e.required("t.money"); cr.Renewal {
		t.Error("a withdrawn consent reads as a renewal")
	}
	if _, err := e.svc.Withdraw(ctx, e.user, "t.money", domain.ViaWeb, domain.Actor{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second withdrawal: %v", err)
	}
	hist, _ := e.svc.History(ctx, e.user)
	if len(hist) != 2 || hist[0].Action != domain.ConsentGiven || hist[1].Action != domain.ConsentWithdrawn {
		t.Errorf("history = %+v", hist)
	}
	var audits int
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.UserTarget(e.user)})
	for _, a := range entries {
		if strings.HasPrefix(a.Action, "privacy.consent.") {
			audits++
		}
	}
	if audits != 2 {
		t.Errorf("audit entries = %d", audits)
	}
}

func TestPrivacyNoticeOnlyAndUnknownPurposes(t *testing.T) {
	e := newPrivacyEnv(t)
	for _, p := range []string{domain.PurposeOpenVote, domain.PurposeModeration, "auth.security"} {
		if err := e.svc.Require(ctx, e.user, p, "uk"); err != nil {
			t.Errorf("Require(%s) = %v", p, err)
		}
	}
	if err := e.svc.Require(ctx, e.user, "nope.nothing", "uk"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown purpose: %v", err)
	}
}

func TestPrivacyGiveChecksTheText(t *testing.T) {
	e := newPrivacyEnv(t)
	doc := e.required("t.money").Document
	try := func(in domain.GiveInput) error {
		_, err := e.svc.Give(ctx, in, domain.Actor{})
		return err
	}
	field := func(err error) string {
		var ve *domain.ValidationError
		if !errors.As(err, &ve) {
			return "no validation error: " + errFmt(err)
		}
		for f, r := range ve.Fields {
			return f + ":" + r
		}
		return ""
	}
	att, _ := e.r.Privacy.CurrentDocument(ctx, domain.DocAttestation, "t.papers", "uk")
	cases := map[string]struct {
		in   domain.GiveInput
		want string
	}{
		"no subject":   {domain.GiveInput{DocumentID: doc.ID, Via: domain.ViaWeb}, "subject:required"},
		"bad channel":  {domain.GiveInput{UserID: &e.user, DocumentID: doc.ID, Via: "fax"}, "via:invalid"},
		"unknown text": {domain.GiveInput{UserID: &e.user, DocumentID: 9999, Via: domain.ViaWeb}, "document:invalid"},
		"attestation":  {domain.GiveInput{UserID: &e.user, DocumentID: att.ID, Via: domain.ViaWeb}, "document:invalid"},
	}
	for name, c := range cases {
		if got := field(try(c.in)); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
	// A newer version supersedes the text the person saw.
	newer := domain.PrivacyDocument{RulesetID: doc.RulesetID, Kind: domain.DocConsent, Purpose: "t.money", Locale: "uk", Body: "v2",
		SHA256: "x", State: domain.PrivacyPublished, CreatedAt: e.clock.Now(), PublishedAt: ptr(e.clock.Now())}
	if err := e.r.Privacy.CreateDocument(ctx, &newer); err != nil {
		t.Fatal(err)
	}
	if got := field(try(domain.GiveInput{UserID: &e.user, DocumentID: doc.ID, Via: domain.ViaWeb})); got != "document:outdated" {
		t.Errorf("old text: %s", got)
	}
	// An application gives consent before it is a user.
	if _, err := e.svc.Give(ctx, domain.GiveInput{SubjectRef: "application:7", DocumentID: newer.ID, Via: domain.ViaWeb}, domain.Actor{}); err != nil {
		t.Errorf("application consent: %v", err)
	}
}

func errFmt(err error) string {
	if err == nil {
		return "nil"
	}
	return err.Error()
}

func TestPrivacyMaterialChangeAsksAgain(t *testing.T) {
	e := newPrivacyEnv(t)
	doc := e.required("t.money").Document
	e.give(doc, domain.ViaWeb)
	publish := func(material bool) {
		e.clock.Advance(time.Hour)
		d := domain.PrivacyDocument{RulesetID: doc.RulesetID, Kind: domain.DocConsent, Purpose: "t.money", Locale: "en",
			Body: "changed", SHA256: "y", Material: material, State: domain.PrivacyPublished, CreatedAt: e.clock.Now(),
			PublishedAt: ptr(e.clock.Now())}
		if err := e.r.Privacy.CreateDocument(ctx, &d); err != nil {
			t.Fatal(err)
		}
	}
	publish(false)
	if err := e.svc.Require(ctx, e.user, "t.money", "uk"); err != nil {
		t.Fatalf("after a minor change: %v", err)
	}
	publish(true)
	if cr := e.required("t.money"); !cr.Renewal {
		t.Error("a material change is not a renewal")
	}
	st, err := e.svc.State(ctx, e.user)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range st {
		if s.Purpose.Code == "t.money" && (s.Given || !s.Renewal || s.Last == nil) {
			t.Errorf("state = %+v", s)
		}
	}
}

func TestPrivacyAdminRulesWin(t *testing.T) {
	e := newPrivacyEnv(t)
	admin := e.user
	ua, _ := e.svc.Packs.Get("ua")
	rules := ua.Rules
	rules.Overrides = map[string]privacy.Rule{"t.money": {Expires: "P1Y", Form: []string{privacy.FormCheckbox}}}
	now := e.clock.Now()
	rs := domain.Ruleset{SourcePack: "ua", PackVersion: ua.Version, Rules: rules, State: domain.PrivacyPublished,
		Controller: privacy.Controller{Name: "ОСББ «Липи»", Contact: "lypy@example.org"},
		CreatedBy:  &admin, CreatedAt: now, PublishedBy: &admin, PublishedAt: &now}
	if err := e.r.Privacy.CreateRuleset(ctx, &rs); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	// The admin's rules do not rewrite existing texts.
	if d, _ := e.r.Privacy.CurrentDocument(ctx, domain.DocConsent, "t.money", "uk"); d.Version != 1 {
		t.Errorf("text rewritten under admin rules: v%d", d.Version)
	}
	doc := e.required("t.money").Document
	if _, err := e.svc.Give(ctx, domain.GiveInput{UserID: &e.user, DocumentID: doc.ID, Via: domain.ViaBot}, domain.Actor{}); err == nil {
		t.Error("a bot consent was accepted though the rule allows only a checkbox")
	}
	ev := e.give(doc, domain.ViaWeb)
	if ev.RulesetID != rs.ID || ev.Rule.Expires != "P1Y" {
		t.Errorf("event rule = %+v (ruleset %d)", ev.Rule, ev.RulesetID)
	}
	e.clock.Advance(366 * 24 * time.Hour)
	if cr := e.required("t.money"); !cr.Renewal {
		t.Error("an expired consent is not a renewal")
	}
}

// Every purpose the modules declare is well formed: a known category, a unique code under its
// module's prefix, and texts in every locale.
func TestModulePurposesAreWellFormed(t *testing.T) {
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	defs := []domain.ModuleDef{(&domain.FeedService{}).Def(), (&domain.SimplePageService{}).Def(), (&domain.PenaltyService{}).Def(),
		(&domain.PollService{}).Def(), (&domain.PropertyService{}).Def(), (&domain.ProjectService{}).Def()}
	seen := map[string]bool{}
	check := func(prefix string, p domain.Purpose) {
		if seen[p.Code] {
			t.Errorf("purpose %s declared twice", p.Code)
		}
		seen[p.Code] = true
		if prefix != "" && !strings.HasPrefix(p.Code, prefix+".") {
			t.Errorf("purpose %s is not under %s.", p.Code, prefix)
		}
		if !slices.Contains(privacy.Categories, p.Category) {
			t.Errorf("purpose %s: unknown category %q", p.Code, p.Category)
		}
		keys := append([]string{p.TitleKey, p.DescriptionKey}, p.DataKeys...)
		for _, loc := range []string{"uk", "en"} {
			for _, k := range keys {
				if k == "" || tr.T(loc, k, nil, nil) == k {
					t.Errorf("purpose %s: no %s text %q", p.Code, loc, k)
				}
			}
		}
	}
	for _, p := range domain.CorePurposes() {
		check("", p)
	}
	for _, d := range defs {
		for _, p := range d.Purposes {
			check(d.Code, p)
		}
	}
	for _, want := range []string{domain.PurposeContributions, domain.PurposePropertyVerification, domain.PurposeOpenVote, domain.PurposeModeration} {
		if !seen[want] {
			t.Errorf("purpose %s is not declared", want)
		}
	}
}

func (e *privacyEnv) application(doc int64, age bool) domain.Application {
	return domain.Application{Phone: "+380507770011", FirstName: "Іван", LastName: "Новий", PremiseID: e.apt(e.house, 3),
		StatusID: e.owner.ID, Consent: true, ConsentDocumentID: doc, AgeConfirmed: age, Locale: "uk"}
}

func TestApplyRecordsTheMembershipConsent(t *testing.T) {
	e := newPrivacyEnv(t)
	e.users.Privacy = e.svc
	doc, err := e.svc.Text(ctx, domain.DocConsent, domain.PurposeAccount, "uk")
	if err != nil {
		t.Fatal(err)
	}
	var ve *domain.ValidationError
	if err := e.users.Apply(ctx, e.application(doc.ID, false), domain.Actor{IP: "1.2.3.4"}); !errors.As(err, &ve) || ve.Fields["age"] != "required" {
		t.Fatalf("without the age: %v", err)
	}
	if err := e.users.Apply(ctx, e.application(doc.ID, true), domain.Actor{IP: "1.2.3.4"}); err != nil {
		t.Fatal(err)
	}
	u, err := e.r.Users.GetByPhone(ctx, "+380507770011")
	if err != nil {
		t.Fatal(err)
	}
	ev, err := e.r.Privacy.LastEvent(ctx, u.ID, domain.PurposeAccount)
	if err != nil || ev.Action != domain.ConsentGiven || *ev.DocumentID != doc.ID || ev.Via != domain.ViaWeb ||
		ev.Evidence["ip"] != "1.2.3.4" || ev.Evidence["ageConfirmed"] != true {
		t.Fatalf("consent = %+v, %v", ev, err)
	}
	if err := e.svc.Require(ctx, u.ID, domain.PurposeAccount, "uk"); err != nil {
		t.Errorf("after applying: %v", err)
	}
}

func TestApplyRefusesAReplacedConsentText(t *testing.T) {
	e := newPrivacyEnv(t)
	e.users.Privacy = e.svc
	old, _ := e.svc.Text(ctx, domain.DocConsent, domain.PurposeAccount, "uk")
	newer := domain.PrivacyDocument{RulesetID: old.RulesetID, Kind: domain.DocConsent, Purpose: domain.PurposeAccount, Locale: "uk",
		Body: "v2", SHA256: "z", State: domain.PrivacyPublished, CreatedAt: e.clock.Now(), PublishedAt: ptr(e.clock.Now())}
	if err := e.r.Privacy.CreateDocument(ctx, &newer); err != nil {
		t.Fatal(err)
	}
	var ve *domain.ValidationError
	if err := e.users.Apply(ctx, e.application(old.ID, true), domain.Actor{}); !errors.As(err, &ve) || ve.Fields["consent"] != "outdated" {
		t.Fatalf("old text: %v", err)
	}
	if _, err := e.r.Users.GetByPhone(ctx, "+380507770011"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the application was kept: %v", err)
	}
	// A text of another purpose is refused too.
	money, _ := e.svc.Text(ctx, domain.DocConsent, "t.money", "uk")
	if err := e.users.Apply(ctx, e.application(money.ID, true), domain.Actor{}); !errors.As(err, &ve) || ve.Fields["consent"] != "outdated" {
		t.Fatalf("another purpose's text: %v", err)
	}
	// 0 takes the current text.
	if err := e.users.Apply(ctx, e.application(0, true), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
}

func TestConsentInTheBot(t *testing.T) {
	e := newPrivacyEnv(t)
	tr, _ := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	e.svc.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: e.svc.DefaultLocale}
	if err := e.r.Channels.Create(ctx, &domain.Channel{UserID: e.user, Type: "telegram", ExternalID: "77", ChatID: "77",
		LinkedAt: e.clock.Now()}); err != nil {
		t.Fatal(err)
	}
	sent, err := e.svc.AskInBot(ctx, e.user, domain.PurposeAccount)
	if err != nil || !sent {
		t.Fatalf("ask = %v, %v", sent, err)
	}
	items, _ := e.r.Outbox.ListByOrigin(ctx, "privacy:"+domain.PurposeAccount)
	if len(items) != 1 || strings.Contains(items[0].Msg.Text, "**") || !strings.Contains(items[0].Msg.Text, "Участь у громаді") {
		t.Fatalf("message = %+v", items)
	}
	data := items[0].Msg.Keyboard[0][0].Data
	if got, _ := e.svc.OnButton(ctx, "telegram", "99", "", data); !got.Keep {
		t.Errorf("a stranger's press: %+v", got)
	}
	reply, err := e.svc.OnButton(ctx, "telegram", "77", "", data)
	if err != nil || reply.Keep || !strings.Contains(reply.Text, "Ви надали цю згоду") {
		t.Fatalf("reply = %+v, %v", reply, err)
	}
	ev, _ := e.r.Privacy.LastEvent(ctx, e.user, domain.PurposeAccount)
	if ev.Via != domain.ViaBot || ev.Action != domain.ConsentGiven {
		t.Errorf("event = %+v", ev)
	}
	if sent, _ := e.svc.AskInBot(ctx, e.user, domain.PurposeAccount); sent {
		t.Error("asked again after consent")
	}
	if _, err := e.svc.OnButton(ctx, "telegram", "77", "", "prv:x"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("foreign data: %v", err)
	}
}

func TestPlainText(t *testing.T) {
	got := domain.PlainText("# Title\n\n**Які дані:** x. See [the policy](https://h/p/privacy) or [https://a](https://a).")
	if want := "Title\n\nЯкі дані: x. See the policy (https://h/p/privacy) or https://a."; got != want {
		t.Errorf("PlainText = %q", got)
	}
}

func TestPrivacyCommandInTheBot(t *testing.T) {
	e := newPrivacyEnv(t)
	tr, _ := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	e.svc.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: e.svc.DefaultLocale}
	if err := e.r.Channels.Create(ctx, &domain.Channel{UserID: e.user, Type: "telegram", ExternalID: "77", ChatID: "77",
		LinkedAt: e.clock.Now()}); err != nil {
		t.Fatal(err)
	}
	if ok, err := e.svc.OnCommand(ctx, "telegram", "99", "99"); ok || err != nil {
		t.Errorf("a stranger's /privacy = %v, %v", ok, err)
	}
	e.give(e.required("t.money").Document, domain.ViaWeb)
	if ok, err := e.svc.OnCommand(ctx, "telegram", "77", "77"); !ok || err != nil {
		t.Fatalf("/privacy = %v, %v", ok, err)
	}
	items, _ := e.r.Outbox.ListByOrigin(ctx, "privacy-list")
	if len(items) != 1 {
		t.Fatalf("sent %d", len(items))
	}
	m := items[0].Msg
	if !strings.Contains(m.Text, "✅ Облік внесків — надано") || !strings.Contains(m.Text, "▫️ Участь у громаді — не надано") {
		t.Errorf("text = %q", m.Text)
	}
	var ask string
	for _, row := range m.Keyboard {
		if row[0].Data == "prv:a:"+domain.PurposeAccount {
			ask = row[0].Data
		}
		if row[0].Data == "prv:a:t.money" {
			t.Error("offered a consent already given")
		}
	}
	if ask == "" || m.Keyboard[len(m.Keyboard)-2][0].URL != "https://h.example/my/privacy" {
		t.Fatalf("keyboard = %+v", m.Keyboard)
	}
	reply, err := e.svc.OnButton(ctx, "telegram", "77", "", ask)
	if err != nil || !strings.Contains(reply.Text, "Участь у громаді") || !strings.HasPrefix(reply.Keyboard[0][0].Data, "prv:g:") {
		t.Fatalf("ask reply = %+v, %v", reply, err)
	}
	if reply, _ := e.svc.OnButton(ctx, "telegram", "77", "", "prv:a:t.money"); !reply.Keep {
		t.Errorf("asking for a given consent = %+v", reply)
	}
}
