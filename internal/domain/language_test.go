package domain_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/locales"
	"github.com/igorrius/homelander-bot/web"
)

func testSources(t *testing.T) *domain.LanguageSources {
	t.Helper()
	bot := fstest.MapFS{
		"en.json": {Data: []byte(`{"hello": "Hello, {{.Name}}", "flats": {"one": "{{.Count}} flat", "other": "{{.Count}} flats"}, "note": "{{if .Note}}Note: {{.Note}}{{end}}"}`)},
		"uk.json": {Data: []byte(`{"hello": "Привіт, {{.Name}}", "flats": {"one": "{{.Count}} квартира", "few": "{{.Count}} квартири", "many": "{{.Count}} квартир", "other": "{{.Count}} квартири"}, "note": "{{if .Note}}Примітка: {{.Note}}{{end}}"}`)},
	}
	site := fstest.MapFS{
		"en.json": {Data: []byte(`{"home": {"title": "Welcome", "count": "{{count}} houses"}}`)},
		"uk.json": {Data: []byte(`{"home": {"title": "Вітаємо", "count": "{{count}} будинків"}}`)},
	}
	s, err := domain.LoadLanguageSources(bot, site, []string{"uk", "en"}, "en")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newLanguages(e *env, src *domain.LanguageSources) *domain.LanguageService {
	return &domain.LanguageService{R: e.r, Now: e.clock.Now, Sources: src, Builtin: []string{"uk", "en"}, Reference: "en"}
}

func TestPluralForms(t *testing.T) {
	t.Parallel()
	for code, want := range map[string][]string{"pl": {"one", "few", "many", "other"}, "de": {"one", "other"}, "ja": {"other"}} {
		if got := domain.PluralForms(code); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", code, got, want)
		}
	}
}

func TestLanguageSourcesOfTheShippedTexts(t *testing.T) {
	t.Parallel()
	if _, err := domain.LoadLanguageSources(locales.FS, web.Locales(), []string{"uk", "en"}, "en"); err != nil {
		t.Fatal(err)
	}
}

func TestLanguagePack(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000099", admin)
	l := newLanguages(e, testSources(t))

	_, err := l.Add(ctx, "uk", "", actor(adm))
	wantFields(t, err, map[string]string{"code": "taken"})
	_, err = l.Add(ctx, "Polish", "", actor(adm))
	wantFields(t, err, map[string]string{"code": "invalid"})
	info, err := l.Add(ctx, "pl", "", actor(adm))
	if err != nil || info.Name != "polski" || info.Bot.Total != 3 || info.Web.Total != 2 || info.Complete {
		t.Fatalf("Add = %+v, %v", info, err)
	}

	items, total, err := l.Strings(ctx, domain.LanguageStringsQuery{Code: "pl", Part: domain.PartBot, MissingOnly: true})
	if err != nil || total != 3 || items[0].Key != "flats" || !slices.Equal(items[0].Forms, []string{"one", "few", "many", "other"}) ||
		items[0].SourceForms["one"] != "{{.Count}} flat" {
		t.Fatalf("Strings = %+v, %d, %v", items, total, err)
	}

	res, err := l.SaveStrings(ctx, "pl", domain.PartBot, map[string]any{
		"hello":   "Cześć, {{.Imie}}",                                                               // wrong placeholder
		"note":    "{{if .Note}}Uwaga: {{.Note}}{{end}}",                                            // good
		"flats":   map[string]any{"one": "{{.Count}} mieszkanie", "other": "{{.Count}} mieszkania"}, // forms missing
		"nothing": "x",
	}, actor(adm))
	if err != nil || res.Saved != 1 || len(res.Problems) != 3 {
		t.Fatalf("SaveStrings = %+v, %v", res, err)
	}
	reasons := map[string]string{}
	for _, p := range res.Problems {
		reasons[p.Key] = p.Reason
	}
	if reasons["hello"] != "placeholders" || reasons["flats"] != "forms" || reasons["nothing"] != "unknown" {
		t.Errorf("problems = %v", reasons)
	}

	// Not complete yet: it cannot be turned on.
	var ve *domain.ValidationError
	if err := l.Ready(ctx, "pl"); !errors.As(err, &ve) {
		t.Errorf("Ready before complete = %v", err)
	}
	if _, err := l.SaveStrings(ctx, "pl", domain.PartBot, map[string]any{
		"hello": "Cześć, {{.Name}}",
		"flats": map[string]any{"one": "{{.Count}} mieszkanie", "few": "{{.Count}} mieszkania", "many": "{{.Count}} mieszkań", "other": "{{.Count}} mieszkania"},
	}, actor(adm)); err != nil {
		t.Fatal(err)
	}
	res, err = l.SaveStrings(ctx, "pl", domain.PartWeb, map[string]any{"home.title": "Witamy", "home.count": "{{count}} domów"}, actor(adm))
	if err != nil || !res.Info.Complete || res.Info.Bot.Done != 3 {
		t.Fatalf("complete = %+v, %v", res, err)
	}
	if err := l.Ready(ctx, "pl"); err != nil {
		t.Errorf("Ready = %v", err)
	}

	// Export and import round-trip; a wrong text refuses the whole file.
	exp, err := l.Export(ctx, "pl")
	if err != nil || exp.Bot["flats"].(map[string]any)["many"] != "{{.Count}} mieszkań" {
		t.Fatalf("Export = %+v, %v", exp, err)
	}
	exp.Web["home"].(map[string]any)["count"] = "{{n}} domów"
	_, problems, err := l.Import(ctx, "pl", exp, actor(adm))
	wantFields(t, err, map[string]string{"file": "texts"})
	if len(problems) != 1 || problems[0].Key != "home.count" {
		t.Errorf("import problems = %+v", problems)
	}
	exp.Code, exp.Name = "cs", "Čeština"
	exp.Bot["flats"] = map[string]any{"one": "{{.Count}} byt", "few": "{{.Count}} byty", "many": "{{.Count}} bytu", "other": "{{.Count}} bytů"}
	exp.Web["home"].(map[string]any)["count"] = "{{count}} domů"
	if info, _, err := l.Import(ctx, "cs", exp, actor(adm)); err != nil || info.Name != "Čeština" || !info.Complete {
		t.Errorf("Import new = %+v, %v", info, err)
	}

	files, err := l.BotFiles(ctx)
	if err != nil || len(files) != 2 {
		t.Errorf("BotFiles = %v, %v", files, err)
	}

	l.Enabled = func(context.Context) ([]string, error) { return []string{"uk", "pl"}, nil }
	wantFields(t, l.Delete(ctx, "pl", actor(adm)), map[string]string{"code": "enabled"})
	if err := l.Delete(ctx, "cs", actor(adm)); err != nil {
		t.Fatal(err)
	}
	if list, _ := l.Languages(ctx); len(list) != 3 || list[2].Code != "pl" {
		t.Errorf("Languages = %+v", list)
	}
	if e.auditCount(domain.ActLanguageAdded) != 2 || e.auditCount(domain.ActLanguageDeleted) != 1 {
		t.Error("audit missing")
	}
}
