package privacy

import (
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

func TestBuiltinPacksLoad(t *testing.T) {
	ps, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ps.Codes(), ","); got != "ua,empty" {
		t.Fatalf("codes = %s", got)
	}
	ua, _ := ps.Get("ua")
	if ua.Name("uk") != "Україна" || ua.Name("de") != "Україна" {
		t.Fatalf("name = %q", ua.Name("de"))
	}
}

func TestRenderFillsTheController(t *testing.T) {
	ps, _ := Builtin()
	ua, _ := ps.Get("ua")
	d := TemplateData{Controller: Controller{Name: "ОСББ «Сонячний»", Contact: "@board"}, PolicyURL: "https://h.example/p/privacy",
		Purpose: PurposeText{Title: "Облік внесків", Data: []string{"сума", "приміщення"}}}
	s, err := ua.Render("uk", ConsentTemplate(CategoryFinance), d)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ОСББ «Сонячний»", "«Облік внесків»", "сума, приміщення", "https://h.example/p/privacy"} {
		if !strings.Contains(s, want) {
			t.Errorf("text has no %q:\n%s", want, s)
		}
	}
	d.Purposes = []PurposeText{{Title: "Облік внесків", Data: []string{"сума"}, Rule: ua.Rules.For("projects.contributions", CategoryFinance)}}
	pol, err := ua.Render("uk", TemplatePolicy, d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pol, "ваша згода") || !strings.Contains(pol, "ombudsman.gov.ua") {
		t.Errorf("policy:\n%s", pol)
	}
}

func TestRulesForMergesTheOverride(t *testing.T) {
	ps, _ := Builtin()
	ua, _ := ps.Get("ua")
	r := ua.Rules.For("polls.open_vote", CategoryVisibility)
	if r.Basis != BasisConsent || r.Ask != AskNoticeOnly || r.NeedsConsent() {
		t.Fatalf("open vote rule = %+v", r)
	}
	if r := ua.Rules.For("projects.open_collection_listing", CategoryVisibility); !r.NeedsConsent() || r.MinAge != 14 {
		t.Fatalf("listing rule = %+v", r)
	}
	if r := ua.Rules.For("penalties.moderation", CategoryModeration); r.NeedsConsent() {
		t.Fatalf("moderation asks for consent: %+v", r)
	}
	if r := (Rules{}).For("x.y", "unknown"); r.Basis != BasisConsent || r.Ask != AskFirstUse || r.OnWithdraw != WithdrawDelete {
		t.Fatalf("default rule = %+v", r)
	}
}

func TestParsePeriod(t *testing.T) {
	for in, want := range map[string]Period{"P1Y": {Years: 1}, "P30D": {Days: 30}, "P2W": {Days: 14}, "P1Y2M3D": {1, 2, 3}, "P0D": {}} {
		got, err := ParsePeriod(in)
		if err != nil || got != want {
			t.Errorf("%s = %+v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "P", "30D", "P1H", "PT1H"} {
		if _, err := ParsePeriod(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	p, _ := ParsePeriod("P1M")
	if got := p.AddTo(time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)); got.Month() != time.February {
		t.Errorf("AddTo = %v", got)
	}
}

func TestLoadRejectsBrokenPacks(t *testing.T) {
	good := `{"code":"empty","version":"1","locales":["uk"],"rules":{"categories":{
		"account":{"basis":"legitimate_interest"},"verification":{"basis":"none"},"finance":{"basis":"none"},
		"visibility":{"basis":"none"},"moderation":{"basis":"none"},"security":{"basis":"none"},"transfer":{"basis":"none"}}}}`
	texts := map[string]string{"policy": "{{.Controller.Name}}", "attestation": "a", "bot-start": "b"}
	mk := func(pack string, tpl map[string]string) fstest.MapFS {
		fs := fstest.MapFS{"empty/pack.json": {Data: []byte(pack)}}
		for n, b := range tpl {
			fs["empty/templates/uk/"+n+".md"] = &fstest.MapFile{Data: []byte(b)}
		}
		return fs
	}
	if _, err := Load(mk(good, texts)); err != nil {
		t.Fatalf("good pack: %v", err)
	}
	cases := map[string]fstest.MapFS{
		"missing category":     mk(strings.Replace(good, `"transfer":{"basis":"none"}`, `"x":{"basis":"none"}`, 1), texts),
		"bad basis":            mk(strings.Replace(good, `"finance":{"basis":"none"}`, `"finance":{"basis":"maybe"}`, 1), texts),
		"consent text missing": mk(strings.Replace(good, `"finance":{"basis":"none"}`, `"finance":{"basis":"consent"}`, 1), texts),
		"unknown field":        mk(good, map[string]string{"policy": "{{.Nope}}", "attestation": "a", "bot-start": "b"}),
		"policy missing":       mk(good, map[string]string{"attestation": "a", "bot-start": "b"}),
		"bad period":           mk(strings.Replace(good, `"finance":{"basis":"none"}`, `"finance":{"basis":"none","retention":"30 days"}`, 1), texts),
	}
	for name, fs := range cases {
		if _, err := Load(fs); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}
