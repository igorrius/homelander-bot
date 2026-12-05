package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// rulesEnv is a penalties env with the Pages module on and a rules page per chat.
type rulesEnv struct {
	*penaltyEnv
	pg                    *pagesEnv
	mod                   *fakeModerator
	yardRules, yard2Rules domain.SimplePage
}

const yardBody = "## 3. Respect\n1. No insults\n2. No shouting\n## Quiet hours\n1. After 22:00"

func newRulesEnv(t *testing.T) *rulesEnv {
	t.Helper()
	return withRules(newPenaltyEnv(t), &fakeModerator{errs: map[string][]error{}, admins: map[string]bool{}})
}

// withRules turns the Pages module on, gives the yard chats rules pages and
// lets the service ask mod about chat admins.
func withRules(p *penaltyEnv, mod *fakeModerator) *rulesEnv {
	n := p.notifier()
	pages := &domain.SimplePageService{R: p.r, Now: p.clock.Now, Modules: p.modules, Data: p.data, Notifier: n, I18n: n.I18n,
		Locales: []string{"uk", "en"}, DefaultLocale: func(context.Context) string { return "uk" }, PublicURL: "https://home.example"}
	p.modules.Defs = append(p.modules.Defs, pages.Def())
	p.data.Modules = p.modules
	p.must(p.modules.EnsureAll(ctx))
	p.pen.Pages = pages
	if mod.admins == nil {
		mod.admins = map[string]bool{}
	}
	p.pen.Moderators = map[string]domain.Moderator{"telegram": mod}
	e := &rulesEnv{penaltyEnv: p, mod: mod, pg: &pagesEnv{chatEnv: p.chatEnv, modules: p.modules, pages: pages, a: p.a, def: "uk"}}
	e.yardRules = e.pg.published("rules", domain.VisPublic, yardBody)
	e.yard2Rules = e.pg.published("parking", domain.VisPublic, "## 7. Parking\n1. Park straight\n2. Leave the gate free")
	_, err := pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &e.yardRules.ID,
		RulesOverrides: []domain.RulesOverride{{ChatID: p.yard2.ID, PageID: e.yard2Rules.ID}}}, p.a)
	p.must(err)
	return e
}

func (e *rulesEnv) cite(pg domain.SimplePage, edition int, anchor string) *domain.PageRef {
	return &domain.PageRef{PageID: pg.ID, Edition: edition, Anchor: anchor}
}

func TestCitable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a    pagemd.Anchor
		want bool
	}{
		{pagemd.Anchor{ID: "3.1", Kind: "item"}, true},
		{pagemd.Anchor{ID: "3", Kind: "heading"}, true},
		{pagemd.Anchor{ID: "shum", Kind: "heading"}, false},
		{pagemd.Anchor{ID: "3.1.", Kind: "item"}, false},
	} {
		if got := domain.Citable(c.a); got != c.want {
			t.Errorf("Citable(%+v) = %v", c.a, got)
		}
	}
}

func TestRuleIn(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	ref, err := e.pen.RuleIn(ctx, e.yard.ID, nil, "3.1")
	e.must(err)
	if ref != (domain.PageRef{PageID: e.yardRules.ID, Edition: 1, Anchor: "3.1"}) {
		t.Fatalf("ref = %+v", ref)
	}
	if ref, err := e.pen.RuleIn(ctx, e.yard.ID, nil, "3"); err != nil || ref.Anchor != "3" {
		t.Fatalf("heading = %+v %v", ref, err)
	}
	_, err = e.pen.RuleIn(ctx, e.yard.ID, nil, "9.9")
	fieldErr(t, err, "rule", "unknown")
	_, err = e.pen.RuleIn(ctx, e.yard.ID, nil, "7.2") // only the parking chat has 7.2
	fieldErr(t, err, "rule", "unknown")
	_, err = e.modules.SetEnabled(ctx, domain.PagesCode, false, e.a)
	e.must(err)
	if _, err := e.pen.RuleIn(ctx, e.yard.ID, nil, "3.1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no rules = %v", err)
	}
}

func TestRuleInTopicOverride(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	e.must(e.chats.TopicSeen(ctx, forum(yardTG), "42", "Parking", true))
	tp, err := e.r.Topics.GetByExternal(ctx, e.yard.ID, "42")
	e.must(err)
	st, err := e.pg.pages.Settings(ctx)
	e.must(err)
	st.RulesOverrides = append(st.RulesOverrides, domain.RulesOverride{ChatID: e.yard.ID, TopicID: &tp.ID, PageID: e.yard2Rules.ID})
	_, err = e.pg.pages.SaveSettings(ctx, st, e.a)
	e.must(err)
	ref, err := e.pen.RuleIn(ctx, e.yard.ID, &tp.ID, "7.2")
	e.must(err)
	if ref.PageID != e.yard2Rules.ID {
		t.Fatalf("topic rule = %+v", ref)
	}
}

func TestIssueStoresRule(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule = e.cite(e.yardRules, 1, "3.1")
	pen := e.issue(r)
	got, err := e.r.Penalties.Get(ctx, pen.ID)
	e.must(err)
	if got.RulesPageID == nil || *got.RulesPageID != e.yardRules.ID || got.RulesEdition == nil || *got.RulesEdition != 1 || got.RulesAnchor != "3.1" {
		t.Fatalf("stored = %+v", got)
	}
	cited, err := e.pen.Cite(ctx, got)
	e.must(err)
	if cited == nil || cited.AnchorText != "No insults" || cited.URL != "https://home.example/p/rules?v=1#3.1" {
		t.Fatalf("cite = %+v", cited)
	}
	if c, err := e.pen.Cite(ctx, domain.Penalty{}); c != nil || err != nil {
		t.Fatalf("no citation = %+v %v", c, err)
	}
}

func TestIssueRuleNotChatsPage(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule = e.cite(e.yard2Rules, 1, "7.1")
	_, err := e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "rule", "invalid")
	r.ChatIDs = []int64{e.yard.ID, e.yard2.ID} // now one of the chats has that page
	if _, err := e.pen.Issue(ctx, r, e.a); err != nil {
		t.Fatalf("with the parking chat: %v", err)
	}
}

func TestIssueRuleStaleEdition(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	e.pg.publish(e.pg.draft(e.yardRules.ID, yardBody+"\n2. Later").ID)
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule = e.cite(e.yardRules, 1, "3.1")
	_, err := e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "rule", "invalid")
}

func TestIssueRuleSlugAnchor(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	_, _, rendered, err := e.pg.pages.LiveOutline(ctx, e.yardRules.ID)
	e.must(err)
	slug := ""
	for _, a := range rendered.Outline {
		if a.Kind == "heading" && !domain.RuleNumber.MatchString(a.ID) {
			slug = a.ID
		}
	}
	if slug == "" {
		t.Fatalf("no slug heading in %+v", rendered.Outline)
	}
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule = e.cite(e.yardRules, 1, slug)
	_, err = e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "rule", "invalid")
}

func TestIssueRefusesSelf(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.ExternalUserID = adminTG
	_, err := e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "person", "self")
}

func TestIssuePanelRefusesChatAdmin(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	e.mod.admins[targetTG] = true
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Via, r.CheckChatAdmin = domain.ViaPanel, true
	_, err := e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "person", "chat_admin")
}

func TestIssuePurgeHours(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	now := e.clock.t
	for i, ago := range []time.Duration{time.Hour, 2 * time.Hour, 5 * time.Hour, 7 * time.Hour} {
		e.must(e.r.Penalties.LogMessage(ctx, e.yard.ID, string(rune('a'+i)), "", targetTG, now.Add(-ago)))
	}
	e.must(e.r.Penalties.LogMessage(ctx, e.yard.ID, "x", "", "someone-else", now.Add(-time.Hour)))
	r := e.req(domain.PenaltyWarning, 0, e.yard)
	r.Via, r.PurgeHours = domain.ViaPanel, 6
	pen := e.issue(r)
	as, err := e.r.Penalties.Actions(ctx, e.rows(pen.ID)[0].ID)
	e.must(err)
	var del *domain.PenaltyAction
	for i := range as {
		if as[i].Op == domain.OpDelete {
			del = &as[i]
		}
	}
	if del == nil || len(del.MessageIDs) != 3 {
		t.Fatalf("actions = %+v", as)
	}
	r.PurgeHours = 49
	_, err = e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "purgeHours", "invalid")
}

func TestRulePagesGrouped(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	ps, err := e.pen.RulePages(ctx, []int64{e.yard.ID, e.yard2.ID})
	e.must(err)
	if len(ps) != 2 || ps[0].PageID != e.yardRules.ID || len(ps[0].ChatIDs) != 1 || ps[1].PageID != e.yard2Rules.ID {
		t.Fatalf("pages = %+v", ps)
	}
	for _, it := range ps[0].Items {
		if !domain.Citable(it) {
			t.Errorf("not citable item offered: %+v", it)
		}
	}
	if len(ps[0].Items) != 4 || ps[0].Items[3].ID != "1" { // 3, 3.1, 3.2 and the list under "Quiet hours"; not its slug
		t.Errorf("items = %+v", ps[0].Items)
	}
	ps, err = e.pen.RulePages(ctx, []int64{e.yard.ID, e.basic.ID})
	e.must(err)
	if len(ps) != 1 || len(ps[0].ChatIDs) != 2 {
		t.Fatalf("same page = %+v", ps)
	}
}

func TestRepeatedNumberIsNotCitable(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	// Two lists under unnumbered headings: readers see "1" twice.
	e.pg.publish(e.pg.draft(e.yardRules.ID, "## Noise\n1. Quiet after 22:00\n## Parking\n1. Park straight").ID)
	_, err := e.pen.RuleIn(ctx, e.yard.ID, nil, "1")
	fieldErr(t, err, "rule", "unknown")
	ps, err := e.pen.RulePages(ctx, []int64{e.yard.ID})
	e.must(err)
	for _, it := range ps[0].Items {
		if it.ID == "1" {
			t.Errorf("the repeated number is offered: %+v", ps[0].Items)
		}
	}
	r := e.req(domain.PenaltyWarning, 0, e.yard)
	r.Rule = e.cite(e.yardRules, 2, "1")
	_, err = e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "rule", "invalid")
}

func TestChatAdminCheckOutsideTheWriteTransaction(t *testing.T) {
	e := newRulesEnv(t)
	var dbErr error
	e.mod.onAdmin = func() {
		// Another database user while Telegram is being asked: it must not wait for the issue's transaction.
		c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, dbErr = e.r.Chats.List(c)
	}
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Via, r.CheckChatAdmin = domain.ViaPanel, true
	e.issue(r)
	if dbErr != nil {
		t.Fatalf("database blocked during the Telegram call: %v", dbErr)
	}
}

func TestRulePagesWithoutChatsOfferDefault(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	ps, err := e.pen.RulePages(ctx, nil)
	e.must(err)
	if len(ps) != 1 || ps[0].PageID != e.yardRules.ID || len(ps[0].ChatIDs) != 0 || len(ps[0].Items) == 0 {
		t.Fatalf("pages = %+v", ps)
	}
	st, err := e.pg.pages.Settings(ctx)
	e.must(err)
	st.DefaultRulesPageID = nil
	_, err = e.pg.pages.SaveSettings(ctx, st, e.a)
	e.must(err)
	if ps, err := e.pen.RulePages(ctx, nil); err != nil || len(ps) != 0 {
		t.Fatalf("no default = %+v %v", ps, err)
	}
}

func TestIssueCitesSeveralRules(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	r := e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule = e.cite(e.yardRules, 1, "3.2,3.1,3.2") // out of order, repeated
	pen := e.issue(r)
	got, err := e.r.Penalties.Get(ctx, pen.ID)
	e.must(err)
	if got.RulesAnchor != "3.1,3.2" || got.RuleNumbers() != "3.1, 3.2" {
		t.Fatalf("stored = %q", got.RulesAnchor)
	}
	cited, err := e.pen.Cite(ctx, got)
	e.must(err)
	if cited == nil || len(cited.Items) != 2 || cited.Items[0].Text != "No insults" || cited.Items[1].Text != "No shouting" ||
		cited.Items[1].URL != "https://home.example/p/rules?v=1#3.2" {
		t.Fatalf("cite = %+v", cited)
	}
	line, err := e.pen.RuleLine(ctx, "en", got, true)
	e.must(err)
	if !strings.Contains(line, "3.1: No insults") || !strings.Contains(line, "3.2: No shouting") {
		t.Fatalf("line = %q", line)
	}
	if short, _ := e.pen.RuleLine(ctx, "en", got, false); !strings.Contains(short, "3.1, 3.2") {
		t.Fatalf("short = %q", short)
	}

	r = e.req(domain.PenaltyMute, time.Hour, e.yard)
	r.Rule = e.cite(e.yardRules, 1, "3.1,9.9")
	_, err = e.pen.Issue(ctx, r, e.a)
	fieldErr(t, err, "rule", "invalid")
}

func TestRuleInSeveral(t *testing.T) {
	t.Parallel()
	e := newRulesEnv(t)
	ref, err := e.pen.RuleIn(ctx, e.yard.ID, nil, "3.2,3.1")
	e.must(err)
	if ref.Anchor != "3.1,3.2" {
		t.Fatalf("ref = %+v", ref)
	}
	_, err = e.pen.RuleIn(ctx, e.yard.ID, nil, "3.1,9.9")
	fieldErr(t, err, "rule", "unknown")
}
