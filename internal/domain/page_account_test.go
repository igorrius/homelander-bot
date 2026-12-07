package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	fullManifest = `{"layout": "full", "settings": {"fields": []}}`
	widget       = `<header><homelander-account></homelander-account></header>`
)

func TestSiteManifestLayout(t *testing.T) {
	t.Parallel()
	for body, want := range map[string]string{
		`{"settings": {"fields": []}}`:                     domain.PageLayoutFramed,
		`{"layout": "framed", "settings": {"fields": []}}`: domain.PageLayoutFramed,
		fullManifest:         domain.PageLayoutFull,
		`{"layout": "full"}`: domain.PageLayoutFull,
	} {
		m, err := domain.ParseSiteManifest([]byte(body))
		if err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if m.PageLayout() != want {
			t.Errorf("%s: layout = %q, want %q", body, m.PageLayout(), want)
		}
	}
	_, err := domain.ParseSiteManifest([]byte(`{"layout": "fullscreen"}`))
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["layout"] != "invalid" || ve.Details["path"] != domain.SiteManifestFile {
		t.Fatalf("err = %v; want layout: invalid", err)
	}
	if got := domain.SiteLayout(nil); got != domain.PageLayoutFramed {
		t.Fatalf("no manifest = %q", got)
	}
}

func wantNoWidget(t *testing.T, err error, paths string) {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["files"] != "missing_account_widget" || ve.Details["path"] != paths {
		t.Fatalf("err = %v; want files: missing_account_widget (path=%s)", err, paths)
	}
}

func TestPageAccountWidgetInFullLayout(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := actor(e.mkUser("+380501110001", admin))
	agent := a
	agent.Via, agent.Client = domain.ViaMCP, "Claude"
	page := func(path, body string) domain.PageFileInput { return pin(path, body+credit) }
	manifest := pin(domain.SiteManifestFile, fullManifest)

	// The framed layout needs no widget.
	if _, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{page("index.html", "<h1>hi</h1>")}, "", agent); err != nil {
		t.Fatal(err)
	}
	// The full layout needs it on every root page; a page in a folder is not checked.
	_, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{manifest, page("index.html", "<h1>hi</h1>"),
		page("contacts.html", widget), page("rules.html", "<p>r</p>"), pin("parts/menu.html", "<nav></nav>")}, "", agent)
	wantNoWidget(t, err, "index.html,rules.html")
	// Self-closing and upper case count; text that only names it does not.
	_, err = e.pages.CreateDraft(ctx, []domain.PageFileInput{manifest, page("index.html", "<HOMELANDER-ACCOUNT/>"),
		page("about.html", "&lt;homelander-account&gt;")}, "", agent)
	wantNoWidget(t, err, "about.html")
	v, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{manifest, page("index.html", widget)}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := e.pages.Layout(ctx, v.ID); err != nil || got != domain.PageLayoutFull {
		t.Fatalf("layout = %q, %v", got, err)
	}

	// Switching an existing framed draft to the full layout checks its pages as they will be.
	framed, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{page("index.html", "<h1>hi</h1>")}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := e.pages.Layout(ctx, framed.ID); got != domain.PageLayoutFramed {
		t.Fatalf("framed layout = %q", got)
	}
	_, err = e.pages.PutFiles(ctx, framed.ID, []domain.PageFileInput{manifest}, nil, e.pageAt(t, framed.ID), agent)
	wantNoWidget(t, err, "index.html")
	if _, err := e.pages.PutFiles(ctx, framed.ID, []domain.PageFileInput{manifest, page("index.html", widget)}, nil, e.pageAt(t, framed.ID), agent); err != nil {
		t.Fatal(err)
	}
	// Validate runs the same check.
	if err := e.pages.Validate(ctx, framed.ID, []domain.PageFileInput{page("index.html", "<p>no widget</p>")}, nil); err == nil {
		t.Fatal("validate accepted a full-layout page without the widget")
	} else {
		wantNoWidget(t, err, "index.html")
	}

	// An admin's own upload is not checked, like the credit.
	if _, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{manifest, index()}, "", a); err != nil {
		t.Fatalf("admin upload checked: %v", err)
	}
}
