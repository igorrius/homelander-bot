package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const credit = `<footer><a href="https://github.com/igorrius/homelander-bot" target="_blank" rel="noopener">Powered by homelander-bot</a></footer>`

func credited(path string) domain.PageFileInput { return pin(path, "<h1>hi</h1>"+credit) }

func wantMissing(t *testing.T, err error, paths string) {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["files"] != "missing_credit" || ve.Details["path"] != paths {
		t.Fatalf("err = %v; want files: missing_credit (path=%s)", err, paths)
	}
}

func TestPageCreditOnMCPDrafts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := actor(e.mkUser("+380501110001", admin))
	agent := a
	agent.Via, agent.Client = domain.ViaMCP, "Claude"

	for name, body := range map[string]string{
		"no link":      "<h1>hi</h1>",
		"wrong href":   `<a href="https://github.com/someone/else">Powered by homelander-bot</a>`,
		"wrong text":   `<a href="https://github.com/igorrius/homelander-bot">source</a>`,
		"text outside": `<a href="https://github.com/igorrius/homelander-bot">source</a> homelander-bot`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{pin("index.html", body)}, "", agent)
			wantMissing(t, err, "index.html")
		})
	}
	// A trailing slash, other case, nested markup; a page in a folder is not checked.
	ok := `<a class="c" href="https://github.com/igorrius/homelander-bot/"><span>Powered by Homelander-Bot</span></a>`
	v, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{pin("index.html", ok), pin("parts/menu.html", "<nav></nav>")}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	// Every root page is named.
	_, err = e.pages.CreateDraft(ctx, []domain.PageFileInput{pin("index.html", "x"), pin("rules.html", "x"), credited("contacts.html")}, "", agent)
	wantMissing(t, err, "index.html,rules.html")

	// PutFiles checks the version as it will be.
	if _, err := e.pages.PutFiles(ctx, v.ID, []domain.PageFileInput{pin("contacts.html", "<p>c</p>")}, nil, e.pageAt(t, v.ID), agent); err == nil {
		t.Fatal("page without credit accepted")
	} else {
		wantMissing(t, err, "contacts.html")
	}
	if _, err := e.pages.PutFiles(ctx, v.ID, []domain.PageFileInput{credited("contacts.html"), pin("style.css", "b{}")}, nil, e.pageAt(t, v.ID), agent); err != nil {
		t.Fatal(err)
	}

	// An admin's upload and a copy are not checked; the agent's first save of the copy is.
	up, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{index()}, "", a)
	if err != nil {
		t.Fatal(err)
	}
	cp, err := e.pages.CopyToDraft(ctx, up.ID, agent)
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.pages.PutFiles(ctx, cp.ID, []domain.PageFileInput{pin("style.css", "b{}")}, nil, e.pageAt(t, cp.ID), agent)
	wantMissing(t, err, "index.html")
	if _, err := e.pages.PutFiles(ctx, cp.ID, []domain.PageFileInput{credited("index.html")}, nil, e.pageAt(t, cp.ID), agent); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pages.PutFiles(ctx, up.ID, []domain.PageFileInput{pin("about.html", "x")}, nil, e.pageAt(t, up.ID), a); err != nil {
		t.Fatalf("admin edit checked: %v", err)
	}
}
