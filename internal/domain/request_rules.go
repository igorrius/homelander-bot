package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Rules that open requests from events without code (spec 2026-12-15 §9.3): when a module publishes "lift 3 is off" and
// it stays so for ten minutes, open a request; when it is on again, say so there.

// RequestRule is one such rule. Its JSON is how it is stored, proposed and sent to the panel.
type RequestRule struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// Topic is the bus topic it listens to ("telemetry.state_changed").
	Topic string `json:"topic"`
	// Only picks the events it is about ("kind is lift"); the others are passed by.
	Only []RuleCondition `json:"only"`
	// When is what opens a request ("state is off"), once it has held for Hold minutes.
	When []RuleCondition `json:"when"`
	Hold int             `json:"hold"`
	// Key names the thing an event is about ("lift:{{id}}"): one open request for each.
	Key string `json:"key"`

	CategoryID int64     `json:"categoryId"`
	UrgencyID  int64     `json:"urgencyId,omitempty"` // 0: the category's
	Title      string    `json:"title"`
	Text       string    `json:"text,omitempty"`
	Place      RulePlace `json:"place"`

	// Until is the recovery ("state is on"): UntilText is then added for everyone to read, and UntilEdge is taken when
	// the request stands on a step it leaves.
	Until     []RuleCondition `json:"until,omitempty"`
	UntilText string          `json:"untilText,omitempty"`
	UntilEdge string          `json:"untilEdge,omitempty"`

	UpdatedAt time.Time  `json:"-"`
	FiredAt   *time.Time `json:"-"` // when it last opened a request
	LastError string     `json:"-"` // why it last could not
}

// RuleCondition compares a field of the event ("state", "sensor.floor") with a value; the operations are those of
// process conditions.
type RuleCondition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

// RulePlace is where the request is: a fixed house, entrance or premise (ID), or the one whose id the event's field From
// holds. Without either, or when the event names none that exists, it is the whole community.
type RulePlace struct {
	Scope string `json:"scope"`
	ID    int64  `json:"id,omitempty"`
	From  string `json:"from,omitempty"`
	Text  string `json:"text,omitempty"` // a spot, may use {{fields}}
}

// RequestRuleState is a key whose condition holds, as a rule sees it.
type RequestRuleState struct {
	RuleID  int64
	Key     string
	Since   time.Time
	Opened  bool
	Hops    int
	Payload json.RawMessage
}

// Limits of rules.
const (
	MaxRequestRules    = 50
	maxRuleConditions  = 10
	maxRuleHold        = 7 * 24 * 60
	maxRuleKeys        = 1000 // things one rule watches at a time
	ruleActorPrefix    = "rule:"
	ruleDefaultKey     = "event"
	ruleTemplateMaxLen = 500
)

// The audit's actions and the proposal of rules.
const (
	ActRequestRuleSaved   = "requests.rule_saved"
	ActRequestRuleDeleted = "requests.rule_deleted"
	// ProposalRequestsRule asks to save a rule that works (an agent's proposal, spec §10).
	ProposalRequestsRule = "requests.rule"
)

var (
	ruleFieldRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,50}(\.[A-Za-z0-9_]{1,50}){0,4}$`)
	ruleTopicRe = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)+$`)
	ruleVarRe   = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)
	ruleKeyBad  = regexp.MustCompile(`[^A-Za-z0-9_.:-]+`)
)

func (x RequestRule) author() string { return ruleActorPrefix + strconv.FormatInt(x.ID, 10) }

// requestAutoActor is who the action log names for what a module or a rule did.
func requestAutoActor(code string) Actor {
	if strings.HasPrefix(code, ruleActorPrefix) {
		return ModuleActor(RequestsCode)
	}
	return ModuleActor(code)
}

// ruleEvent is an event's payload.
type ruleEvent map[string]any

func parseRuleEvent(raw json.RawMessage) (ruleEvent, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var e ruleEvent
	if err := d.Decode(&e); err != nil {
		return nil, err
	}
	return e, nil
}

// text is a field as text; ok is false when the event has none, or it is not a single value.
func (e ruleEvent) text(field string) (string, bool) {
	var v any = map[string]any(e)
	for _, k := range strings.Split(field, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return "", false
		}
		if v, ok = m[k]; !ok {
			return "", false
		}
	}
	switch v := v.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	}
	return "", false
}

func (e ruleEvent) hold(cs []RuleCondition) bool {
	for _, c := range cs {
		v, _ := e.text(c.Field)
		// The same comparison as a process's conditions, over one field.
		pc := ProcessCondition{Field: "f", Op: c.Op, Value: c.Value, Values: c.Values}
		if !pc.holds(Request{Fields: map[string]string{"f": v}}) {
			return false
		}
	}
	return true
}

// fill puts the event's values in place of {{fields}}; an absent one is "?".
func (e ruleEvent) fill(tpl string) string {
	return strings.TrimSpace(ruleVarRe.ReplaceAllStringFunc(tpl, func(m string) string {
		if v, ok := e.text(ruleVarRe.FindStringSubmatch(m)[1]); ok {
			return v
		}
		return "?"
	}))
}

func cutRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n-1])) + "…"
}

func (x RequestRule) keyOf(e ruleEvent) string {
	k := ruleKeyBad.ReplaceAllString(e.fill(x.Key), "_")
	if k == "" {
		return ruleDefaultKey
	}
	return k[:min(len(k), 100)]
}

// input is the request the rule opens for an event, with its place as the event names it.
func (x RequestRule) input(e ruleEvent) ModuleRequestInput {
	in := ModuleRequestInput{Category: x.CategoryID, Urgency: x.UrgencyID, Key: x.keyOf(e), Text: cutRunes(e.fill(x.Text), MaxRequestText),
		Title: cutRunes(strings.Join(strings.Fields(e.fill(x.Title)), " "), MaxRequestTitle)}
	in.Place.Text = cutRunes(e.fill(x.Place.Text), MaxRequestTitle)
	id := x.Place.ID
	if x.Place.From != "" {
		v, _ := e.text(x.Place.From)
		id, _ = strconv.ParseInt(v, 10, 64)
	}
	if id > 0 {
		switch x.Place.Scope {
		case RequestScopePremise:
			in.Place.Premise = id
		case RequestScopeEntrance:
			in.Place.Entrance = id
		case RequestScopeHouse:
			in.Place.House = id
		}
	}
	return in
}

// ---- setting up ----

// Rules returns the rules, for people with requests.manage.
func (s *RequestService) Rules(ctx context.Context) ([]RequestRule, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	return s.R.Requests.Rules(ctx, "")
}

// RulesAndTopics returns the rules and the topics the installed modules publish.
func (s *RequestService) RulesAndTopics(ctx context.Context) ([]RequestRule, []PublishedTopic, error) {
	rules, err := s.Rules(ctx)
	if err != nil || s.Topics == nil {
		return rules, []PublishedTopic{}, err
	}
	topics, err := s.Topics(ctx)
	return rules, topics, err
}

func checkRuleConditions(v validation, name string, cs []RuleCondition) {
	if len(cs) > maxRuleConditions {
		v.add(name, "too_many")
	}
	for i, c := range cs {
		at := name + "." + strconv.Itoa(i)
		if !ruleFieldRe.MatchString(c.Field) {
			v.add(at+".field", "invalid")
		}
		switch c.Op {
		case CondSet, CondUnset:
		case CondEq, CondNe, CondGt, CondLt:
			if strings.TrimSpace(c.Value) == "" {
				v.add(at+".value", "required")
			}
		case CondIn, CondNotIn:
			if len(c.Values) == 0 || len(c.Values) > 50 {
				v.add(at+".value", "required")
			}
		default:
			v.add(at+".op", "invalid")
		}
	}
}

func checkRuleTemplate(v validation, name, s string, longest int, required bool) {
	switch {
	case required && s == "":
		v.add(name, "required")
	case utf8.RuneCountInString(s) > longest:
		v.add(name, "too_long")
	}
	for _, m := range ruleVarRe.FindAllStringSubmatch(s, -1) {
		if !ruleFieldRe.MatchString(m[1]) {
			v.add(name, "invalid")
		}
	}
}

// CheckRule cleans a rule and says everything wrong with it.
func (s *RequestService) CheckRule(ctx context.Context, x RequestRule) (RequestRule, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return x, err
	}
	for _, p := range []*string{&x.Name, &x.Topic, &x.Key, &x.Title, &x.Text, &x.Place.Text, &x.UntilText} {
		*p = strings.TrimSpace(*p)
	}
	for _, p := range []*[]RuleCondition{&x.Only, &x.When, &x.Until} {
		if *p == nil {
			*p = []RuleCondition{}
		}
	}
	v := validation{}
	checkRuleTemplate(v, "name", x.Name, 60, true)
	switch {
	case x.Topic == "":
		v.add("topic", "required")
	case !ruleTopicRe.MatchString(x.Topic) || len(x.Topic) > 100:
		v.add("topic", "invalid")
	case strings.HasPrefix(x.Topic, RequestTopicPrefix):
		v.add("topic", "own") // requests opening requests
	}
	checkRuleConditions(v, "only", x.Only)
	checkRuleConditions(v, "when", x.When)
	checkRuleConditions(v, "until", x.Until)
	if x.Hold < 0 || x.Hold > maxRuleHold {
		v.add("hold", "invalid")
	}
	checkRuleTemplate(v, "key", x.Key, 100, false)
	checkRuleTemplate(v, "title", x.Title, ruleTemplateMaxLen, true)
	checkRuleTemplate(v, "text", x.Text, MaxRequestText, false)
	checkRuleTemplate(v, "placeText", x.Place.Text, ruleTemplateMaxLen, false)
	checkRuleTemplate(v, "untilText", x.UntilText, MaxRequestText, len(x.Until) > 0)
	if len(x.Until) == 0 {
		x.UntilText, x.UntilEdge = "", ""
	}
	if x.UrgencyID != 0 {
		if u, err := s.R.Requests.Urgency(ctx, x.UrgencyID); err != nil || u.Archived {
			v.add("urgencyId", "invalid")
		}
	}
	s.checkRulePlace(ctx, v, &x.Place)
	cat, err := s.R.Requests.Category(ctx, x.CategoryID)
	switch {
	case err != nil || cat.Archived:
		v.add("categoryId", "invalid")
	case x.UntilEdge != "":
		proc, err := s.process(ctx, cat.Process, 0)
		if err != nil {
			return x, err
		}
		i := slices.IndexFunc(proc.Edges, func(e ProcessEdge) bool { return e.ID == x.UntilEdge })
		if i < 0 || proc.Edges[i].Approvals != nil {
			v.add("untilEdge", "invalid")
		} else if e := proc.Edges[i]; !slices.Contains(e.Who, WhoModule) {
			v.add("untilEdge", "not_for_modules")
		} else if _, code := autoFill(e, x.UntilText); code != "" {
			v.add("untilEdge", code)
		}
	}
	return x, v.err()
}

func (s *RequestService) checkRulePlace(ctx context.Context, v validation, p *RulePlace) {
	if p.Scope == "" || p.Scope == RequestScopeCommunity {
		*p = RulePlace{Scope: RequestScopeCommunity, Text: p.Text}
		return
	}
	var err error
	switch {
	case p.From != "":
		p.ID = 0
		if !ruleFieldRe.MatchString(p.From) {
			v.add("placeFrom", "invalid")
		}
	case p.Scope == RequestScopePremise:
		_, err = s.R.Premises.Get(ctx, p.ID)
	case p.Scope == RequestScopeEntrance:
		_, err = s.R.Entrances.Get(ctx, p.ID)
	case p.Scope == RequestScopeHouse:
		_, err = s.R.Houses.Get(ctx, p.ID)
	}
	if err != nil {
		v.add("placeId", "invalid")
	}
	if !slices.Contains([]string{RequestScopePremise, RequestScopeEntrance, RequestScopeHouse}, p.Scope) {
		v.add("placeScope", "invalid")
	}
}

// SaveRule creates (ID 0) or changes a rule; the caller holds requests.manage. It acts on events from now on.
func (s *RequestService) SaveRule(ctx context.Context, x RequestRule, a Actor) (RequestRule, error) {
	x, err := s.CheckRule(ctx, x)
	if err != nil {
		return x, err
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		have, err := s.R.Requests.Rules(ctx, "")
		if err != nil {
			return err
		}
		if x.ID == 0 && len(have) >= MaxRequestRules {
			return &ValidationError{Fields: map[string]string{"name": "too_many"}}
		}
		x.UpdatedAt = s.Now()
		if err := s.R.Requests.SaveRule(ctx, &x); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestRuleSaved, 0, map[string]any{"rule": x.ID, "name": x.Name, "topic": x.Topic,
			"category": x.CategoryID, "enabled": x.Enabled})
	})
	return x, err
}

// DeleteRule deletes a rule; the requests it opened stay.
func (s *RequestService) DeleteRule(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Requests.DeleteRule(ctx, id); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestRuleDeleted, 0, map[string]any{"rule": id})
	})
}

// RuleTrial is what a rule would make of an event.
type RuleTrial struct {
	Only  bool `json:"only"`  // the event is one the rule is about
	When  bool `json:"when"`  // it opens a request (after hold)
	Until bool `json:"until"` // it is the recovery
	// Key, Title, Text and Place are the request it would open.
	Key   string             `json:"key"`
	Title string             `json:"title"`
	Text  string             `json:"text"`
	Place ModuleRequestPlace `json:"place"`
	// PlaceFound is false when the event names no place that exists: the request is then about the whole community.
	PlaceFound bool   `json:"placeFound"`
	UntilText  string `json:"untilText"`
}

// TryRule says what a rule, saved or not, would make of an event. Nothing is saved.
func (s *RequestService) TryRule(ctx context.Context, x RequestRule, payload json.RawMessage) (RuleTrial, error) {
	x, err := s.CheckRule(ctx, x)
	if err != nil {
		return RuleTrial{}, err
	}
	e, err := parseRuleEvent(payload)
	if err != nil {
		return RuleTrial{}, &ValidationError{Fields: map[string]string{"payload": "invalid"}}
	}
	in, found := s.rulePlaced(ctx, x, x.input(e))
	return RuleTrial{Only: e.hold(x.Only), When: e.hold(x.When), Until: len(x.Until) > 0 && e.hold(x.Until), Key: in.Key,
		Title: in.Title, Text: in.Text, Place: in.Place, PlaceFound: found, UntilText: e.fill(x.UntilText)}, nil
}

// rulePlaced falls back to the whole community when the place does not exist: a request in the wrong scope is better
// than a stopped lift nobody hears of.
func (s *RequestService) rulePlaced(ctx context.Context, x RequestRule, in ModuleRequestInput) (ModuleRequestInput, bool) {
	var err error
	switch p := in.Place; {
	case p.Premise != 0:
		_, err = s.R.Premises.Get(ctx, p.Premise)
	case p.Entrance != 0:
		_, err = s.R.Entrances.Get(ctx, p.Entrance)
	case p.House != 0:
		_, err = s.R.Houses.Get(ctx, p.House)
	default:
		return in, x.Place.Scope == RequestScopeCommunity
	}
	if err != nil {
		in.Place = ModuleRequestPlace{Text: in.Place.Text}
	}
	return in, err == nil
}

// ---- acting ----

// OnTopic lets the rules on a topic act on an event a module or the core published.
func (s *RequestService) OnTopic(ctx context.Context, topic string, payload json.RawMessage, hops int) error {
	if strings.HasPrefix(topic, RequestTopicPrefix) {
		return nil
	}
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return err
	}
	rules, err := s.R.Requests.Rules(ctx, topic)
	if err != nil || len(rules) == 0 {
		return err
	}
	e, err := parseRuleEvent(payload)
	if err != nil {
		return nil //nolint:nilerr // not an object: no rule can be about it
	}
	var errs []error
	for _, x := range rules {
		if e.hold(x.Only) {
			errs = append(errs, s.ruleSees(ctx, x, e, payload, hops))
		}
	}
	return errors.Join(errs...)
}

// ruleSees takes one event into account.
func (s *RequestService) ruleSees(ctx context.Context, x RequestRule, e ruleEvent, payload json.RawMessage, hops int) error {
	key := x.keyOf(e)
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		st, err := s.R.Requests.RuleState(ctx, x.ID, key)
		seen := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		switch {
		case len(x.Until) > 0 && e.hold(x.Until):
			if !seen {
				return nil
			}
			if err := s.R.Requests.DropRuleState(ctx, x.ID, key); err != nil || !st.Opened {
				return err
			}
			return s.ruleRecovers(ctx, x, e, key, hops)
		case !e.hold(x.When):
			// Neither the trouble nor the recovery ("unknown"): what only waited is off, what was opened waits for the
			// recovery the rule names.
			if seen && (!st.Opened || len(x.Until) == 0) {
				return s.R.Requests.DropRuleState(ctx, x.ID, key)
			}
			return nil
		case seen:
			return nil
		}
		if n, err := s.R.Requests.CountRuleStates(ctx, x.ID); err != nil {
			return err
		} else if n >= maxRuleKeys {
			return s.R.Requests.RuleRan(ctx, x.ID, s.Now(), "too_many_keys")
		}
		st = RequestRuleState{RuleID: x.ID, Key: key, Since: s.Now(), Hops: hops, Payload: payload}
		if x.Hold > 0 {
			return s.R.Requests.SetRuleState(ctx, st)
		}
		return s.ruleOpens(ctx, x, st)
	})
}

// ruleOpens opens the request of a state and marks it, whether that worked or not: a broken rule says so once.
func (s *RequestService) ruleOpens(ctx context.Context, x RequestRule, st RequestRuleState) error {
	st.Opened = true
	if err := s.R.Requests.SetRuleState(ctx, st); err != nil {
		return err
	}
	e, err := parseRuleEvent(st.Payload)
	if err != nil {
		return err
	}
	in, _ := s.rulePlaced(ctx, x, x.input(e))
	problem := ""
	if _, _, err := s.FileFromModule(withActing(ctx, actingModule{code: x.author(), hops: st.Hops}), x.author(), in); err != nil {
		var v *ValidationError
		switch {
		case errors.As(err, &v):
			for f := range v.Fields {
				problem = f
			}
		case errors.Is(err, ErrRateLimited):
			problem = "rate_limited"
		default:
			return err
		}
	}
	return s.R.Requests.RuleRan(ctx, x.ID, s.Now(), problem)
}

// ruleRecovers says in the open request that the trouble is over, and closes it when the rule and the process let it.
func (s *RequestService) ruleRecovers(ctx context.Context, x RequestRule, e ruleEvent, key string, hops int) error {
	r, err := s.R.Requests.OpenByModuleKey(ctx, x.author(), key)
	if errors.Is(err, ErrNotFound) {
		return nil // people closed it already
	}
	if err != nil {
		return err
	}
	ctx = withActing(ctx, actingModule{code: x.author(), hops: hops})
	text := cutRunes(e.fill(x.UntilText), MaxRequestText)
	// Only its own request is moved: one it was merged into is about more than this.
	if edge, ok := autoEdge(s.procOf(ctx, r), r.State, x.UntilEdge); ok && r.AuthorModule == x.author() && edge.Holds(r) &&
		slices.Contains(edge.Who, WhoModule) {
		if _, code := autoFill(edge, text); code == "" {
			_, asks := textField(edge)
			if !asks {
				if _, err := s.CommentFromModule(ctx, x.author(), r.ID, text, true); err != nil {
					return err
				}
				text = ""
			}
			_, err := s.MoveFromModule(ctx, x.author(), r.ID, x.UntilEdge, text)
			return err
		}
	}
	_, err = s.CommentFromModule(ctx, x.author(), r.ID, text, true)
	return err
}

// RunRules opens the requests whose condition has held long enough and returns how many; nothing while the module is off.
func (s *RequestService) RunRules(ctx context.Context) (int, error) {
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return 0, err
	}
	waiting, err := s.R.Requests.WaitingRuleStates(ctx)
	if err != nil || len(waiting) == 0 {
		return 0, err
	}
	rules, err := s.R.Requests.Rules(ctx, "")
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, st := range waiting {
		i := slices.IndexFunc(rules, func(x RequestRule) bool { return x.ID == st.RuleID && x.Enabled })
		if i < 0 || s.Now().Before(st.Since.Add(time.Duration(rules[i].Hold)*time.Minute)) {
			continue
		}
		err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			// An event may have ended it since the list was read.
			now, err := s.R.Requests.RuleState(ctx, st.RuleID, st.Key)
			if errors.Is(err, ErrNotFound) || err == nil && (now.Opened || !now.Since.Equal(st.Since)) {
				return nil
			}
			if err != nil {
				return err
			}
			n++
			return s.ruleOpens(ctx, rules[i], now)
		})
		errs = append(errs, err)
	}
	return n, errors.Join(errs...)
}
