package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// statusEnv is a projects module with the Feed, a chat behind the label "residents", the outbox worker that records
// the status message's copies, and a published project "Cameras" with a team (money, lead) and no parts switched on.
type statusEnv struct {
	*feedEnv
	p           *projEnv
	svc         *domain.ProjectService
	label       domain.Label
	w           *domain.OutboxWorker
	timer       *domain.ProjectStatusTimer
	pr          domain.Project
	money, lead domain.User
	resident    domain.User
	garage      int64    // a parking space the team and the resident live in
	links       []string // login links minted, by next path
}

func newStatusEnv(t *testing.T) *statusEnv {
	t.Helper()
	f := newFeedEnv(t, "https://example.com")
	n := f.notifier()
	s := &statusEnv{feedEnv: f}
	s.svc = &domain.ProjectService{R: f.r, Now: f.clock.Now, Modules: f.modules, Data: f.data, Catalog: f.catalog, I18n: n.I18n,
		DefaultLocale: n.DefaultLocale, Notifier: n, PublicURL: "https://example.com", Feed: f.feed,
		BotURL: func() string { return "https://t.me/test_bot" }, Messengers: domain.Messengers{"telegram": f.msgr}}
	s.svc.LoginLink = func(_ ctxT, _ int64, next string) (string, error) {
		s.links = append(s.links, next)
		return "https://example.com/login/link?t=secret", nil
	}
	f.modules.Defs = append(f.modules.Defs, on(s.svc.Def()))
	f.must(f.modules.EnsureAll(ctx))
	s.p = &projEnv{env: f.env, modules: f.modules, svc: s.svc, admin: f.admin}
	s.label = f.chatLabel()
	s.w = f.worker()
	s.w.OnSent("project:", s.svc.StatusSent)
	s.timer = &domain.ProjectStatusTimer{S: s.svc, Log: discardLog()}
	// The team and the resident live in a parking space: residents, but of no counted home.
	s.garage = f.mkPremise(f.house.ID, "P-9", domain.PremiseParking, nil).ID
	s.money = f.mkResident("+380500000011", s.garage, func(u *domain.User) { u.FirstName = "Olena" })
	s.lead = f.mkResident("+380500000013", s.garage, func(u *domain.User) { u.FirstName = "Lead" })
	s.resident = f.mkResident("+380500000021", s.garage, func(u *domain.User) { u.FirstName = "Iryna" })
	f.link(s.resident, "9021")
	labels := []int64{s.label.ID}
	s.pr = s.p.create("Cameras", func(in *domain.ProjectInput) { in.Summary, in.LabelIDs = ptr("Two cameras over the yard"), &labels })
	s.p.team(s.pr.ID, domain.TeamMember{UserID: s.money.ID, Perms: domain.ProjectPerms{Money: true}},
		domain.TeamMember{UserID: s.lead.ID, Perms: domain.ProjectPerms{Manage: true}})
	s.p.publish(s.pr.ID)
	return s
}

func (s *statusEnv) update(in domain.ProjectInput) {
	s.t.Helper()
	_, err := s.svc.Update(ctx, s.pr.ID, in, s.f().admin, act(s.f().admin))
	s.must(err)
}

func (s *statusEnv) f() *feedEnv { return s.feedEnv }

func (s *statusEnv) post(pin bool) {
	s.t.Helper()
	if _, err := s.svc.PostStatus(ctx, s.pr.ID, pin, s.lead, act(s.lead)); err != nil {
		s.t.Fatal(err)
	}
}

func (s *statusEnv) message() domain.OutMessage {
	s.t.Helper()
	pr, err := s.r.Projects.Get(ctx, s.pr.ID)
	s.must(err)
	m, err := s.svc.StatusMessage(ctx, pr)
	s.must(err)
	return m
}

func (s *statusEnv) copies(state domain.ProjectMessageState) []domain.ProjectMessage {
	s.t.Helper()
	ms, err := s.r.Projects.Messages(ctx, s.pr.ID, state)
	s.must(err)
	return ms
}

func (s *statusEnv) tick() int {
	s.t.Helper()
	n, err := s.timer.RunOnce(ctx)
	s.must(err)
	return n
}

func buttons(m domain.OutMessage) []string {
	var out []string
	for _, row := range m.Keyboard {
		for _, b := range row {
			out = append(out, b.Text+" → "+b.URL)
		}
	}
	return out
}

func TestStatusMessageWithoutMoney(t *testing.T) {
	s := newStatusEnv(t)
	m := s.message()
	want := "🏗 <b>Cameras</b>\nthe whole community · Idea\nTwo cameras over the yard"
	if m.Text != want || !m.HTML {
		t.Fatalf("text = %q", m.Text)
	}
	// No money anywhere while the collection is off (§4.3): only More.
	if b := buttons(m); len(b) != 1 || b[0] != "More → https://t.me/test_bot?start=project_"+itoa(s.pr.ID) {
		t.Fatalf("buttons = %v", b)
	}
	// Expenses on, the collection off: the spent total and nothing else about money.
	on, pct := true, 40
	s.update(domain.ProjectInput{ExpensesOn: &on, Progress: &pct})
	_, err := s.svc.AddExpense(ctx, s.pr.ID, domain.ExpenseInput{What: "Cable", Amount: 125050, Day: "2026-11-27"}, s.f().admin, act(s.f().admin))
	s.must(err)
	m = s.message()
	for _, line := range []string{"Progress  ▓▓▓▓░░░░░░ 40%", "Spent 1,250.50\u00a0₴"} {
		if !strings.Contains(m.Text, line) {
			t.Errorf("text lacks %q:\n%s", line, m.Text)
		}
	}
	for _, no := range []string{"Collected", "Contributed", "How to pay"} {
		if strings.Contains(m.Text, no) {
			t.Errorf("text has %q:\n%s", no, m.Text)
		}
	}
	if len(buttons(m)) != 1 {
		t.Errorf("buttons = %v", buttons(m))
	}
}

// Every money number of the message is the project's, as on the cabinet's project page; the stage collecting now
// has its own line. Stage 1 collected (with HOA funds) and spent; stage 2 collects: "spent" must not read as more
// than collected.
func TestStatusMessageWithCollection(t *testing.T) {
	s := newStatusEnv(t)
	on, open := true, true
	ways := []domain.PayWay{{Kind: domain.PayJar, URL: "https://send.example/jar"}, {Kind: domain.PayCash, Text: "To the lead"}}
	s.update(domain.ProjectInput{CollectionOn: &on, ExpensesOn: &on, PayWays: &ways})
	first, err := s.svc.AddStage(ctx, s.pr.ID, domain.StageInput{Title: ptr("Battery"), Target: ptr(int64(1200000))}, s.lead, act(s.lead))
	s.must(err)
	flat1, flat2 := s.apt(s.house, 1), s.apt(s.house, 2)
	record := func(in domain.ContributionInput) {
		t.Helper()
		in.Way = domain.PayCash
		_, err := s.svc.Record(ctx, s.pr.ID, in, s.money, act(s.money))
		s.must(err)
	}
	record(domain.ContributionInput{StageID: first.ID, PremiseID: &flat2, Amount: 700000})
	record(domain.ContributionInput{StageID: first.ID, OtherName: "HOA funds", Amount: 500000})
	_, err = s.svc.AddExpense(ctx, s.pr.ID, domain.ExpenseInput{StageID: first.ID, What: "Battery", Amount: 1225000, Day: "2026-11-27"}, s.f().admin, act(s.f().admin))
	s.must(err)
	_, err = s.svc.UpdateStage(ctx, s.pr.ID, first.ID, domain.StageInput{Status: ptr(domain.ProjectDone)}, s.lead, act(s.lead))
	s.must(err)
	second, err := s.svc.AddStage(ctx, s.pr.ID, domain.StageInput{Title: ptr("Wiring <b>"), Target: ptr(int64(1300000)), CollectionOpen: &open}, s.lead, act(s.lead))
	s.must(err)
	record(domain.ContributionInput{StageID: second.ID, PremiseID: &flat1, Amount: 500000})
	m := s.message()
	want := "🏗 <b>Cameras</b>\nthe whole community · Idea\nTwo cameras over the yard\n\n" +
		"Stages: 1 of 2 done  ▓▓▓▓▓░░░░░ 50%\n" +
		"Collected 17,000\u00a0₴ of 25,000\u00a0₴  ▓▓▓▓▓▓░░░░ 68%\n" +
		"Contributed: 2 of 10 premises\n" +
		"Spent 12,250\u00a0₴\n" +
		"Collecting now for: Wiring &lt;b&gt; — 5,000\u00a0₴ of 13,000\u00a0₴\n" +
		"How to pay: jar · cash"
	if m.Text != want {
		t.Fatalf("text =\n%s\nwant\n%s", m.Text, want)
	}
	// The same totals as the cabinet's project page.
	d, err := s.svc.Get(ctx, s.pr.ID, s.resident)
	s.must(err)
	if d.Money.Totals.Collected != 1700000 || d.Money.Totals.Contributed != 2 || d.SpentTotal != 1225000 {
		t.Fatalf("cabinet totals = %+v, spent %d", d.Money.Totals, d.SpentTotal)
	}
	link := "https://t.me/test_bot?start=project_" + itoa(s.pr.ID)
	if b := buttons(m); len(b) != 2 || b[0] != "💰 I contributed → "+link || b[1] != "More → "+link {
		t.Fatalf("buttons = %v", b)
	}
	// A stage without a target says what it collected.
	_, err = s.svc.UpdateStage(ctx, s.pr.ID, second.ID, domain.StageInput{Target: ptr(int64(0))}, s.lead, act(s.lead))
	s.must(err)
	if m = s.message(); !strings.Contains(m.Text, "Collecting now for: Wiring &lt;b&gt; — 5,000\u00a0₴ collected\n") ||
		!strings.Contains(m.Text, "Collected 17,000\u00a0₴ of 12,000\u00a0₴") {
		t.Fatalf("no stage target:\n%s", m.Text)
	}
	// The collection closes: the same totals, no stage line, no ways to pay, no button.
	closed := false
	_, err = s.svc.UpdateStage(ctx, s.pr.ID, second.ID, domain.StageInput{CollectionOpen: &closed}, s.lead, act(s.lead))
	s.must(err)
	m = s.message()
	if strings.Contains(m.Text, "How to pay") || strings.Contains(m.Text, "Collecting now") || len(buttons(m)) != 1 ||
		!strings.Contains(m.Text, "Collected 17,000\u00a0₴ of 12,000\u00a0₴") || !strings.Contains(m.Text, "Spent 12,250\u00a0₴") {
		t.Fatalf("closed collection:\n%s\n%v", m.Text, buttons(m))
	}
	// Done: the final state keeps the numbers, the sign and More.
	s.update(domain.ProjectInput{Status: ptr(domain.ProjectDone)})
	m = s.message()
	if !strings.Contains(m.Text, "· ✅ Done") || len(buttons(m)) != 1 || strings.Contains(m.Text, "How to pay") {
		t.Fatalf("final:\n%s\n%v", m.Text, buttons(m))
	}
}

// A project without stages: its own collection is the project's, so there is no stage line.
func TestStatusMessageCollectionWithoutStages(t *testing.T) {
	s := newStatusEnv(t)
	on, open, target := true, true, int64(4800000)
	s.update(domain.ProjectInput{CollectionOn: &on, Collection: &domain.StageInput{Target: &target, CollectionOpen: &open}})
	m := s.message()
	if strings.Contains(m.Text, "Collecting now") || !strings.Contains(m.Text, "Collected 0\u00a0₴ of 48,000\u00a0₴  ░░░░░░░░░░ 0%") || len(buttons(m)) != 2 {
		t.Fatalf("text =\n%s\n%v", m.Text, buttons(m))
	}
}

func TestPostStatusRecordsEditsAndFinishes(t *testing.T) {
	s := newStatusEnv(t)
	s.post(true)
	a := s.lastAudit(domain.ActProjectStatusPosted)
	if a.Details["chats"] != float64(1) || a.Details["pin"] != true || a.ActorUserID == nil || *a.ActorUserID != s.lead.ID {
		t.Fatalf("audit = %+v", a)
	}
	s.drain(s.w)
	live := s.copies(domain.MessageLive)
	if len(live) != 1 || live[0].To.ChatID != superGroup || len(s.activePins(domain.ProjectOrigin(s.pr.ID))) != 1 {
		t.Fatalf("copies = %+v, pins = %+v", live, s.activePins(domain.ProjectOrigin(s.pr.ID)))
	}
	// Nothing changed: no edit, ever.
	s.clock.Advance(time.Minute)
	if s.tick() != 0 {
		t.Fatal("edited the same text")
	}
	// A change waits until 30 seconds after the last edit, then one edit.
	pct := 20
	s.update(domain.ProjectInput{Progress: &pct})
	if s.tick() != 1 {
		t.Fatal("not edited after a minute")
	}
	s.drain(s.w)
	pct = 30
	s.update(domain.ProjectInput{Progress: &pct})
	s.clock.Advance(10 * time.Second)
	if s.tick() != 0 {
		t.Fatal("edited within 30 seconds")
	}
	s.clock.Advance(25 * time.Second)
	if s.tick() != 1 {
		t.Fatal("not edited after 30 seconds")
	}
	s.drain(s.w)
	edits := s.msgr.editsMade()
	if len(edits) != 2 || !strings.Contains(edits[1].Msg.Text, "Progress  ▓▓▓░░░░░░░ 30%") {
		t.Fatalf("edits = %+v", edits)
	}
	// The module off: nothing; on again: it catches up.
	pct = 50
	s.update(domain.ProjectInput{Progress: &pct})
	s.clock.Advance(time.Minute)
	s.setModule(domain.ProjectsCode, false)
	if s.tick() != 0 {
		t.Fatal("edited while the module is off")
	}
	s.setModule(domain.ProjectsCode, true)
	if s.tick() != 1 {
		t.Fatal("not resumed")
	}
	s.drain(s.w)
	// Done: the final state at once (no 30-second wait), unpinned, never touched again.
	s.update(domain.ProjectInput{Status: ptr(domain.ProjectDone)})
	if s.tick() != 1 {
		t.Fatal("final state not queued")
	}
	s.drain(s.w)
	edits = s.msgr.editsMade()
	last := edits[len(edits)-1]
	if !strings.Contains(last.Msg.Text, "✅ Done") || len(buttons(last.Msg)) != 1 {
		t.Fatalf("final edit = %+v", last)
	}
	if len(s.copies(domain.MessageFinal)) != 1 || len(s.activePins(domain.ProjectOrigin(s.pr.ID))) != 0 || len(s.msgr.unpinnedMsgs()) != 1 {
		t.Fatalf("after finishing: copies %+v, unpins %+v", s.copies(""), s.msgr.unpinnedMsgs())
	}
	reopen := domain.ProjectExecution
	s.must(s.svc.Reopen(ctx, s.pr.ID, reopen, s.f().admin, act(s.f().admin)))
	s.clock.Advance(time.Minute)
	if s.tick() != 0 {
		t.Fatal("a final message was edited again")
	}
}

func TestPostStatusAgainReplacesThePrevious(t *testing.T) {
	s := newStatusEnv(t)
	s.post(true)
	s.drain(s.w)
	first := s.copies(domain.MessageLive)[0]
	s.post(false)
	s.drain(s.w)
	if r := s.copies(domain.MessageReplaced); len(r) != 1 || r[0].ID != first.ID {
		t.Fatalf("replaced = %+v", r)
	}
	if l := s.copies(domain.MessageLive); len(l) != 1 || l[0].ID == first.ID {
		t.Fatalf("live = %+v", l)
	}
	edits := s.msgr.editsMade()
	if len(edits) != 1 || edits[0].MessageID != first.MessageID || !strings.Contains(edits[0].Msg.Text, "out of date") || len(buttons(edits[0].Msg)) != 0 {
		t.Fatalf("edits = %+v", edits)
	}
	if len(s.activePins(domain.ProjectOrigin(s.pr.ID))) != 0 {
		t.Error("the replaced message is still pinned")
	}
	if a := s.lastAudit(domain.ActProjectStatusPosted); a.Details["replaced"] != float64(1) {
		t.Errorf("audit = %+v", a.Details)
	}

	// A copy of a posting that was still queued when it was replaced is replaced once it is sent.
	s.post(false)
	s.post(false)
	s.drain(s.w)
	if l := s.copies(domain.MessageLive); len(l) != 1 {
		t.Fatalf("live after a quick repost = %+v", s.copies(""))
	}
	edits = s.msgr.editsMade()
	if !strings.Contains(edits[len(edits)-1].Msg.Text, "out of date") {
		t.Fatalf("late copy not replaced: %+v", edits[len(edits)-1])
	}
}

func TestPostStatusRefusals(t *testing.T) {
	s := newStatusEnv(t)
	// Only the Project tick and admins.
	if _, err := s.svc.PostStatus(ctx, s.pr.ID, false, s.money, act(s.money)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("money member = %v", err)
	}
	if _, err := s.svc.PostStatus(ctx, s.pr.ID, false, s.resident, act(s.resident)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("resident = %v", err)
	}
	if _, err := s.svc.PostStatus(ctx, s.pr.ID, false, s.f().admin, act(s.f().admin)); err != nil {
		t.Errorf("admin = %v", err)
	}
	// A draft, no labels, labels without chats.
	draft := s.p.create("Draft")
	if _, err := s.svc.PostStatus(ctx, draft.ID, false, s.f().admin, act(s.f().admin)); !errors.Is(err, domain.ErrProjectDraft) {
		t.Errorf("draft = %v", err)
	}
	s.p.publish(draft.ID)
	var ve *domain.ValidationError
	if _, err := s.svc.PostStatus(ctx, draft.ID, false, s.f().admin, act(s.f().admin)); !errors.As(err, &ve) || ve.Fields["labelIds"] != "required" {
		t.Errorf("no labels = %v", err)
	}
	empty := []int64{s.mkLabel("nobody").ID}
	_, err := s.svc.Update(ctx, draft.ID, domain.ProjectInput{LabelIDs: &empty}, s.f().admin, act(s.f().admin))
	s.must(err)
	if _, err := s.svc.PostStatus(ctx, draft.ID, false, s.f().admin, act(s.f().admin)); !errors.As(err, &ve) || ve.Fields["labelIds"] != "no_chats" {
		t.Errorf("no chats = %v", err)
	}
	// A finished project, also for an admin.
	s.update(domain.ProjectInput{Status: ptr(domain.ProjectCancelled)})
	if _, err := s.svc.PostStatus(ctx, s.pr.ID, false, s.f().admin, act(s.f().admin)); !errors.Is(err, domain.ErrProjectFinished) {
		t.Errorf("finished = %v", err)
	}
}

func TestProjectDeepLink(t *testing.T) {
	s := newStatusEnv(t)
	start := func(external, id string) bool {
		t.Helper()
		ok, err := s.svc.OnStart(ctx, "telegram", external, external, "project_"+id)
		s.must(err)
		return ok
	}
	lastText := func() string {
		s.msgr.mu.Lock()
		defer s.msgr.mu.Unlock()
		return s.msgr.sends[len(s.msgr.sends)-1].Msg.Text
	}
	// Someone the bot does not know gets the usual /start.
	if start("777", itoa(s.pr.ID)) {
		t.Fatal("unknown person answered")
	}
	// A resident: the project's card in the bot (§9.1), sent at once; the login link only on Open in cabinet.
	if !start("9021", itoa(s.pr.ID)) || len(s.links) != 0 {
		t.Fatalf("links = %v", s.links)
	}
	if !strings.Contains(lastText(), "<b>Cameras</b>") || len(s.pending()) != 0 {
		t.Fatalf("answer = %q, queued %d", lastText(), len(s.pending()))
	}
	// A draft, an unknown id: one polite answer, no title, no link.
	draft := s.p.create("Secret plan")
	for _, id := range []string{itoa(draft.ID), "99999"} {
		if !start("9021", id) || strings.Contains(lastText(), "Secret") || lastText() != "This project is not available." {
			t.Errorf("project %s answered %q", id, lastText())
		}
	}
	if len(s.links) != 0 {
		t.Errorf("links = %v", s.links)
	}
	// The module off.
	s.setModule(domain.ProjectsCode, false)
	if !start("9021", itoa(s.pr.ID)) || lastText() != "Projects are turned off." {
		t.Errorf("off = %q", lastText())
	}
}

func TestProjectUpdates(t *testing.T) {
	s := newStatusEnv(t)
	in := domain.UpdateInput{Body: "The cameras are up.", LabelIDs: []int64{s.label.ID}, Important: true}
	if _, err := s.svc.PostUpdate(ctx, s.pr.ID, in, s.money, act(s.money)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("money member = %v", err)
	}
	post, err := s.svc.PostUpdate(ctx, s.pr.ID, in, s.lead, act(s.lead))
	if err != nil || post.ProjectID == nil || *post.ProjectID != s.pr.ID || post.State != domain.PostPublished || !post.Pinned() {
		t.Fatalf("update = %+v, %v", post, err)
	}
	rows, err := s.r.Outbox.ListByOrigin(ctx, "feed:"+itoa(post.ID))
	s.must(err)
	if len(rows) != 1 || rows[0].Msg.Text != "⚠️ 🏗 Cameras\n\nThe cameras are up." || !rows[0].Msg.Pin {
		t.Fatalf("telegram copy = %+v", rows)
	}
	if a := s.lastAudit(domain.ActFeedPostPublished); a.Details["projectId"] != float64(s.pr.ID) || *a.ActorUserID != s.lead.ID {
		t.Errorf("audit = %+v", a)
	}
	list, err := s.svc.Updates(ctx, s.pr.ID, s.resident)
	if err != nil || len(list) != 1 || list[0].ID != post.ID {
		t.Fatalf("updates = %+v, %v", list, err)
	}
	if feed, _, _ := s.feed.Published(ctx, "", 20); len(feed) != 1 || feed[0].ID != post.ID {
		t.Errorf("feed = %+v", feed)
	}
	// Not on a draft; not while the Feed is off (and none are shown then).
	draft := s.p.create("Draft")
	if _, err := s.svc.PostUpdate(ctx, draft.ID, in, s.f().admin, act(s.f().admin)); !errors.Is(err, domain.ErrProjectDraft) {
		t.Errorf("draft = %v", err)
	}
	s.setModule(domain.FeedCode, false)
	if _, err := s.svc.PostUpdate(ctx, s.pr.ID, in, s.lead, act(s.lead)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("feed off = %v", err)
	}
	if list, err := s.svc.Updates(ctx, s.pr.ID, s.resident); err != nil || len(list) != 0 {
		t.Errorf("updates while off = %+v, %v", list, err)
	}
	s.setModule(domain.FeedCode, true)
	// A finished project: admins only.
	s.update(domain.ProjectInput{Status: ptr(domain.ProjectDone)})
	if _, err := s.svc.PostUpdate(ctx, s.pr.ID, in, s.lead, act(s.lead)); !errors.Is(err, domain.ErrProjectFinished) {
		t.Errorf("finished, lead = %v", err)
	}
	if _, err := s.svc.PostUpdate(ctx, s.pr.ID, domain.UpdateInput{Body: "Done!"}, s.f().admin, act(s.f().admin)); err != nil {
		t.Errorf("finished, admin = %v", err)
	}
}

func TestProjectReadyToFinish(t *testing.T) {
	s := newStatusEnv(t)
	ready := func() bool {
		t.Helper()
		d, err := s.svc.Get(ctx, s.pr.ID, s.f().admin)
		s.must(err)
		return d.ReadyToFinish()
	}
	if ready() {
		t.Fatal("no stages")
	}
	a, err := s.svc.AddStage(ctx, s.pr.ID, domain.StageInput{Title: ptr("A")}, s.lead, act(s.lead))
	s.must(err)
	b, err := s.svc.AddStage(ctx, s.pr.ID, domain.StageInput{Title: ptr("B")}, s.lead, act(s.lead))
	s.must(err)
	set := func(st domain.ProjectStage, to domain.ProjectStatus) {
		t.Helper()
		_, err := s.svc.UpdateStage(ctx, s.pr.ID, st.ID, domain.StageInput{Status: &to}, s.lead, act(s.lead))
		s.must(err)
	}
	set(a, domain.ProjectCancelled)
	set(b, domain.ProjectCancelled)
	if ready() {
		t.Error("every stage cancelled")
	}
	set(b, domain.ProjectExecution)
	if ready() {
		t.Error("a stage in execution")
	}
	set(b, domain.ProjectDone)
	if !ready() {
		t.Error("done and cancelled stages")
	}
	s.update(domain.ProjectInput{Status: ptr(domain.ProjectDone)})
	if ready() {
		t.Error("the project is done")
	}
}

func (s *statusEnv) setModule(code string, on bool) {
	s.t.Helper()
	_, err := s.modules.SetEnabled(ctx, code, on, act(s.f().admin))
	s.must(err)
}

func TestPostStatusReachesPeopleOfTheLabel(t *testing.T) {
	s := newStatusEnv(t)
	s.bind(s.label, domain.LabelTarget{Type: domain.TargetUser, ID: s.resident.ID})
	s.post(true)
	s.drain(s.w)
	live := s.copies(domain.MessageLive)
	if len(live) != 2 {
		t.Fatalf("copies = %+v, want the chat's and the person's", live)
	}
	for _, p := range s.activePins(domain.ProjectOrigin(s.pr.ID)) {
		if p.To.ChatID == "9021" {
			t.Fatalf("pinned in a private chat: %+v", p)
		}
	}
	// A change reaches the person's copy too.
	pct := 40
	s.update(domain.ProjectInput{Progress: &pct})
	s.clock.Advance(time.Minute)
	if s.tick() != 1 {
		t.Fatal("not edited")
	}
	s.drain(s.w)
	person := false
	for _, e := range s.msgr.editsMade() {
		if e.To.ChatID == "9021" && strings.Contains(e.Msg.Text, "40%") {
			person = true
		}
	}
	if !person {
		t.Fatalf("edits = %+v, want the person's copy edited", s.msgr.editsMade())
	}
}
