package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func TestWorkHours(t *testing.T) {
	loc := kyiv
	at := func(s string) time.Time {
		x, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	h := domain.DefaultWorkHours() // Monday to Friday, 9 to 18
	h.DaysOff = []string{"2026-12-25"}
	for _, c := range []struct {
		from string
		d    time.Duration
		want string
	}{
		{"2026-12-21 10:00", 2 * time.Hour, "2026-12-21 12:00"},
		{"2026-12-21 17:00", 2 * time.Hour, "2026-12-22 10:00"},
		{"2026-12-21 03:00", time.Hour, "2026-12-21 10:00"},
		{"2026-12-21 09:00", 9 * time.Hour, "2026-12-21 18:00"},
		{"2026-12-24 17:30", time.Hour, "2026-12-28 09:30"},     // Friday is a holiday, then the weekend
		{"2027-03-26 17:00", 2 * time.Hour, "2027-03-29 10:00"}, // the clocks change on Sunday
	} {
		got, ok := h.Add(at(c.from), c.d, loc)
		if !ok || !got.Equal(at(c.want)) {
			t.Errorf("%s + %v = %v, want %s", c.from, c.d, got, c.want)
		}
		if b := h.Between(at(c.from), at(c.want), loc); b != c.d {
			t.Errorf("between %s and %s = %v, want %v", c.from, c.want, b, c.d)
		}
	}
	if _, ok := (domain.WorkHours{}).Add(at("2026-12-21 10:00"), time.Hour, loc); ok {
		t.Error("hours without a working day gave a deadline")
	}
}

// deadlineEnv is a requests service whose clock runs in Kyiv, with the bot's texts.
func deadlineEnv(t *testing.T) *reqEnv {
	t.Helper()
	r := newReqEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	r.svc.I18n, r.svc.Location = tr, kyiv
	r.svc.Notifier = &domain.Notifier{R: r.r, Now: r.clock.Now, I18n: tr}
	r.link(r.a, "601")
	r.link(r.dispatcher, "610")
	r.link(r.plumber, "611")
	return r
}

func (r *reqEnv) deadline(d domain.RequestDeadline) domain.RequestDeadline {
	r.t.Helper()
	d.Enabled = true
	out, err := r.svc.SaveDeadline(ctx, d, domain.Actor{})
	if err != nil {
		r.t.Fatalf("deadline: %v", err)
	}
	return out
}

// pass moves the clock and lets the deadlines act.
func (r *reqEnv) pass(d time.Duration) int {
	r.t.Helper()
	r.clock.Advance(d)
	n, err := r.svc.RunDeadlines(ctx)
	if err != nil {
		r.t.Fatalf("run: %v", err)
	}
	return n
}

// told counts the messages queued for a person with that word in them.
func (r *reqEnv) told(u domain.User, word string) int {
	r.t.Helper()
	var n int
	if err := r.db.QueryRow(`SELECT count(*) FROM outbox WHERE user_id = ? AND instr(payload, ?) > 0`, u.ID, word).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

func (r *reqEnv) step(u domain.User, id int64, edge string, in domain.TransitionInput) {
	r.t.Helper()
	if _, err := r.svc.Transition(ctx, u, id, edge, in, actor(u)); err != nil {
		r.t.Fatalf("%s: %v", edge, err)
	}
}

func TestDeadlineOnAStep(t *testing.T) {
	r := deadlineEnv(t)
	r.deadline(domain.RequestDeadline{Process: "basic", State: "new", Limit: 60, Steps: []domain.DeadlineStep{
		{After: -15, Do: domain.DeadlineRemind}, {After: 0, Do: domain.DeadlineDispatchers},
		{After: 60, Do: domain.DeadlineUrgency, UrgencyID: r.urgent.ID}}})
	r.clock.Advance(time.Minute)
	req := r.file(r.a, domain.NewRequest{})
	if v := r.view(r.dispatcher, req.ID); len(v.Dues) != 1 || v.Dues[0].Overdue || !v.Dues[0].At.Equal(req.CreatedAt.Add(time.Hour)) {
		t.Fatalf("dues = %+v", v.Dues)
	}
	if v := r.view(r.a, req.ID); len(v.Dues) != 0 {
		t.Fatal("the resident reads the team's deadline")
	}
	if n := r.pass(30 * time.Minute); n != 0 {
		t.Fatalf("acted early: %d", n)
	}
	r.pass(20 * time.Minute)
	r.pass(time.Minute)
	if n := r.told(r.dispatcher, "Наближається"); n != 1 {
		t.Fatalf("reminded %d times", n)
	}
	r.pass(15 * time.Minute)
	if n := r.told(r.dispatcher, "Минув строк"); n != 1 {
		t.Fatalf("told of the deadline %d times", n)
	}
	items, total, err := r.svc.List(ctx, r.dispatcher, domain.RequestQuery{Overdue: true}, false)
	if err != nil || total != 1 || items[0].Due == nil || !items[0].Due.Overdue {
		t.Fatalf("overdue = %+v, %d, %v", items, total, err)
	}
	r.pass(time.Hour)
	if v := r.view(r.dispatcher, req.ID); v.UrgencyID != r.urgent.ID {
		t.Fatal("the urgency was not raised")
	}
	// Moving on ends it; coming back to the step starts it anew.
	r.step(r.dispatcher, req.ID, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}})
	if n, _ := r.svc.OverdueCount(ctx); n != 0 {
		t.Fatalf("overdue after moving on = %d", n)
	}
	if _, err := r.svc.Move(ctx, r.dispatcher, req.ID, "new", "again", false, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	r.pass(61 * time.Minute)
	// Now it has an assignee: the reminder is theirs, and only the latest of the missed ones goes out.
	if n := r.told(r.plumber, "строк"); n != 1 {
		t.Fatalf("the assignee was told %d times", n)
	}
	if n := r.told(r.dispatcher, "Минув строк"); n != 2 {
		t.Fatalf("the dispatcher was told %d times", n)
	}
}

func TestDeadlineClosesByItself(t *testing.T) {
	r := deadlineEnv(t)
	bad := domain.RequestDeadline{Process: "basic", State: "done", Limit: 72 * 60, Enabled: true,
		Steps: []domain.DeadlineStep{{Do: domain.DeadlineEdge, Edge: "close"}}}
	var ve *domain.ValidationError
	if _, err := r.svc.SaveDeadline(ctx, bad, domain.Actor{}); !errors.As(err, &ve) || ve.Fields["steps.0.text"] != "required" {
		t.Fatalf("closing without the outcome it asks for = %v", err)
	}
	bad.Steps[0].Text = "Closed: no answer in 72 hours"
	r.deadline(bad)
	r.clock.Advance(time.Minute)
	req := r.file(r.a, domain.NewRequest{})
	r.step(r.dispatcher, req.ID, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}})
	r.step(r.plumber, req.ID, "start", domain.TransitionInput{})
	r.step(r.plumber, req.ID, "finish", domain.TransitionInput{Texts: map[string]string{"note": "done"}})
	r.pass(71 * time.Hour)
	if v := r.view(r.a, req.ID); v.State != "done" {
		t.Fatalf("closed early: %s", v.State)
	}
	r.pass(time.Hour)
	v := r.view(r.a, req.ID)
	last := v.Entries[len(v.Entries)-1]
	if v.State != "closed" || v.ClosedAt == nil || last.Text != "Closed: no answer in 72 hours" || !last.Public || last.AuthorUserID != nil {
		t.Fatalf("state %s, last entry %+v", v.State, last)
	}
	if n := r.told(r.a, "no answer in 72 hours"); n != 1 {
		t.Fatalf("the resident heard %d times", n)
	}
	if r.pass(time.Hour) != 0 {
		t.Fatal("a closed request was touched")
	}
}

func TestDeadlineOfTheWholeRequestPauses(t *testing.T) {
	r := deadlineEnv(t)
	g := domain.BasicProcess
	g.Nodes = append([]domain.ProcessNode{}, g.Nodes...)
	for i := range g.Nodes {
		g.Nodes[i].PausesDeadline = g.Nodes[i].ID == "accepted"
	}
	if _, _, err := r.svc.SaveProcessDraft(ctx, "basic", nil, g, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r.deadline(domain.RequestDeadline{Limit: 10 * 60})
	r.clock.Advance(time.Minute)
	req := r.file(r.a, domain.NewRequest{})
	r.pass(4 * time.Hour)
	r.step(r.dispatcher, req.ID, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}})
	r.pass(100 * time.Hour)
	if v := r.view(r.dispatcher, req.ID); len(v.Dues) != 1 || !v.Dues[0].Paused || v.Dues[0].Overdue {
		t.Fatalf("paused = %+v", v.Dues)
	}
	r.step(r.plumber, req.ID, "start", domain.TransitionInput{})
	v := r.view(r.dispatcher, req.ID)
	if want := r.clock.Now().Add(6 * time.Hour); v.Dues[0].Paused || !v.Dues[0].At.Equal(want) {
		t.Fatalf("due %v, want %v", v.Dues[0].At, want)
	}
}

func TestDeadlineRuleChoiceAndOldMoments(t *testing.T) {
	r := deadlineEnv(t)
	req := r.file(r.a, domain.NewRequest{})
	r.clock.Advance(48 * time.Hour)
	// A rule saved now shows the old request as overdue but sends nothing about the past.
	r.deadline(domain.RequestDeadline{Limit: 60, Steps: []domain.DeadlineStep{{Do: domain.DeadlineDispatchers}}})
	if n := r.pass(time.Minute); n != 0 {
		t.Fatalf("acted on the past: %d", n)
	}
	if n, _ := r.svc.OverdueCount(ctx); n != 1 {
		t.Fatalf("overdue = %d", n)
	}
	// The category's rule wins over the urgency's, and both over the general one.
	r.deadline(domain.RequestDeadline{Limit: 70 * 60, UrgencyID: &r.normal.ID})
	r.deadline(domain.RequestDeadline{Limit: 80 * 60, CategoryID: &r.cat.ID})
	if v := r.view(r.dispatcher, req.ID); v.Dues[0].Deadline.Limit != 80*60 {
		t.Fatalf("rule = %+v", v.Dues[0].Deadline)
	}
	var ve *domain.ValidationError
	if _, err := r.svc.SaveDeadline(ctx, domain.RequestDeadline{Limit: 90, CategoryID: &r.cat.ID, Enabled: true}, domain.Actor{}); !errors.As(err, &ve) || ve.Fields["state"] != "taken" {
		t.Fatalf("a second rule for the same = %v", err)
	}
	for _, d := range []domain.RequestDeadline{
		{Limit: 1},
		{Limit: 60, Process: "basic"},
		{Limit: 60, Process: "basic", State: "closed"},
		{Limit: 60, Process: "nope", State: "new"},
		{Limit: 60, UrgencyID: &r.urgent.ID, Steps: []domain.DeadlineStep{{Do: domain.DeadlineEdge, Edge: "reject"}}},
		{Limit: 60, UrgencyID: &r.urgent.ID, Steps: []domain.DeadlineStep{{After: -60, Do: domain.DeadlineRemind}}},
		{Limit: 60, UrgencyID: &r.urgent.ID, Steps: []domain.DeadlineStep{{Do: domain.DeadlineLabel, LabelID: 99}}},
		{Limit: 60, Process: "basic", State: "new", Steps: []domain.DeadlineStep{{Do: domain.DeadlineEdge, Edge: "accept", Text: "x"}}},
	} {
		if _, err := r.svc.SaveDeadline(ctx, d, domain.Actor{}); !errors.As(err, new(*domain.ValidationError)) {
			t.Errorf("%+v = %v", d, err)
		}
	}
}

func TestDeadlineRemindsApprovers(t *testing.T) {
	r := deadlineEnv(t)
	r.mkRole("board", domain.PermRequestsApprove)
	member := r.get(r.mkUser("+380500000020", holding("board")).ID)
	r.link(member, "620")
	g := domain.Process{Nodes: []domain.ProcessNode{
		{ID: "new", Kind: domain.NodeStart, Name: map[string]string{"en": "New"}},
		{ID: "closed", Kind: domain.NodeFinal, Name: map[string]string{"en": "Closed"}}},
		Edges: []domain.ProcessEdge{{ID: "ok", From: "new", To: "closed", Label: map[string]string{"en": "Approve"},
			Approvals: &domain.ProcessApprovals{Who: []string{"role:board"}, Count: 1}}}}
	p, _, err := r.svc.SaveProcessDraft(ctx, "vote", map[string]string{"en": "Vote"}, g, domain.Actor{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.PublishProcess(ctx, p.Key, domain.ProcessPublishInput{}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r.cat.Process = p.Key
	if _, err := r.svc.SaveCategory(ctx, r.cat, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r.deadline(domain.RequestDeadline{Process: p.Key, State: "new", Limit: 60, Steps: []domain.DeadlineStep{{Do: domain.DeadlineRemind}}})
	r.clock.Advance(time.Minute)
	r.file(r.a, domain.NewRequest{})
	r.pass(time.Hour)
	if r.told(member, "Минув строк") != 1 || r.told(r.dispatcher, "Минув строк") != 0 {
		t.Fatal("the vote's deadline should reach the approver only")
	}
}

func TestDeadlineMovesStopInALoop(t *testing.T) {
	r := deadlineEnv(t)
	name := func(s string) map[string]string { return map[string]string{"en": s} }
	who := []string{"permission:requests.dispatch"}
	g := domain.Process{Nodes: []domain.ProcessNode{{ID: "a", Kind: domain.NodeStart, Name: name("A")}, {ID: "b", Name: name("B")},
		{ID: "closed", Kind: domain.NodeFinal, Name: name("Closed")}},
		Edges: []domain.ProcessEdge{{ID: "ab", From: "a", To: "b", Label: name("to B"), Who: who},
			{ID: "ba", From: "b", To: "a", Label: name("to A"), Who: who}, {ID: "end", From: "b", To: "closed", Label: name("End"), Who: who}}}
	if _, _, err := r.svc.SaveProcessDraft(ctx, "loop", name("Loop"), g, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.PublishProcess(ctx, "loop", domain.ProcessPublishInput{}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	r.cat.Process = "loop"
	if _, err := r.svc.SaveCategory(ctx, r.cat, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	for s, e := range map[string]string{"a": "ab", "b": "ba"} {
		r.deadline(domain.RequestDeadline{Process: "loop", State: s, Limit: 5, Steps: []domain.DeadlineStep{{Do: domain.DeadlineEdge, Edge: e}}})
	}
	r.clock.Advance(time.Minute)
	req := r.file(r.a, domain.NewRequest{})
	for range 12 {
		r.pass(6 * time.Minute)
	}
	moves, stuck := 0, 0
	for _, e := range r.view(r.dispatcher, req.ID).Entries {
		if e.Kind == domain.EntryTransition {
			moves++
		}
		if e.Data["deadline_stuck"] != nil {
			stuck++
		}
	}
	if moves != 5 || stuck != 1 {
		t.Fatalf("moves %d, stuck %d", moves, stuck)
	}
	if !strings.Contains(req.Process, "loop") {
		t.Fatal(req.Process)
	}
}
