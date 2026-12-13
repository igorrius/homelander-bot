package domain_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// fakeDrawer draws a report as one line naming it, and remembers what it drew.
type fakeDrawer struct {
	mu   sync.Mutex
	busy bool
	drew []domain.Report
}

func (d *fakeDrawer) draw(w io.Writer, format string, rep domain.Report) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.busy {
		return fmt.Errorf("drawing: %w", domain.ErrReportBusy)
	}
	d.drew = append(d.drew, rep)
	_, err := fmt.Fprintf(w, "%s %s %s %s", format, rep.Kind, rep.Level, rep.Lang)
	return err
}

func (d *fakeDrawer) PDF(_ context.Context, w io.Writer, rep domain.Report) error { return d.draw(w, "PDF", rep) }
func (d *fakeDrawer) PNG(_ context.Context, w io.Writer, rep domain.Report) error { return d.draw(w, "PNG", rep) }

func (d *fakeDrawer) last() domain.Report {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.drew[len(d.drew)-1]
}

// cardEnv is the poll bot env (a forum chat labelled "residents") with projects, the community reports and the
// report cards wired in, as main does.
type cardEnv struct {
	*botPollEnv
	projects  *domain.ProjectService
	community *domain.CommunityReportService
	cards     *domain.ReportCards
	draw      *fakeDrawer
	links     []string
	lead      domain.User // the project's Project tick
	money     domain.User // the project's Money tick only
	res       domain.User // a resident of flat 5
	pr        domain.Project
}

func newCardEnv(t *testing.T) *cardEnv {
	t.Helper()
	b := newBotPollEnv(t)
	n := b.polls.Notifier
	c := &cardEnv{botPollEnv: b, draw: &fakeDrawer{}}
	botURL := func() string { return "https://t.me/test_bot" }
	msgrs := domain.Messengers{"telegram": b.msgr}
	c.projects = &domain.ProjectService{R: b.r, Now: b.clock.Now, Modules: b.modules, Data: b.data, Catalog: b.catalog, I18n: n.I18n,
		DefaultLocale: n.DefaultLocale, Notifier: n, PublicURL: "https://example.com", BotURL: botURL, Messengers: msgrs}
	b.modules.Defs = append(b.modules.Defs, on(c.projects.Def()))
	b.must(b.modules.EnsureAll(ctx))
	c.community = &domain.CommunityReportService{R: b.r, Now: b.clock.Now, Modules: b.modules, I18n: n.I18n, DefaultLocale: n.DefaultLocale}
	c.cards = &domain.ReportCards{R: b.r, Now: b.clock.Now, I18n: n.I18n, Notifier: n, Draw: c.draw, Polls: b.polls, Projects: c.projects,
		Community: c.community, Messengers: msgrs, DefaultLocale: n.DefaultLocale, BotURL: botURL,
		LoginLink: func(_ context.Context, _ int64, next string) (string, error) {
			c.links = append(c.links, next)
			return "https://example.com/login/link?t=secret", nil
		}}
	b.w.OnSent("report:", c.cards.Sent)
	b.polls.BotURL = botURL
	b.polls.ReportButtons, c.projects.ReportButtons = true, true
	c.lead = b.mkUser("+380500000013", func(u *domain.User) { u.FirstName = "Lead" })
	c.money = b.mkUser("+380500000011", func(u *domain.User) { u.FirstName = "Olena" })
	c.res = b.voter("+380500000021", "9021", 5, b.owner)
	b.link(c.lead, "9013")
	b.link(c.money, "9011")
	labels := []int64{b.residents.ID}
	title := "Cameras"
	pr, err := c.projects.Create(ctx, domain.ProjectInput{Title: &title, LabelIDs: &labels}, b.admin, act(b.admin))
	b.must(err)
	_, err = c.projects.SetTeam(ctx, pr.ID, []domain.TeamMember{{UserID: c.lead.ID, Perms: domain.ProjectPerms{Manage: true}},
		{UserID: c.money.ID, Perms: domain.ProjectPerms{Money: true}}}, b.admin, act(b.admin))
	b.must(err)
	b.must(c.projects.Publish(ctx, pr.ID, b.admin, act(b.admin)))
	c.pr, err = b.r.Projects.Get(ctx, pr.ID)
	b.must(err)
	return c
}

// poll is an open poll of the house's owners, announced to the "residents" chat.
func (c *cardEnv) poll() domain.Poll {
	c.t.Helper()
	return c.open(func(in *domain.PollInput) { in.StatusIDs, in.LabelIDs = ptr([]int64{c.owner.ID}), ptr([]int64{c.residents.ID}) })
}

func (c *cardEnv) post(kind domain.ReportKind, id int64, pin bool, u domain.User, labels ...int64) (domain.CardPosted, error) {
	c.t.Helper()
	return c.cards.Post(ctx, kind, id, labels, pin, u, act(u))
}

// photos are the pictures sent to the forum chat, in order.
func (c *cardEnv) photos() []sentTo {
	var out []sentTo
	for _, s := range c.msgr.delivered() {
		if s.To.ChatID == superGroup && s.Msg.Image != nil {
			out = append(out, s)
		}
	}
	return out
}

func (c *cardEnv) cardsOf(origin string) []domain.ReportCard {
	c.t.Helper()
	cs, err := c.r.ReportCards.Cards(ctx, origin)
	c.must(err)
	return cs
}

func TestReportCardsRepostReplaces(t *testing.T) {
	c := newCardEnv(t)
	c.drain(c.w)
	p := c.poll()
	c.drain(c.w)
	origin := domain.ReportCardOrigin(domain.ReportPoll, p.ID)
	before := len(c.msgr.delivered())

	res, err := c.post(domain.ReportPoll, p.ID, false, c.admin)
	if err != nil || res != (domain.CardPosted{Chats: 1}) {
		t.Fatalf("first post = %+v, %v", res, err)
	}
	if r := c.draw.last(); r.Level != domain.ReportOpen || r.Lang != "en" {
		t.Fatalf("drawn = %s in %s, want the open level in the community's language", r.Level, r.Lang)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	ph := c.photos()
	if len(ph) != 1 || len(c.msgr.delivered()) != before+1 || string(ph[0].Msg.Image.Data) != "PNG poll open en" ||
		!strings.HasPrefix(ph[0].Msg.Text, "📊 Cameras in the yard?\nTurnout 0% (0 of ") ||
		ph[0].Msg.Keyboard[0][0].URL != "https://t.me/test_bot?start=poll_"+strconv.FormatInt(p.ID, 10) || ph[0].Msg.Pin {
		t.Fatalf("card = %+v", ph)
	}
	cs := c.cardsOf(origin)
	if len(cs) != 1 || cs[0].MessageID != ph[0].ID || cs[0].To != (domain.Destination{ChatID: superGroup}) {
		t.Fatalf("recorded = %+v", cs)
	}

	// Again, pinned: the card is edited in place and pinned, nothing new is sent.
	res, err = c.post(domain.ReportPoll, p.ID, true, c.admin)
	if err != nil || res != (domain.CardPosted{Chats: 1, Replaced: 1}) {
		t.Fatalf("repost = %+v, %v", res, err)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	ed := c.msgr.mediaEditsMade()
	if len(c.photos()) != 1 || len(ed) != 1 || ed[0].MessageID != cs[0].MessageID || ed[0].Msg.Image == nil ||
		!strings.HasPrefix(ed[0].Msg.Text, "📊 Cameras in the yard?") || len(ed[0].Msg.Keyboard) != 1 {
		t.Fatalf("media edits = %+v, photos %d", ed, len(c.photos()))
	}
	if pins := c.activePins(origin); len(pins) != 1 || pins[0].MessageID != cs[0].MessageID {
		t.Fatalf("pins = %+v", pins)
	}

	// Telegram refuses the edit (the card was deleted): a new card, recorded in its place.
	c.msgr.mediaErrs = []error{&domain.SendError{Kind: domain.SendPermanent, Err: errors.New("message to edit not found")}}
	if _, err := c.post(domain.ReportPoll, p.ID, false, c.admin); err != nil {
		t.Fatal(err)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	ph = c.photos()
	if len(ph) != 2 {
		t.Fatalf("photos = %d, want a new card", len(ph))
	}
	if cs := c.cardsOf(origin); len(cs) != 1 || cs[0].MessageID != ph[1].ID {
		t.Fatalf("recorded after the fallback = %+v", cs)
	}

	// Two postings before the outbox runs: one card, the later picture.
	c.draw.drew = nil
	other := c.open(func(in *domain.PollInput) {
		in.Question, in.StatusIDs, in.LabelIDs = ptr("Benches?"), ptr([]int64{c.owner.ID}), ptr([]int64{c.residents.ID})
	})
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	n := len(c.photos())
	for range 2 {
		if _, err := c.post(domain.ReportPoll, other.ID, false, c.admin); err != nil {
			t.Fatal(err)
		}
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	if got := len(c.photos()); got != n+1 {
		t.Fatalf("photos after two quick postings = %d, want %d", got, n+1)
	}
	var files int
	c.must(c.db.QueryRow(`SELECT count(*) FROM outbox_files`).Scan(&files))
	if files != 0 {
		t.Fatalf("%d pictures left after sending", files)
	}
	if n := c.auditOn(domain.ActReportPosted, domain.PollTarget(p.ID)); n != 3 {
		t.Fatalf("report.posted entries = %d", n)
	}
}

func TestReportCardsPermissions(t *testing.T) {
	c := newCardEnv(t)
	p := c.poll()
	pid := c.pr.ID
	cases := []struct {
		name string
		kind domain.ReportKind
		id   int64
		u    domain.User
		want error
	}{
		{"poll admin", domain.ReportPoll, p.ID, c.admin, nil},
		{"poll resident", domain.ReportPoll, p.ID, c.res, domain.ErrForbidden},
		{"poll project lead", domain.ReportPoll, p.ID, c.lead, domain.ErrForbidden},
		{"project admin", domain.ReportProject, pid, c.admin, nil},
		{"project Project tick", domain.ReportProject, pid, c.lead, nil},
		{"project Money tick", domain.ReportProject, pid, c.money, domain.ErrForbidden},
		{"project resident", domain.ReportProject, pid, c.res, domain.ErrForbidden},
		{"project Project tick in the cabinet", domain.ReportProject, pid, domain.CabinetUser(c.lead), nil},
		{"project admin in the cabinet", domain.ReportProject, pid, domain.CabinetUser(c.admin), domain.ErrForbidden},
		{"coverage resident", domain.ReportCoverage, 0, c.res, domain.ErrForbidden},
		{"coverage lead", domain.ReportCoverage, 0, c.lead, domain.ErrForbidden},
	}
	for _, tc := range cases {
		_, err := c.post(tc.kind, tc.id, false, tc.u, c.residents.ID)
		if (tc.want == nil) != (err == nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	// Coverage: the admin picks the labels; none, or labels without chats, are refused in words.
	if res, err := c.post(domain.ReportCoverage, 0, false, c.admin, c.residents.ID); err != nil || res.Chats != 1 {
		t.Fatalf("coverage = %+v, %v", res, err)
	}
	if r := c.draw.last(); r.Kind != domain.ReportCoverage || r.Level != domain.ReportOpen {
		t.Fatalf("drawn %s %s", r.Kind, r.Level)
	}
	_, err := c.post(domain.ReportCoverage, 0, false, c.admin)
	wantField(t, err, "labelIds", "required")
	empty := c.mkLabel("nobody")
	_, err = c.post(domain.ReportCoverage, 0, false, c.admin, empty.ID)
	wantField(t, err, "labelIds", "no_chats")
	_, err = c.post(domain.ReportCoverage, 0, false, c.admin, 999)
	wantField(t, err, "labelIds", "invalid")
	if _, err := c.post(domain.ReportRegister, 0, false, c.admin, c.residents.ID); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("register without Property = %v", err)
	}
	// A poll without labels has nowhere to go.
	bare := c.open(func(in *domain.PollInput) { in.Question = ptr("No labels?") })
	_, err = c.post(domain.ReportPoll, bare.ID, false, c.admin)
	wantField(t, err, "labelIds", "required")
	// A Done project's final report: the Project tick still posts it.
	_, err = c.projects.Update(ctx, pid, domain.ProjectInput{Status: ptr(domain.ProjectDone)}, c.lead, act(c.lead))
	c.must(err)
	if _, err := c.post(domain.ReportProject, pid, false, c.lead); err != nil {
		t.Errorf("Done project by the Project tick = %v", err)
	}
	// A draft has no report.
	title := "Draft"
	d, err := c.projects.Create(ctx, domain.ProjectInput{Title: &title, LabelIDs: ptr([]int64{c.residents.ID})}, c.admin, act(c.admin))
	c.must(err)
	if _, err := c.post(domain.ReportProject, d.ID, false, c.admin); !errors.Is(err, domain.ErrProjectDraft) {
		t.Errorf("draft = %v", err)
	}
	// A busy renderer: nothing queued, the error says to try later.
	c.draw.busy = true
	if _, err := c.post(domain.ReportPoll, p.ID, false, c.admin); !errors.Is(err, domain.ErrReportBusy) {
		t.Errorf("busy = %v", err)
	}
	// Only the open level goes out, whoever posts.
	for _, r := range c.draw.drew {
		if r.Level != domain.ReportOpen {
			t.Fatalf("a %s report was drawn for a chat", r.Level)
		}
	}
	pv, err := c.cards.Preview(ctx, domain.ReportProject, pid, nil, c.lead)
	if err != nil || len(pv.Places) != 1 || pv.Places[0].Title != "yard" || len(pv.Labels) != 1 {
		t.Fatalf("preview = %+v, %v", pv, err)
	}
}

func cardsT(t *testing.T) *domain.ReportCards {
	t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	return &domain.ReportCards{I18n: tr, BotURL: func() string { return "https://t.me/test_bot" }}
}

func TestReportCardsCaption(t *testing.T) {
	cards := cardsT(t)
	ranking := &domain.Ranking{Rows: []domain.RankRow{{Section: "Entrance 2", Done: 9, Of: 10}, {Section: "Entrance 1", Done: 5, Of: 10}}}
	poll := domain.Report{Kind: domain.ReportPoll, Title: "Cameras?", Ranking: ranking,
		KPIs: []domain.KPI{{Label: "Apartments voted", Value: domain.Count(32), Of: &domain.Amount{V: 50}}}}
	target := domain.Amount{V: 2000000, Unit: domain.UnitMoney}
	project := domain.Report{Kind: domain.ReportProject, Title: "Cameras",
		KPIs: []domain.KPI{{Label: "Collected", Value: domain.Money(900000), Of: &target}}}
	noTarget := domain.Report{Kind: domain.ReportProject, Title: "Benches", KPIs: []domain.KPI{{Label: "Collected", Value: domain.Money(5000)},
		{Label: "Premises contributed", Value: domain.Count(12), Of: &domain.Amount{V: 40}}}}
	progress := domain.Report{Kind: domain.ReportProject, Title: "Roof", Subtitle: "Stages: 2 of 5 done"}
	coverage := domain.Report{Kind: domain.ReportCoverage, Title: "Who is in Homelander",
		KPIs: []domain.KPI{{Label: "Apartments with residents", Value: domain.Count(32), Of: &domain.Amount{V: 50}}}}
	register := domain.Report{Kind: domain.ReportRegister, Title: "Ownership register", KPIs: []domain.KPI{{Label: "Premises", Value: domain.Count(40)},
		{Label: "Ownership verified", Value: domain.Count(10), Of: &domain.Amount{V: 40}}}}
	cases := []struct {
		rep        domain.Report
		loc        string
		text, link string
		button     string
	}{
		{poll, "en", "📊 Cameras?\nTurnout 64% (32 of 50) · Entrance 2 leads", "?start=poll_7", "Open the poll"},
		{poll, "uk", "📊 Cameras?\nЯвка 64% (32 з 50) · попереду Entrance 2", "?start=poll_7", "Відкрити опитування"},
		{project, "en", "🏗 Cameras\nCollected: 45% of the target", "?start=project_7", "Open the project"},
		{project, "uk", "🏗 Cameras\nCollected: 45% цілі", "?start=project_7", "Відкрити проєкт"},
		{noTarget, "en", "🏗 Benches\nPremises contributed: 12 of 40 (30%)", "?start=project_7", "Open the project"},
		{progress, "en", "🏗 Roof\nStages: 2 of 5 done", "?start=project_7", "Open the project"},
		{coverage, "en", "🏠 Who is in Homelander\nApartments with residents: 32 of 50 (64%)", "?start=home", "My home in the cabinet"},
		{register, "uk", "📋 Ownership register\nOwnership verified: 10 з 40 (25%)", "?start=home", "Мій дім у кабінеті"},
	}
	for _, tc := range cases {
		m := cards.CardMessage(tc.rep, tc.loc, 7)
		if m.Text != tc.text || m.HTML || len(m.Keyboard) != 1 || len(m.Keyboard[0]) != 1 ||
			m.Keyboard[0][0].URL != "https://t.me/test_bot"+tc.link || m.Keyboard[0][0].Text != tc.button {
			t.Errorf("%s %s:\n%q\n%+v", tc.rep.Kind, tc.loc, m.Text, m.Keyboard)
		}
	}
	// No single leader: a tie, or the folded "Other" ahead, says nothing about who leads.
	tie := poll
	tie.Ranking = &domain.Ranking{Rows: []domain.RankRow{{Section: "Entrance 2", Done: 5, Of: 10}, {Section: "Entrance 1", Done: 5, Of: 10}}}
	other := poll
	other.Ranking = &domain.Ranking{Rows: []domain.RankRow{{Section: "Other", Done: 2, Of: 2}, {Section: "Entrance 1", Done: 5, Of: 10}}}
	for _, r := range []domain.Report{tie, other} {
		if m := cards.CardMessage(r, "en", 7); m.Text != "📊 Cameras?\nTurnout 64% (32 of 50)" {
			t.Errorf("no leader: %q", m.Text)
		}
	}
	// Without an https bot address the card has no button.
	cards.BotURL = func() string { return "" }
	if m := cards.CardMessage(poll, "en", 7); len(m.Keyboard) != 0 {
		t.Errorf("button without a bot address: %+v", m.Keyboard)
	}
	// A long title is cut.
	long := poll
	long.Title = strings.Repeat("я", 400)
	if m := cards.CardMessage(long, "en", 7); len([]rune(m.Text)) > 300 {
		t.Errorf("caption of %d runes", len([]rune(m.Text)))
	}
}

// A label on people reaches them privately, like a Feed post: an "admins" label needs no Telegram group.
func TestReportCardsReachPeople(t *testing.T) {
	c := newCardEnv(t)
	c.drain(c.w)
	admins := c.mkLabel("admins")
	c.bind(admins, domain.LabelTarget{Type: domain.TargetUser, ID: c.lead.ID}, domain.LabelTarget{Type: domain.TargetUser, ID: c.money.ID})
	origin := domain.ReportCardOrigin(domain.ReportCoverage, 0)

	pv, err := c.cards.Preview(ctx, domain.ReportCoverage, 0, []int64{admins.ID, c.residents.ID}, c.admin)
	if err != nil || len(pv.Places) != 3 {
		t.Fatalf("preview = %+v, %v; want the chat and two people", pv, err)
	}
	people := map[int64]bool{}
	for _, p := range pv.Places {
		if p.User != 0 {
			people[p.User] = p.Title == ""
		}
	}
	if len(people) != 2 || !people[c.lead.ID] || !people[c.money.ID] {
		t.Fatalf("people = %+v, want both, without a title", people)
	}

	res, err := c.post(domain.ReportCoverage, 0, true, c.admin, admins.ID)
	if err != nil || res != (domain.CardPosted{Chats: 2}) {
		t.Fatalf("post = %+v, %v", res, err)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	got := map[string]sentTo{}
	for _, s := range c.msgr.delivered() {
		if s.Msg.Image != nil {
			got[s.To.ChatID] = s
		}
	}
	if len(got) != 2 || got["9013"].Msg.Image == nil || got["9011"].Msg.Image == nil || got["9013"].Msg.Pin || len(c.photos()) != 0 {
		t.Fatalf("cards = %+v, want one unpinned card to each person and none to the chat", got)
	}
	if pins := c.activePins(origin); len(pins) != 0 {
		t.Fatalf("pins = %+v, want none in private chats", pins)
	}
	if cs := c.cardsOf(origin); len(cs) != 2 {
		t.Fatalf("recorded = %+v", cs)
	}
	var rows int
	c.must(c.db.QueryRow(`SELECT count(*) FROM outbox WHERE origin = ? AND user_id = ?`, origin, c.lead.ID).Scan(&rows))
	if rows != 1 {
		t.Fatalf("outbox rows for the person = %d, want 1 marked with their user", rows)
	}

	// Again: each person gets a new card (an edit far up their chat would go unseen), nothing is edited.
	before := len(c.msgr.delivered())
	res, err = c.post(domain.ReportCoverage, 0, false, c.admin, admins.ID)
	if err != nil || res != (domain.CardPosted{Chats: 2}) {
		t.Fatalf("repost = %+v, %v", res, err)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	if ed := c.msgr.mediaEditsMade(); len(ed) != 0 {
		t.Fatalf("media edits = %+v, want none for people", ed)
	}
	fresh := 0
	for _, s := range c.msgr.delivered()[before:] {
		if s.Msg.Image != nil {
			fresh++
		}
	}
	if fresh != 2 {
		t.Fatalf("new cards on repost = %d, want one to each person", fresh)
	}
}

// TestReportCardsByKind (roles spec §5.3): each kind of report card needs its own permission. A holder of
// polls.results.view gets a poll's closed report in the bot and posts its card, but not the ownership register; a
// holder of property.manage posts the register and gets nothing of the poll beyond a resident's share.
func TestReportCardsByKind(t *testing.T) {
	c := newCardEnv(t)
	c.modules.Defs = append(c.modules.Defs, on((&domain.PropertyService{}).Def()))
	c.must(c.modules.EnsureAll(ctx))
	p := c.poll()
	results := c.mkRole("results", domain.PermPollsResultsView)
	property := c.mkRole("property", domain.PermPropertyManage)
	viewer := c.mkUser("+380501000020", holding(results.Key))
	c.link(viewer, "9520")
	keeper := c.mkUser("+380501000021", holding(property.Key))
	c.link(keeper, "9521")

	before := len(c.filesTo("9520"))
	c.pressReport("9520", "rep:f:poll:"+strconv.FormatInt(p.ID, 10))
	if files := c.filesTo("9520"); len(files) != before+1 || !strings.Contains(files[len(files)-1].Name, "-report-closed") {
		t.Fatalf("poll report for polls.results.view: %+v", files)
	}
	cases := []struct {
		name string
		kind domain.ReportKind
		id   int64
		u    domain.User
		want error
	}{
		{"poll card, polls.results.view", domain.ReportPoll, p.ID, viewer, nil},
		{"poll card, property.manage", domain.ReportPoll, p.ID, keeper, domain.ErrForbidden},
		{"register, polls.results.view", domain.ReportRegister, 0, viewer, domain.ErrForbidden},
		{"register, property.manage", domain.ReportRegister, 0, keeper, nil},
		{"coverage, property.manage", domain.ReportCoverage, 0, keeper, domain.ErrForbidden},
		{"coverage, polls.results.view", domain.ReportCoverage, 0, viewer, domain.ErrForbidden},
		{"register, Administrator", domain.ReportRegister, 0, c.admin, nil},
	}
	for _, tc := range cases {
		_, err := c.cards.Preview(ctx, tc.kind, tc.id, []int64{c.residents.ID}, tc.u)
		if (tc.want == nil) != (err == nil) || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	lib := &domain.ReportLibrary{R: c.r, Now: c.clock.Now, Polls: c.polls, Projects: c.projects, Community: c.community}
	kinds := func(u domain.User) map[domain.ReportKind]bool {
		es, err := lib.List(ctx, u)
		c.must(err)
		out := map[domain.ReportKind]bool{}
		for _, e := range es {
			out[e.Kind] = true
		}
		return out
	}
	if k := kinds(viewer); !k[domain.ReportPoll] || k[domain.ReportRegister] || k[domain.ReportProject] || k[domain.ReportCoverage] {
		t.Errorf("library for polls.results.view: %v", k)
	}
	if k := kinds(keeper); k[domain.ReportPoll] || !k[domain.ReportRegister] {
		t.Errorf("library for property.manage: %v", k)
	}
	if _, err := lib.Build(ctx, domain.ReportRegister, 0, domain.ReportClosed, "en", viewer); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("register built for polls.results.view: %v", err)
	}
	// A kind with no permission of its own fails closed, for anyone, before anything else is looked at.
	for _, u := range []domain.User{viewer, keeper, c.admin} {
		for _, kind := range []domain.ReportKind{domain.ReportDemo, "unknown"} {
			if _, err := lib.Build(ctx, kind, 0, "no-such-level", "en", u); !errors.Is(err, domain.ErrNotFound) {
				t.Errorf("%s built for user %d: %v, want ErrNotFound", kind, u.ID, err)
			}
		}
	}
}
