package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Deadlines of requests (spec 2026-12-15 §7, stage 3). A rule limits how long a request may stand on one step of its
// process, or take from filing to closing, and says what happens before, at and after that moment. When a request is due
// is never stored: it is worked out from its timeline, the rules and the working hours.

// What a deadline's step does.
const (
	// DeadlineRemind tells the people the request waits for: the approvers of a vote, else its assignees, else those who
	// hand out or take the category's new requests.
	DeadlineRemind = "remind"
	// DeadlineDispatchers tells the dispatchers.
	DeadlineDispatchers = "dispatchers"
	// DeadlineLabel posts to a label (a manager, a staff chat).
	DeadlineLabel = "label"
	// DeadlineUrgency sets the request's urgency.
	DeadlineUrgency = "urgency"
	// DeadlineEdge takes an edge of the process, such as closing after 72 hours without the resident's answer.
	DeadlineEdge = "edge"
)

// DeadlineActions lists what a deadline's step may do.
var DeadlineActions = []string{DeadlineRemind, DeadlineDispatchers, DeadlineLabel, DeadlineUrgency, DeadlineEdge}

// Limits of deadlines.
const (
	MaxRequestDeadlines = 100
	MaxDeadlineSteps    = 10
	MinDeadlineMinutes  = 5
	MaxDeadlineMinutes  = 366 * 24 * 60
	// maxAutoMoves is how many moves in a row deadlines make on a request before a person has to; it stops two steps
	// that send a request to each other.
	maxAutoMoves = 5
)

// deadlinePassed is the step number under which the deadline itself passing is remembered.
const deadlinePassed = -1

// DeadlineStep is one thing a rule does.
type DeadlineStep struct {
	// After is when, in minutes from the deadline: negative is before it.
	After     int    `json:"after"`
	Do        string `json:"do"`
	LabelID   int64  `json:"label_id,omitempty"`
	UrgencyID int64  `json:"urgency_id,omitempty"`
	Edge      string `json:"edge,omitempty"`
	// Text fills the text the edge asks for (an outcome), or goes with the move as a public comment.
	Text string `json:"text,omitempty"`
}

// RequestDeadline is a rule.
type RequestDeadline struct {
	ID int64
	// CategoryID and UrgencyID narrow the rule; nil: any. For one request the most specific rule applies: category and
	// urgency, then category, then urgency, then neither.
	CategoryID *int64
	UrgencyID  *int64
	// Process and State name the step whose time the rule limits; both empty: from filing to closing.
	Process string
	State   string
	Limit   int // minutes
	// WorkHours counts only the community's working hours; otherwise the clock runs day and night.
	WorkHours bool
	Steps     []DeadlineStep
	Enabled   bool
	// Rev grows with every change, so a changed rule acts anew; UpdatedAt is when: moments before it are not acted on.
	Rev       int
	UpdatedAt time.Time
}

// Whole reports whether the rule limits the time from filing to closing.
func (d RequestDeadline) Whole() bool { return d.State == "" }

func (d RequestDeadline) matches(r Request) bool {
	return d.Enabled && (d.CategoryID == nil || *d.CategoryID == r.CategoryID) &&
		(d.UrgencyID == nil || *d.UrgencyID == r.UrgencyID) && (d.Whole() || (d.Process == r.Process && d.State == r.State))
}

func (d RequestDeadline) weight() int {
	w := 0
	if d.CategoryID != nil {
		w += 2
	}
	if d.UrgencyID != nil {
		w++
	}
	return w
}

// DeadlineFired is one thing a rule did to a request.
type DeadlineFired struct {
	RequestID  int64
	DeadlineID int64
	Rev        int
	SinceEntry int64
	Step       int
}

// RequestDue is when a request is due by one rule.
type RequestDue struct {
	Deadline RequestDeadline
	// At is the moment; nil while the clock stands (Paused).
	At      *time.Time
	Paused  bool
	Overdue bool

	since int64
	clock requestClock
}

// ---- the clock ----

// clockSpan is a time a request stood on one step; To is zero while it still does.
type clockSpan struct {
	from, to time.Time
	counts   bool
}

type requestClock struct {
	spans []clockSpan
	hours *WorkHours // nil: day and night
	loc   *time.Location
}

func (c requestClock) add(t time.Time, d time.Duration) (time.Time, bool) {
	if c.hours == nil {
		return t.Add(max(d, 0)), true
	}
	return c.hours.Add(t, d, c.loc)
}

// at is the moment when d has passed on the clock; false when it stands and that moment has not come.
func (c requestClock) at(d time.Duration) (time.Time, bool) {
	for _, s := range c.spans {
		if !s.counts {
			continue
		}
		if s.to.IsZero() {
			return c.add(s.from, d)
		}
		passed := s.to.Sub(s.from)
		if c.hours != nil {
			passed = c.hours.Between(s.from, s.to, c.loc)
		}
		if passed >= d {
			return c.add(s.from, d)
		}
		d -= passed
	}
	return time.Time{}, false
}

// entryState is the step a timeline entry put the request on; "" when it did not move it.
func entryState(e RequestEntry) string {
	if e.Kind != EntryTransition && e.Kind != EntrySystem {
		return ""
	}
	if e.Data["merged_into"] != nil {
		return MergedState
	}
	to, _ := e.Data["to"].(string)
	return to
}

// spansOf reads where a request stood and when from its timeline; since is the entry that put it on its present step.
// The whole clock stands on final steps, on those that pause deadlines and while a project leads the request.
func spansOf(r Request, proc Process, entries []RequestEntry) (spans []clockSpan, since int64) {
	counts := func(state string) bool {
		n, _ := proc.Node(state)
		return !n.PausesDeadline && !n.Project && n.Kind != NodeFinal
	}
	state := proc.Start()
	spans = []clockSpan{{from: r.CreatedAt, counts: counts(state)}}
	for _, e := range entries {
		to := entryState(e)
		if to == "" || to == state {
			continue
		}
		state, since = to, e.ID
		spans[len(spans)-1].to = e.CreatedAt
		spans = append(spans, clockSpan{from: e.CreatedAt, counts: counts(state)})
	}
	return spans, since
}

// deadlineSet is what working out deadlines needs, read once per call.
type deadlineSet struct {
	rules []RequestDeadline
	hours WorkHours
	loc   *time.Location
	now   time.Time
}

func (s *RequestService) deadlineSet(ctx context.Context) (deadlineSet, error) {
	ds := deadlineSet{loc: zoneOr(s.Location), now: s.Now()}
	var err error
	if ds.rules, err = s.R.Requests.Deadlines(ctx); err != nil || len(ds.rules) == 0 {
		return ds, err
	}
	ds.hours, err = s.R.Requests.WorkHours(ctx)
	return ds, err
}

// dues are the deadlines of an open request: at most one for its step and one for the whole, the nearest first.
func (ds deadlineSet) dues(r Request, proc Process, entries []RequestEntry) []RequestDue {
	out := []RequestDue{}
	if r.ClosedAt != nil || r.DuplicateOf != nil {
		return out
	}
	var step, whole *RequestDeadline
	for i, d := range ds.rules {
		best := &step
		if d.Whole() {
			best = &whole
		}
		if d.matches(r) && (*best == nil || d.weight() > (*best).weight()) {
			*best = &ds.rules[i]
		}
	}
	if step == nil && whole == nil {
		return out
	}
	spans, since := spansOf(r, proc, entries)
	add := func(d *RequestDeadline, spans []clockSpan, since int64) {
		if d == nil {
			return
		}
		due := RequestDue{Deadline: *d, since: since, clock: requestClock{spans: spans, loc: ds.loc}}
		if d.WorkHours {
			due.clock.hours = &ds.hours
		}
		at, ok := due.clock.at(time.Duration(d.Limit) * time.Minute)
		if ok {
			due.At, due.Overdue = &at, !at.After(ds.now)
		}
		due.Paused = !ok
		out = append(out, due)
	}
	if step != nil {
		// A step's own limit runs on it even where the whole request's clock stands: "72 hours to answer, then close".
		last := spans[len(spans)-1]
		last.counts = true
		add(step, []clockSpan{last}, since)
	}
	add(whole, spans, 0)
	slices.SortStableFunc(out, func(a, b RequestDue) int {
		switch {
		case a.At == nil && b.At == nil:
			return 0
		case a.At == nil:
			return 1
		case b.At == nil:
			return -1
		}
		return a.At.Compare(*b.At)
	})
	return out
}

// procCache reads each process version once.
func (s *RequestService) procCache(ctx context.Context) func(r Request) Process {
	seen := map[string]Process{}
	return func(r Request) Process {
		k := r.Process + "/" + strconv.Itoa(r.ProcessVersion)
		p, ok := seen[k]
		if !ok {
			p = s.procOf(ctx, r)
			seen[k] = p
		}
		return p
	}
}

// openDues are the nearest deadlines of every open request that has one, by request id.
func (s *RequestService) openDues(ctx context.Context) (map[int64]RequestDue, error) {
	ds, err := s.deadlineSet(ctx)
	if err != nil || len(ds.rules) == 0 {
		return nil, err
	}
	open := true
	rs, _, err := s.R.Requests.List(ctx, RequestQuery{Open: &open, HideDuplicates: true, Limit: 100000})
	if err != nil {
		return nil, err
	}
	moves, err := s.R.Requests.OpenMoves(ctx)
	if err != nil {
		return nil, err
	}
	out, proc := map[int64]RequestDue{}, s.procCache(ctx)
	for _, r := range rs {
		if dues := ds.dues(r, proc(r), moves[r.ID]); len(dues) > 0 {
			out[r.ID] = dues[0]
		}
	}
	return out, nil
}

// OverdueCount is how many open requests are past a deadline.
func (s *RequestService) OverdueCount(ctx context.Context) (int, error) {
	dues, err := s.openDues(ctx)
	return len(overdueIDs(dues)), err
}

func overdueIDs(dues map[int64]RequestDue) []int64 {
	ids := []int64{}
	for id, d := range dues {
		if d.Overdue {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// ---- setting up ----

// Deadlines returns the rules.
func (s *RequestService) Deadlines(ctx context.Context) ([]RequestDeadline, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	return s.R.Requests.Deadlines(ctx)
}

// SaveDeadline creates (ID 0) or changes a rule; the caller holds requests.manage. A new or changed rule applies to open
// requests at once, but acts only on moments still to come, so saving it never sends a burst of messages about old ones.
func (s *RequestService) SaveDeadline(ctx context.Context, d RequestDeadline, a Actor) (RequestDeadline, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return d, err
	}
	v := validation{}
	if d.Limit < MinDeadlineMinutes || d.Limit > MaxDeadlineMinutes {
		v.add("limit", "invalid")
	}
	if (d.Process == "") != (d.State == "") {
		v.add("state", "required")
	}
	if len(d.Steps) > MaxDeadlineSteps {
		v.add("steps", "too_many")
	}
	if err := v.err(); err != nil {
		return d, err
	}
	if d.Steps == nil {
		d.Steps = []DeadlineStep{}
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if d.CategoryID != nil {
			if _, err := s.R.Requests.Category(ctx, *d.CategoryID); err != nil {
				v.add("categoryId", "invalid")
			}
		}
		if d.UrgencyID != nil {
			if _, err := s.R.Requests.Urgency(ctx, *d.UrgencyID); err != nil {
				v.add("urgencyId", "invalid")
			}
		}
		var proc Process
		if !d.Whole() {
			var err error
			if proc, err = s.process(ctx, d.Process, 0); err != nil {
				v.add("process", "invalid")
			} else if n, ok := proc.Node(d.State); !ok || n.Kind == NodeFinal {
				v.add("state", "invalid")
			}
		}
		for i := range d.Steps {
			if f, code := s.checkDeadlineStep(ctx, d, proc, &d.Steps[i]); code != "" {
				v.add("steps."+strconv.Itoa(i)+"."+f, code)
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		slices.SortStableFunc(d.Steps, func(a, b DeadlineStep) int { return a.After - b.After })
		have, err := s.R.Requests.Deadlines(ctx)
		if err != nil {
			return err
		}
		d.Rev, d.UpdatedAt = 1, s.Now()
		found := d.ID == 0
		for _, x := range have {
			if x.ID == d.ID {
				d.Rev, found = x.Rev+1, true
			} else if equalPtr(x.CategoryID, d.CategoryID) && equalPtr(x.UrgencyID, d.UrgencyID) && x.Process == d.Process && x.State == d.State {
				return &ValidationError{Fields: map[string]string{"state": "taken"}} // one rule for one thing
			}
		}
		if !found {
			return ErrNotFound
		}
		if d.ID == 0 && len(have) >= MaxRequestDeadlines {
			return &ValidationError{Fields: map[string]string{"limit": "too_many"}}
		}
		if err := s.R.Requests.SaveDeadline(ctx, &d); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestDeadlineSaved, 0, map[string]any{"deadline": d.ID, "category": d.CategoryID,
			"urgency": d.UrgencyID, "process": d.Process, "state": d.State, "limit": d.Limit, "workHours": d.WorkHours,
			"steps": len(d.Steps), "enabled": d.Enabled})
	})
	return d, err
}

// checkDeadlineStep checks and cleans one step; it returns the field that is wrong and why.
func (s *RequestService) checkDeadlineStep(ctx context.Context, d RequestDeadline, proc Process, st *DeadlineStep) (string, string) {
	if st.After <= -d.Limit || st.After > MaxDeadlineMinutes {
		return "after", "invalid"
	}
	clean := DeadlineStep{After: st.After, Do: st.Do}
	switch st.Do {
	case DeadlineRemind, DeadlineDispatchers:
	case DeadlineLabel:
		if _, err := s.R.Labels.Get(ctx, st.LabelID); err != nil {
			return "labelId", "invalid"
		}
		clean.LabelID = st.LabelID
	case DeadlineUrgency:
		if u, err := s.R.Requests.Urgency(ctx, st.UrgencyID); err != nil || u.Archived {
			return "urgencyId", "invalid"
		}
		clean.UrgencyID = st.UrgencyID
	case DeadlineEdge:
		if d.Whole() {
			return "do", "step_only" // the edge depends on where the request stands
		}
		clean.Edge, clean.Text = st.Edge, strings.TrimSpace(st.Text)
		if utf8.RuneCountInString(clean.Text) > MaxRequestText {
			return "text", "too_long"
		}
		e, ok := autoEdge(proc, d.State, clean.Edge)
		if !ok {
			return "edge", "invalid"
		}
		if f, code := autoFill(e, clean.Text); code != "" {
			return f, code
		}
	default:
		return "do", "invalid"
	}
	*st = clean
	return "", ""
}

// autoEdge finds an ordinary (not a vote) edge that leaves a step.
func autoEdge(p Process, state, id string) (ProcessEdge, bool) {
	for _, e := range p.Leaving(state) {
		if e.ID == id && e.Approvals == nil {
			return e, true
		}
	}
	return ProcessEdge{}, false
}

// textField is the text an edge asks for that a deadline fills: the first required one, else the first.
func textField(e ProcessEdge) (ProcessField, bool) {
	var first *ProcessField
	for i, f := range e.Require {
		if f.Type != PFieldText && f.Type != PFieldTextarea {
			continue
		}
		if f.Required {
			return f, true
		}
		if first == nil {
			first = &e.Require[i]
		}
	}
	if first == nil {
		return ProcessField{}, false
	}
	return *first, true
}

// autoFill says whether a deadline can take an edge with that text: it can give one text and nothing else.
func autoFill(e ProcessEdge, text string) (field, code string) {
	own, _ := textField(e)
	for _, f := range e.Require {
		switch {
		case !f.Required:
		case f.Key != own.Key:
			return "edge", "needs_person"
		case text == "":
			return "text", "required"
		case f.Type == PFieldText && strings.ContainsAny(text, "\n\r"):
			return "text", "invalid"
		}
	}
	return "", ""
}

// DeleteDeadline deletes a rule; what it did stays in the requests' timelines.
func (s *RequestService) DeleteDeadline(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Requests.DeleteDeadline(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestDeadlineDeleted, 0, map[string]any{"deadline": id})
	})
}

// ---- acting ----

// dueStep is a moment of a rule that has come for a request.
type dueStep struct {
	due  RequestDue
	step int
	at   time.Time
}

// pending are the moments that have come and were not acted on, in time order. Moments from before the rule was saved
// are left alone.
func (ds deadlineSet) pending(r Request, dues []RequestDue, fired map[DeadlineFired]bool) []dueStep {
	out := []dueStep{}
	for _, d := range dues {
		check := func(step, after int) {
			at, ok := d.clock.at(time.Duration(d.Deadline.Limit+after) * time.Minute)
			if !ok || at.After(ds.now) || !at.After(d.Deadline.UpdatedAt) || fired[d.key(r, step)] {
				return
			}
			out = append(out, dueStep{due: d, step: step, at: at})
		}
		check(deadlinePassed, 0)
		for i, st := range d.Deadline.Steps {
			check(i, st.After)
		}
	}
	slices.SortStableFunc(out, func(a, b dueStep) int { return a.at.Compare(b.at) })
	return out
}

func (d RequestDue) key(r Request, step int) DeadlineFired {
	return DeadlineFired{RequestID: r.ID, DeadlineID: d.Deadline.ID, Rev: d.Deadline.Rev, SinceEntry: d.since, Step: step}
}

// RunDeadlines acts on every deadline moment that has come and returns how many requests it touched; nothing while the
// module is off.
func (s *RequestService) RunDeadlines(ctx context.Context) (int, error) {
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return 0, err
	}
	ds, err := s.deadlineSet(ctx)
	if err != nil || len(ds.rules) == 0 {
		return 0, err
	}
	open := true
	rs, _, err := s.R.Requests.List(ctx, RequestQuery{Open: &open, HideDuplicates: true, Limit: 100000})
	if err != nil {
		return 0, err
	}
	moves, err := s.R.Requests.OpenMoves(ctx)
	if err != nil {
		return 0, err
	}
	fired, err := s.R.Requests.OpenFired(ctx)
	if err != nil {
		return 0, err
	}
	n, proc := 0, s.procCache(ctx)
	var errs []error
	for _, r := range rs {
		if len(ds.pending(r, ds.dues(r, proc(r), moves[r.ID]), fired)) == 0 {
			continue
		}
		// One request that fails must not hold up the others.
		if err := s.act(ctx, ds, r.ID, fired); err != nil {
			errs = append(errs, err)
			continue
		}
		n++
	}
	return n, errors.Join(errs...)
}

// deadlineNotice is a message a deadline sends once its transaction is done.
type deadlineNotice struct {
	do      string
	labelID int64
	due     time.Time
	passed  bool
}

// act does what has come for one request, read afresh inside the transaction.
func (s *RequestService) act(ctx context.Context, ds deadlineSet, id int64, fired map[DeadlineFired]bool) error {
	var (
		r       Request
		notices []deadlineNotice
		publics []string
		moved   bool
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if r, err = s.R.Requests.Get(ctx, id); err != nil {
			return err
		}
		entries, err := s.R.Requests.Entries(ctx, id)
		if err != nil {
			return err
		}
		proc := s.procOf(ctx, r)
		todo := ds.pending(r, ds.dues(r, proc, entries), fired)
		for _, p := range todo {
			if err := s.R.Requests.MarkFired(ctx, p.due.key(r, p.step), ds.now); err != nil {
				return err
			}
			if p.step == deadlinePassed {
				if err := s.deadlineEntry(ctx, r, map[string]any{"deadline_passed": true, "whole": p.due.Deadline.Whole(),
					"due": p.at.UTC().Format(time.RFC3339)}); err != nil {
					return err
				}
				s.event(ctx, RequestOverdueTopic, r, map[string]any{"due": p.at.UTC().Format(time.RFC3339), "whole": p.due.Deadline.Whole()})
				continue
			}
			st := p.due.Deadline.Steps[p.step]
			switch st.Do {
			case DeadlineRemind, DeadlineDispatchers, DeadlineLabel:
				n := deadlineNotice{do: st.Do, labelID: st.LabelID, passed: p.due.Overdue}
				if p.due.At != nil {
					n.due = *p.due.At
				}
				// After a pause of the service several reminders may have come at once: the last says it all.
				notices = slices.DeleteFunc(notices, func(x deadlineNotice) bool { return x.do == n.do && x.labelID == n.labelID })
				notices = append(notices, n)
			case DeadlineUrgency:
				u, err := s.R.Requests.Urgency(ctx, st.UrgencyID)
				if err != nil || u.Archived || r.UrgencyID == u.ID {
					continue
				}
				r.UrgencyID, r.UpdatedAt = st.UrgencyID, s.Now()
				if err := s.R.Requests.Update(ctx, r); err != nil {
					return err
				}
				if err := s.deadlineEntry(ctx, r, map[string]any{"deadline_urgency": u.ID, "urgency_name": u.Name}); err != nil {
					return err
				}
			case DeadlineEdge:
				if publics, moved, err = s.deadlineMove(ctx, &r, proc, st, entries); err != nil {
					return err
				}
				if moved {
					return nil // the rest was about the step it left
				}
				notices = append(notices, deadlineNotice{do: DeadlineDispatchers, due: p.at, passed: p.due.Overdue})
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if moved {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", strings.Join(publics, "\n\n"), 0) })
	}
	if proc := s.procOf(ctx, r); !proc.Final(r.State) && !moved {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyDeadlines(ctx, r, notices) })
	}
	return nil
}

func (s *RequestService) deadlineEntry(ctx context.Context, r Request, data map[string]any) error {
	_, err := s.addEntry(ctx, User{}, r, RequestEntry{Kind: EntrySystem, Data: data}, nil)
	return err
}

// deadlineMove takes an edge for a deadline. When it can't (the process changed, a condition does not hold, or deadlines
// alone have moved the request too many times in a row), the team reads so in the timeline and a person decides.
func (s *RequestService) deadlineMove(ctx context.Context, r *Request, proc Process, st DeadlineStep, entries []RequestEntry) ([]string, bool, error) {
	auto := 0
	for _, e := range slices.Backward(entries) {
		if e.Kind == EntryTransition {
			if e.Data["deadline"] == nil {
				break
			}
			auto++
		}
	}
	e, ok := autoEdge(proc, r.State, st.Edge)
	if ok {
		_, code := autoFill(e, st.Text)
		ok = code == "" && e.Holds(*r) && auto < maxAutoMoves
	}
	if !ok {
		return nil, false, s.deadlineEntry(ctx, *r, map[string]any{"deadline_stuck": st.Edge})
	}
	in := TransitionInput{Texts: map[string]string{}}
	f, asks := textField(e)
	if asks {
		in.Texts[f.Key] = st.Text
	}
	publics, err := s.moveAlong(ctx, User{}, r, proc, e, in, nil, map[string]any{"deadline": true}, ModuleActor(RequestsCode))
	if err == nil && !asks && st.Text != "" {
		publics = append(publics, st.Text)
		_, err = s.addEntry(ctx, User{}, *r, RequestEntry{Kind: EntryComment, Public: true, Text: st.Text,
			Data: map[string]any{"deadline": true}}, nil)
	}
	return publics, err == nil, err
}

// notifyDeadlines sends what a request's deadlines ask for, one message a person.
func (s *RequestService) notifyDeadlines(ctx context.Context, r Request, notices []deadlineNotice) {
	if s.Notifier == nil || s.I18n == nil {
		return
	}
	proc := s.procOf(ctx, r)
	node, _ := proc.Node(r.State)
	told := map[int64]bool{}
	for _, n := range notices {
		build := func(loc string) OutMessage {
			key := "dueSoon"
			if n.passed {
				key = "overdue"
			}
			due := ""
			if !n.due.IsZero() {
				due = n.due.In(zoneOr(s.Location)).Format("02.01 15:04")
			}
			return s.message(loc, key, r, "", true, "State", nodeName(node, false, loc), "Due", due)
		}
		switch n.do {
		case DeadlineLabel:
			_, _ = s.Notifier.SendToLabels(ctx, []int64{n.labelID}, build(s.locale(ctx)), requestOrigin(r.ID))
			continue
		case DeadlineDispatchers:
			for _, u := range s.dispatchers(ctx) {
				if !told[u.ID] {
					told[u.ID] = true
					s.send(ctx, u.ID, build, r)
				}
			}
		case DeadlineRemind:
			for _, id := range s.waitedFor(ctx, r, proc) {
				if !told[id] {
					told[id] = true
					s.send(ctx, id, build, r)
				}
			}
		}
	}
}

// waitedFor are the people a request waits for now: those who may still vote on it, else its assignees, else those who
// take or hand out its category's new requests.
func (s *RequestService) waitedFor(ctx context.Context, r Request, proc Process) []int64 {
	ids := []int64{}
	add := func(id int64) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, e := range proc.Leaving(r.State) {
		if e.Approvals == nil || !e.Holds(r) {
			continue
		}
		entries, err := s.R.Requests.Entries(ctx, r.ID)
		if err != nil {
			continue
		}
		_, voted, requester, _ := round(entries, e.ID)
		active := StatusActive
		us, _, err := s.R.Users.List(ctx, UserFilter{Status: &active, Permission: PermRequestsWork, Limit: 500})
		if err != nil {
			continue
		}
		for _, u := range us {
			if (requestViewer{user: u}).mayApprove(e, r, requester) && !voted[u.ID] {
				add(u.ID)
			}
		}
	}
	if len(ids) > 0 {
		return ids
	}
	if len(r.Assignees) > 0 {
		return r.Assignees
	}
	cat, err := s.R.Requests.Category(ctx, r.CategoryID)
	if err == nil && cat.TeamTakes() {
		for _, u := range s.teamOf(ctx, cat) {
			add(u.ID)
		}
	}
	if cat.Distribution != RequestDistTeam || len(ids) == 0 {
		for _, u := range s.dispatchers(ctx) {
			add(u.ID)
		}
	}
	return ids
}
