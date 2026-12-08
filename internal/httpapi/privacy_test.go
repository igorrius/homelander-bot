package httpapi_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

// withPrivacy turns the consent rules on: the Ukrainian pack, its texts, and routes that know them.
func (e *apiEnv) withPrivacy() *domain.PrivacyService {
	e.t.Helper()
	packs, err := privacy.Builtin()
	if err != nil {
		e.t.Fatal(err)
	}
	clock := func() time.Time { return e.now }
	p := &domain.PrivacyService{R: e.r, Now: clock, Modules: e.api.Modules, I18n: e.api.Users.I18n, Packs: packs,
		DefaultPack: "ua", Core: domain.CorePurposes(), Locales: []string{"uk", "en"}, PublicURL: "https://example.com",
		DefaultLocale: func(context.Context) string { return "uk" }}
	if err := p.Ensure(ctx); err != nil {
		e.t.Fatal(err)
	}
	e.api.Privacy, e.api.Users.Privacy = p, p
	s := httpapi.New(e.api.Cfg, httpapi.Deps{DB: e.db.DB, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	s.WithSession(e.api.Auth)
	httpapi.RegisterPublic(s, e.api)
	httpapi.RegisterAdmin(s, e.api)
	httpapi.RegisterCabinet(s, e.api)
	e.h = s.Handler()
	return p
}

func TestRegistrationShowsAndRecordsTheConsent(t *testing.T) {
	e := newAPIEnv(t)
	p := e.withPrivacy()
	r := e.do("GET", "/api/v1/privacy/registration?lang=en", nil, "", "")
	if r.Code != 200 {
		t.Fatalf("consent text %d %s", r.Code, r.Body)
	}
	c := r.json()
	if c["needed"] != true || c["lang"] != "en" || c["minAge"] != float64(14) || !strings.Contains(c["html"].(string), "Membership in the community") ||
		c["policyUrl"] != "/p/privacy" {
		t.Fatalf("consent = %v", c)
	}
	body := map[string]any{"phone": "+380501234567", "firstName": "Olena", "lastName": "Test", "premiseId": e.apt(e.house, 2),
		"statusId": e.owner.ID, "consent": true, "consentDocumentId": c["documentId"], "locale": "en"}
	if r := e.do("POST", "/api/v1/register", body, "", ""); r.Code != 422 || !strings.Contains(r.Body.String(), `"age":"required"`) {
		t.Fatalf("without the age: %d %s", r.Code, r.Body)
	}
	body["ageConfirmed"] = true
	if r := e.do("POST", "/api/v1/register", body, "", "10.1.1.1"); r.Code != 202 {
		t.Fatalf("register %d %s", r.Code, r.Body)
	}
	u, _ := e.r.Users.GetByPhone(ctx, "+380501234567")
	if err := p.Require(ctx, u.ID, domain.PurposeAccount, "en"); err != nil {
		t.Errorf("no consent after registering: %v", err)
	}
}

func TestPolicyIsTheSimplePagePrivacy(t *testing.T) {
	e := newAPIEnv(t)
	e.withPrivacy()
	r := e.do("GET", "/api/v1/p/privacy?lang=uk", nil, "", "")
	if r.Code != 200 {
		t.Fatalf("policy %d %s", r.Code, r.Body)
	}
	pol := r.json()
	if pol["title"] != "Політика щодо персональних даних" || pol["visibility"] != "public" || pol["edition"] != float64(1) ||
		!strings.Contains(pol["html"].(string), "Участь у громаді") {
		t.Fatalf("policy = %v", pol)
	}
	// The title is the page's header, not a second heading in the text.
	if html := pol["html"].(string); strings.Contains(html, "<h1") || strings.Contains(html, "Політика щодо персональних даних") {
		t.Errorf("the policy text repeats its title: %s", html[:min(len(html), 200)])
	}
	if r := e.do("GET", "/api/v1/p/privacy?v=1", nil, "", ""); r.Code != 404 {
		t.Errorf("an older edition: %d", r.Code)
	}
}

func TestAdminFillsAndPublishesThePrivacyRules(t *testing.T) {
	e := newAPIEnv(t)
	p := e.withPrivacy()
	_, tok := e.adminToken()
	if r := e.do("GET", "/api/v1/admin/privacy", nil, e.login(e.mkUser("+380500000091")), ""); r.Code != 403 {
		t.Errorf("a resident read the rules: %d", r.Code)
	}
	r := e.do("GET", "/api/v1/admin/privacy?lang=uk", nil, tok, "")
	if r.Code != 200 {
		t.Fatalf("view %d %s", r.Code, r.Body)
	}
	v := r.json()
	if v["configured"] != false || v["draft"] != nil || v["defaultPack"] != "ua" || len(v["packs"].([]any)) != 2 ||
		len(v["categories"].([]any)) != 7 {
		t.Fatalf("view = %v", v)
	}
	if r := e.do("POST", "/api/v1/admin/privacy/fill", map[string]any{"pack": "ua"}, tok, ""); r.Code != 204 {
		t.Fatalf("fill %d %s", r.Code, r.Body)
	}
	v = e.do("GET", "/api/v1/admin/privacy", nil, tok, "").json()
	draft := v["draft"].(map[string]any)
	draft["controller"] = map[string]any{"kind": "organization", "name": "ОСББ Тест", "contact": "admin@example.org"}
	if r := e.do("PUT", "/api/v1/admin/privacy/draft", map[string]any{"controller": draft["controller"], "rules": draft["rules"]},
		tok, ""); r.Code != 204 {
		t.Fatalf("save %d %s", r.Code, r.Body)
	}
	bad := map[string]any{"controller": draft["controller"], "rules": map[string]any{"categories": map[string]any{}}}
	if r := e.do("PUT", "/api/v1/admin/privacy/draft", bad, tok, ""); r.Code != 422 {
		t.Errorf("invalid rules saved: %d", r.Code)
	}
	text := map[string]any{"kind": "policy", "purpose": "", "locale": "uk", "body": "# Політика\n\nНаша."}
	if r := e.do("PUT", "/api/v1/admin/privacy/draft/texts", text, tok, ""); r.Code != 204 {
		t.Fatalf("text %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/admin/privacy/publish", map[string]any{"material": false}, tok, ""); r.Code != 200 {
		t.Fatalf("publish %d %s", r.Code, r.Body)
	}
	if pol := e.do("GET", "/api/v1/p/privacy?lang=uk", nil, "", "").json(); pol["title"] != "Політика" {
		t.Errorf("policy after publish = %v", pol["title"])
	}
	v = e.do("GET", "/api/v1/admin/privacy", nil, tok, "").json()
	if v["configured"] != true || v["draft"] != nil {
		t.Errorf("after publish = %v %v", v["configured"], v["draft"])
	}
	if r := e.do("DELETE", "/api/v1/admin/privacy/draft", nil, tok, ""); r.Code != 404 {
		t.Errorf("discard without a draft: %d", r.Code)
	}

	// A consent signed on paper, then the resident's consents in the user card.
	u := e.mkUser("+380500000092")
	if r := e.do("POST", "/api/v1/admin/users/"+strconv.FormatInt(u.ID, 10)+"/consents/paper",
		map[string]any{"purpose": domain.PurposeAccount, "locale": "uk", "note": "заява №5"}, tok, ""); r.Code != 201 {
		t.Fatalf("paper %d %s", r.Code, r.Body)
	}
	if err := p.Require(ctx, u.ID, domain.PurposeAccount, "uk"); err != nil {
		t.Errorf("no consent after paper: %v", err)
	}
	c := e.do("GET", "/api/v1/admin/users/"+strconv.FormatInt(u.ID, 10)+"/consents?lang=uk", nil, tok, "").json()
	hist := c["history"].([]any)
	if len(hist) != 1 || hist[0].(map[string]any)["via"] != "paper" || hist[0].(map[string]any)["byUser"] == nil {
		t.Fatalf("consents = %v", c)
	}
	if st := c["states"].([]any)[0].(map[string]any); st["purpose"] != domain.PurposeAccount || st["given"] != true ||
		st["title"] == "" {
		t.Errorf("state = %v", st)
	}
}

func TestResidentGivesAndWithdrawsConsents(t *testing.T) {
	e := newAPIEnv(t)
	p := e.withPrivacy()
	u := e.mkUser("+380500000093")
	tok := e.login(u)
	r := e.do("GET", "/api/v1/me/consents/"+domain.PurposeAccount+"?lang=uk", nil, tok, "")
	if r.Code != 200 {
		t.Fatalf("consent %d %s", r.Code, r.Body)
	}
	c := r.json()
	if c["given"] != false || c["title"] != "Участь у громаді" || !strings.Contains(c["html"].(string), "Участь у громаді") {
		t.Fatalf("consent = %v", c)
	}
	if r := e.do("GET", "/api/v1/me/consents/"+domain.PurposeModeration, nil, tok, ""); r.Code != 404 {
		t.Errorf("a purpose without consent: %d", r.Code)
	}
	give := map[string]any{"purpose": domain.PurposeAccount, "documentId": c["documentId"]}
	if r := e.do("POST", "/api/v1/me/consents", give, tok, "10.0.0.7"); r.Code != 201 {
		t.Fatalf("give %d %s", r.Code, r.Body)
	}
	all := e.do("GET", "/api/v1/me/consents", nil, tok, "").json()
	if h := all["history"].([]any); len(h) != 1 || h[0].(map[string]any)["evidence"].(map[string]any)["ip"] != "10.0.0.7" {
		t.Fatalf("history = %v", all["history"])
	}
	if r := e.do("DELETE", "/api/v1/me/consents/"+domain.PurposeAccount, nil, tok, ""); r.Code != 204 {
		t.Fatalf("withdraw %d %s", r.Code, r.Body)
	}
	err := p.Require(ctx, u.ID, domain.PurposeAccount, "uk")
	var cr *domain.ConsentRequiredError
	if !errors.As(err, &cr) {
		t.Fatalf("after withdrawal: %v", err)
	}
	ex := e.do("GET", "/api/v1/me/export", nil, tok, "")
	if ex.Code != 200 || !strings.Contains(ex.Header().Get("Content-Disposition"), "my-data-") {
		t.Fatalf("export %d %v", ex.Code, ex.Header())
	}
	if d := ex.json(); d["profile"].(map[string]any)["phone"] != "+380500000093" || len(d["consents"].([]any)) != 2 {
		t.Errorf("export = %v", d)
	}
	if r := e.do("GET", "/api/v1/me/consents", nil, "", ""); r.Code != 401 {
		t.Errorf("anonymous: %d", r.Code)
	}
}

func TestSummarySaysTheControllerIsMissing(t *testing.T) {
	e := newAPIEnv(t)
	e.withPrivacy()
	_, tok := e.adminToken()
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["privacyNoController"] != true {
		t.Fatalf("default rules: privacyNoController = %v", v["privacyNoController"])
	}
	if r := e.do("POST", "/api/v1/admin/privacy/fill", map[string]any{"pack": "ua"}, tok, ""); r.Code != 204 {
		t.Fatalf("fill %d %s", r.Code, r.Body)
	}
	draft := e.do("GET", "/api/v1/admin/privacy", nil, tok, "").json()["draft"].(map[string]any)
	ctrl := map[string]any{"kind": "person", "name": "Admin", "contact": "a@example.org"}
	if r := e.do("PUT", "/api/v1/admin/privacy/draft", map[string]any{"controller": ctrl, "rules": draft["rules"]}, tok, ""); r.Code != 204 {
		t.Fatalf("save %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", "/api/v1/admin/privacy/publish", map[string]any{"material": true}, tok, ""); r.Code != 200 {
		t.Fatalf("publish %d %s", r.Code, r.Body)
	}
	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["privacyNoController"] != false {
		t.Errorf("after publishing: privacyNoController = %v", v["privacyNoController"])
	}
}

func TestAdminSeesAndRemindsConsentRenewals(t *testing.T) {
	e := newAPIEnv(t)
	e.withPrivacy()
	_, tok := e.adminToken()
	v := e.do("GET", "/api/v1/admin/privacy/renewals", nil, tok, "").json()
	if v["people"] != float64(0) || v["reachable"] != float64(0) || v["nextReminder"] != nil {
		t.Fatalf("renewals = %v", v)
	}
	if r := e.do("POST", "/api/v1/admin/privacy/renewals/remind", nil, tok, ""); r.Code != 200 || r.json()["people"] != float64(0) {
		t.Fatalf("remind without a bot %d %s", r.Code, r.Body)
	}
	u := e.mkUser("+380671234567")
	if r := e.do("GET", "/api/v1/admin/privacy/renewals", nil, e.login(u), ""); r.Code != 403 && r.Code != 401 {
		t.Errorf("a resident sees renewals: %d", r.Code)
	}
}
