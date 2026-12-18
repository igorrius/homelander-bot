package httpapi_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The summary counts the site versions and simple page drafts an agent wrote, not the admins' own drafts.
func TestSummaryAgentDrafts(t *testing.T) {
	e, tok := adminEnv(t)
	u := e.mkUser("+380500000096", admin)
	agent := domain.Actor{UserID: &u.ID, Via: domain.ViaMCP, Client: "Claude"}
	person := domain.Actor{UserID: &u.ID}
	summary := func() (any, any) {
		v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json()
		return v["agentSiteDrafts"], v["agentPageDrafts"]
	}
	if s, p := summary(); s != float64(0) || p != float64(0) {
		t.Fatalf("empty: site %v, pages %v", s, p)
	}

	files := []domain.PageFileInput{{Path: "index.html", Data: []byte(`<a href="https://github.com/igorrius/homelander-bot">Powered by homelander-bot</a>`)}}
	mine, err := e.api.Pages.CreateDraft(ctx, files, "", person)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Pages.CreateDraft(ctx, files, "new look", agent); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PagesCode, true, person); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.api.SimplePages.CreatePage(ctx, domain.NewPageInput{Slug: "rules", Visibility: domain.VisPublic,
		Title: domain.LocalizedText{"uk": "Правила"}}, agent); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.api.SimplePages.CreatePage(ctx, domain.NewPageInput{Slug: "faq", Visibility: domain.VisPublic,
		Title: domain.LocalizedText{"uk": "Питання"}}, person); err != nil {
		t.Fatal(err)
	}
	if s, p := summary(); s != float64(1) || p != float64(1) {
		t.Fatalf("with drafts: site %v, pages %v", s, p)
	}
	if err := e.api.Pages.Publish(ctx, mine.ID, person); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PagesCode, false, person); err != nil {
		t.Fatal(err)
	}
	if s, p := summary(); s != float64(1) || p != float64(0) {
		t.Fatalf("pages off: site %v, pages %v", s, p)
	}
}
