package httpapi_test

import (
	"context"
	"io"
	"log/slog"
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
	if r := e.do("GET", "/api/v1/p/privacy?v=1", nil, "", ""); r.Code != 404 {
		t.Errorf("an older edition: %d", r.Code)
	}
}
