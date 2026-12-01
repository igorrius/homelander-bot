package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

var kyiv = time.FixedZone("EET", 2*60*60)

func renderTr(t *testing.T) *i18n.Bundle {
	t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func standardPoll() domain.Poll {
	return domain.Poll{ID: 7, Question: "Ставимо камери?", Standard: true,
		Options: []domain.PollOption{{Index: 0, Text: "for"}, {Index: 1, Text: "against"}},
		Count:   domain.CountApartment, State: domain.PollOpen, EndsAt: time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)}
}

func TestRenderResultsTable(t *testing.T) {
	tr := renderTr(t)
	p := standardPoll()
	p.RuleOption, p.RulePercent = ptr(0), 50
	passed := true
	m := domain.RenderResults(tr, "en", p, []string{"Owner"}, domain.PollResult{Counts: []int{24, 7}, Cast: 31, Eligible: 40, Passed: &passed})
	if !m.HTML {
		t.Fatal("results are not HTML")
	}
	for _, want := range []string{
		"<pre>For      ████████████░░░  24 ·  77%\nAgainst  ███░░░░░░░░░░░░   7 ·  23%</pre>",
		"Apartments voted: 31 of 40 (78%)",
		"Decision: passed ✅",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("results missing %q:\n%s", want, m.Text)
		}
	}
	p.RuleOption = nil
	m = domain.RenderResults(tr, "en", p, []string{"Owner"}, domain.PollResult{Counts: []int{0, 0}})
	if strings.Contains(m.Text, "Decision") || !strings.Contains(m.Text, "  0 ·   0%") {
		t.Errorf("no rule, no votes:\n%s", m.Text)
	}
}

func TestRenderEscapesAndCutsOptions(t *testing.T) {
	tr := renderTr(t)
	p := standardPoll()
	p.Standard, p.Question = false, "a<b & c"
	long := strings.Repeat("я", 25)
	p.Options = []domain.PollOption{{Index: 0, Text: "x </pre> y"}, {Index: 1, Text: long}}
	m := domain.RenderResults(tr, "uk", p, nil, domain.PollResult{Counts: []int{1, 0}, Cast: 1, Eligible: 2})
	if strings.Contains(m.Text, "a<b") || !strings.Contains(m.Text, "a&lt;b &amp; c") || strings.Count(m.Text, "</pre>") != 1 ||
		!strings.Contains(m.Text, "x &lt;/pre&gt; y") || !strings.Contains(m.Text, strings.Repeat("я", 19)+"…") || !strings.Contains(m.Text, long) {
		t.Fatalf("escaped/cut:\n%s", m.Text)
	}
	a := domain.RenderAnnouncement(tr, "uk", p, []string{"<Owner>"}, 3, 10, nil, "https://t.me/b", kyiv)
	if strings.Contains(a.Text, "<Owner>") || !strings.Contains(a.Text, "&lt;Owner&gt;") {
		t.Fatalf("announcement not escaped:\n%s", a.Text)
	}
}

func TestRenderAnnouncement(t *testing.T) {
	tr := renderTr(t)
	p := standardPoll()
	m := domain.RenderAnnouncement(tr, "en", p, []string{"Owner"}, 14, 40, nil, "https://t.me/test_bot", kyiv)
	if !m.HTML || !strings.Contains(m.Text, "Apartments voted: 14 of 40") || !strings.Contains(m.Text, "05.12.2026 20:00 EET") ||
		len(m.Keyboard) != 1 || m.Keyboard[0][0].URL != "https://t.me/test_bot?start=poll_7" || strings.Contains(m.Text, "<pre>") {
		t.Fatalf("announcement = %+v", m)
	}
	m = domain.RenderAnnouncement(tr, "en", p, []string{"Owner"}, 14, 40, &domain.PollResult{Counts: []int{10, 4}, Cast: 14}, "https://t.me/b", kyiv)
	if !strings.Contains(m.Text, "<pre>") {
		t.Fatalf("live results missing:\n%s", m.Text)
	}
	p.State = domain.PollClosed
	m = domain.RenderAnnouncement(tr, "en", p, []string{"Owner"}, 14, 40, nil, "https://t.me/b", kyiv)
	if len(m.Keyboard) != 0 || !strings.Contains(m.Text, tr.T("en", "polls.ended", nil, nil)) {
		t.Fatalf("closed announcement = %+v", m)
	}
}

func TestRenderBallotSteps(t *testing.T) {
	tr := renderTr(t)
	p := standardPoll()
	unit := domain.PollUnit{PremiseID: 12}
	ub := domain.UnitBallot{Unit: unit, HouseName: "1", Number: "12", Type: domain.PremiseApartment}
	m := domain.RenderBallot(tr, "en", p, ub, domain.StepChoose, 0, false, kyiv)
	if len(m.Keyboard) != 1 || len(m.Keyboard[0]) != 2 || m.Keyboard[0][0].Text != "For" || m.Keyboard[0][0].Data != "poll:v:7:p12:1:0" ||
		!strings.Contains(m.Text, "apt 12 · 1") {
		t.Fatalf("choose = %+v", m)
	}
	ub.Ballot = &domain.Ballot{Mask: 1, Version: 3}
	m = domain.RenderBallot(tr, "en", p, ub, domain.StepAccepted, 1, true, kyiv)
	if !strings.Contains(m.Text, "Your vote: For") || len(m.Keyboard) != 2 || m.Keyboard[0][0].Data != "poll:e:7:p12:0:3" ||
		m.Keyboard[1][0].Data != "poll:u:7::0:0" {
		t.Fatalf("accepted = %+v", m)
	}
	ub.CastByName = "Olena"
	ub.Ballot.CastAt = time.Date(2026, 12, 1, 16, 40, 0, 0, time.UTC)
	m = domain.RenderBallot(tr, "en", p, ub, domain.StepConfirm, 2, false, kyiv)
	if !strings.Contains(m.Text, "already voted: «For» (Olena, 01.12.2026 18:40 EET)") || !strings.Contains(m.Text, "«Against»") ||
		m.Keyboard[0][0].Data != "poll:c:7:p12:2:3" || m.Keyboard[0][1].Data != "poll:n:7:p12:0:3" {
		t.Fatalf("confirm = %+v", m)
	}
	p.State = domain.PollClosed
	if m = domain.RenderBallot(tr, "en", p, ub, domain.StepClosed, 0, false, kyiv); len(m.Keyboard) != 0 {
		t.Fatalf("closed has buttons: %+v", m)
	}
}

func TestRenderBallotTiles(t *testing.T) {
	tr := renderTr(t)
	p := standardPoll()
	p.Standard, p.Multiple, p.MaxChoices = false, true, 2
	p.Options = []domain.PollOption{{Index: 0, Text: "Sat"}, {Index: 1, Text: "Sun"}, {Index: 2, Text: "Mon"}}
	ub := domain.UnitBallot{Unit: domain.PollUnit{UserID: 4}}
	m := domain.RenderBallot(tr, "en", p, ub, domain.StepChoose, 0b001, false, kyiv)
	if len(m.Keyboard) != 4 || m.Keyboard[0][0].Text != "☑ Sat" || m.Keyboard[1][0].Text != "☐ Sun" ||
		m.Keyboard[1][0].Data != "poll:t:7:u4:3:0" || m.Keyboard[3][0].Data != "poll:d:7:u4:1:0" {
		t.Fatalf("tiles = %+v", m.Keyboard)
	}
}

func TestPollButtonFits(t *testing.T) {
	d := domain.PollButton("c", 999999, "h9999a9999", 1023, 9999)
	if len(d) > 64 {
		t.Fatalf("%q is %d bytes", d, len(d))
	}
	b, err := domain.ParsePollButton(d)
	if err != nil || b.Op != "c" || b.PollID != 999999 || b.Unit != "h9999a9999" || b.Mask != 1023 || b.Version != 9999 {
		t.Fatalf("parse = %+v, %v", b, err)
	}
	for _, bad := range []string{"poll:", "poll:v:x:h1a1:1:0", "poll:v:1:h1a1:70000:0", "pen:ban:1"} {
		if _, err := domain.ParsePollButton(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	if got := domain.PollTime(time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC), kyiv); got != "05.12.2026 20:00 EET" {
		t.Fatalf("PollTime = %q", got)
	}
}
