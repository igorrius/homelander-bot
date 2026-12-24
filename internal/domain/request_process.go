package domain

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A request's process is a graph (spec §6): states are nodes, transitions are edges. This is the format the visual
// flow editor (#6) will reuse. Basic is built in; a community edits it and adds its own processes on a canvas, as a
// draft that is published as numbered versions (request_processes.go).

// Node kinds.
const (
	NodeStart  = "start"
	NodeNormal = "normal"
	NodeFinal  = "final"
)

// Edge field types (spec §6.2): what a step asks for.
const (
	PFieldAssignee = "assignee" // who works it; sets the request's assignees
	PFieldText     = "text"     // one line, in the timeline
	PFieldTextarea = "textarea" // several lines, in the timeline
	PFieldFiles    = "files"    // photos and documents, in the timeline
	PFieldNumber   = "number"   // kept on the request for conditions
	PFieldSelect   = "select"   // one of Options, kept on the request
	PFieldCheckbox = "checkbox" // yes or no, kept on the request
	PFieldDate     = "date"     // a day (YYYY-MM-DD), kept on the request
	PFieldUrgency  = "urgency"  // sets the request's urgency
)

// ProcessFieldTypes lists the field types an edge may ask for.
var ProcessFieldTypes = []string{PFieldAssignee, PFieldText, PFieldTextarea, PFieldFiles, PFieldNumber, PFieldSelect,
	PFieldCheckbox, PFieldDate, PFieldUrgency}

// valueField: the field's value is kept on the request (Request.Fields) and conditions may read it.
func valueField(t string) bool {
	return t == PFieldNumber || t == PFieldSelect || t == PFieldCheckbox || t == PFieldDate
}

// Condition operators (spec §6.2 condition: a small fixed set, no code).
const (
	CondEq    = "eq"
	CondNe    = "ne"
	CondIn    = "in"
	CondNotIn = "not_in"
	CondGt    = "gt"
	CondLt    = "lt"
	CondSet   = "set"
	CondUnset = "unset"
)

// ProcessConditionOps lists the condition operators.
var ProcessConditionOps = []string{CondEq, CondNe, CondIn, CondNotIn, CondGt, CondLt, CondSet, CondUnset}

// Fields a condition may read besides the ones steps set.
const (
	CondFieldUrgency  = "urgency"  // the urgency's id
	CondFieldCategory = "category" // the category's id
)

// Who may take an edge.
const (
	WhoAuthor   = "author"
	WhoAssignee = "assignee"
	WhoModule   = "module"
	whoPerm     = "permission:"
	whoRole     = "role:"
)

// Limits of a process (spec §6.3).
const (
	MaxProcessNodes   = 30
	MaxProcessEdges   = 80
	MaxProcessFields  = 10
	MaxProcessOptions = 20
	MaxProcessName    = 60
	MaxProcessApprove = 10
	// MaxProcesses is how many processes a community keeps.
	MaxProcesses = 30
)

// ProcessNode is a state.
type ProcessNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"`
	// Name is the team's name and PublicName what the resident reads, per language; an empty PublicName is Name.
	Name       map[string]string `json:"name"`
	PublicName map[string]string `json:"public_name,omitempty"`
	// ManualSkip lets a dispatcher move a request past the node's approvals by hand (spec §6.2a); off, a manual move
	// can't take a request where its approval would.
	ManualSkip bool `json:"manual_skip,omitempty"`
	// Project marks the step a request stands on while a project leads it (#459): moving a request into a project
	// puts it here. At most one per process, never the start or a final step; a process without one keeps the
	// request where it is.
	Project bool `json:"project,omitempty"`
	// PausesDeadline stops the clock of a deadline from filing to closing while the request stands here ("waiting for
	// parts"); a limit on the step itself still runs.
	PausesDeadline bool    `json:"pauses_deadline,omitempty"`
	X              float64 `json:"x,omitempty"`
	Y              float64 `json:"y,omitempty"`
}

// ProcessOption is a choice of a select field.
type ProcessOption struct {
	Value string            `json:"value"`
	Label map[string]string `json:"label"`
}

// ProcessField is a value an edge asks for.
type ProcessField struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	// Public: the value lands in the resident's part of the timeline; otherwise in the team's.
	Public  bool              `json:"public,omitempty"`
	Label   map[string]string `json:"label,omitempty"`
	Options []ProcessOption   `json:"options,omitempty"`
}

// ProcessCondition is one test an edge needs to be offered: a field set on an earlier step, the urgency or the
// category, against a value (or values, for in and not_in).
type ProcessCondition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Value  string   `json:"value,omitempty"`
	Values []string `json:"values,omitempty"`
}

// ProcessApprovals turns an edge into a vote: the request waits on the edge's source until Count distinct people
// named by Who approve; then it takes the edge. One rejection sends it to RejectTo, or back where it came from.
type ProcessApprovals struct {
	Who   []string `json:"who"`
	Count int      `json:"count"`
	// AllowRequester lets the person who sent the request for approval vote too; off by default (spec §12).
	AllowRequester bool   `json:"allow_requester,omitempty"`
	RejectTo       string `json:"reject_to,omitempty"`
}

// ProcessEdge is a transition. From "*" is any node that is not final.
type ProcessEdge struct {
	ID      string             `json:"id"`
	From    string             `json:"from"`
	To      string             `json:"to"`
	Who     []string           `json:"who,omitempty"`
	Require []ProcessField     `json:"require,omitempty"`
	Label   map[string]string  `json:"label"`
	When    []ProcessCondition `json:"when,omitempty"`
	// Approvals, when set, makes the edge a vote; Who and Require are then empty.
	Approvals *ProcessApprovals `json:"approvals,omitempty"`
}

// Process is a request process: one published version of it, or its draft.
type Process struct {
	ID      string            `json:"id,omitempty"`
	Version int               `json:"version,omitempty"`
	Name    map[string]string `json:"name,omitempty"`
	Nodes   []ProcessNode     `json:"nodes"`
	Edges   []ProcessEdge     `json:"edges"`
}

// Node returns a node by id.
func (p Process) Node(id string) (ProcessNode, bool) {
	for _, n := range p.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return ProcessNode{}, false
}

// Edge returns an edge by id.
func (p Process) Edge(id string) (ProcessEdge, bool) {
	for _, e := range p.Edges {
		if e.ID == id {
			return e, true
		}
	}
	return ProcessEdge{}, false
}

// Start is the start node's id.
func (p Process) Start() string {
	for _, n := range p.Nodes {
		if n.Kind == NodeStart {
			return n.ID
		}
	}
	return ""
}

// ProjectNode is the step requests stand on while a project leads them; false when the process has none.
func (p Process) ProjectNode() (ProcessNode, bool) {
	for _, n := range p.Nodes {
		if n.Project {
			return n, true
		}
	}
	return ProcessNode{}, false
}

// Final reports whether a node ends the request.
func (p Process) Final(id string) bool {
	n, ok := p.Node(id)
	return ok && n.Kind == NodeFinal
}

// Leaving returns the edges that leave a node, in the process's order.
func (p Process) Leaving(id string) []ProcessEdge {
	out := []ProcessEdge{}
	for _, e := range p.Edges {
		if e.From == id || (e.From == "*" && !p.Final(id) && e.To != id) {
			out = append(out, e)
		}
	}
	return out
}

// Holds reports whether the edge's conditions hold for a request.
func (e ProcessEdge) Holds(r Request) bool {
	for _, c := range e.When {
		if !c.holds(r) {
			return false
		}
	}
	return true
}

func (c ProcessCondition) holds(r Request) bool {
	var v string
	switch c.Field {
	case CondFieldUrgency:
		v = strconv.FormatInt(r.UrgencyID, 10)
	case CondFieldCategory:
		v = strconv.FormatInt(r.CategoryID, 10)
	default:
		v = r.Fields[c.Field]
	}
	switch c.Op {
	case CondSet:
		return v != "" && v != "false"
	case CondUnset:
		return v == "" || v == "false"
	case CondEq:
		return v == c.Value
	case CondNe:
		return v != c.Value
	case CondIn:
		return slices.Contains(c.Values, v)
	case CondNotIn:
		return !slices.Contains(c.Values, v)
	case CondGt, CondLt:
		a, err1 := strconv.ParseFloat(v, 64)
		b, err2 := strconv.ParseFloat(c.Value, 64)
		if err1 != nil || err2 != nil { // dates compare as text: YYYY-MM-DD sorts as it reads
			if v == "" {
				return false
			}
			if c.Op == CondGt {
				return v > c.Value
			}
			return v < c.Value
		}
		if c.Op == CondGt {
			return a > b
		}
		return a < b
	}
	return false
}

// ProcessProblem is one thing wrong with a graph; Node or Edge names where, so the canvas and the agent can point.
type ProcessProblem struct {
	Node  string `json:"node,omitempty"`
	Edge  string `json:"edge,omitempty"`
	Field string `json:"field,omitempty"`
	Code  string `json:"code"`
}

func (p ProcessProblem) String() string {
	where := "process"
	switch {
	case p.Edge != "" && p.Field != "":
		where = "edge " + strconv.Quote(p.Edge) + " field " + strconv.Quote(p.Field)
	case p.Edge != "":
		where = "edge " + strconv.Quote(p.Edge)
	case p.Node != "":
		where = "node " + strconv.Quote(p.Node)
	}
	return where + ": " + p.Code
}

// ProcessError is a graph that can't be published: every problem found.
type ProcessError struct{ Problems []ProcessProblem }

func (e *ProcessError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, p := range e.Problems {
		parts = append(parts, p.String())
	}
	return "process: " + strings.Join(parts, "; ")
}

// ProcessRefs says what a graph may name: roles by key and permissions; nil checks nothing.
type ProcessRefs struct {
	Role func(key string) bool
}

var processIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

func hasName(m map[string]string) bool {
	for _, v := range m {
		if strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

func longName(m map[string]string) bool {
	for _, v := range m {
		if utf8.RuneCountInString(v) > MaxProcessName {
			return true
		}
	}
	return false
}

// checkWho checks a who list; risky permissions can't be named (a process can't make a risky right useful).
func checkWho(who []string, refs ProcessRefs, add func(code string)) {
	for _, w := range who {
		switch {
		case w == WhoAuthor || w == WhoAssignee || w == WhoModule:
		case strings.HasPrefix(w, whoPerm):
			p := Permission(strings.TrimPrefix(w, whoPerm))
			if !KnownPermission(p) {
				add("unknown_permission")
			} else if riskyPermission(p) {
				add("risky_permission")
			}
		case strings.HasPrefix(w, whoRole):
			if refs.Role != nil && !refs.Role(strings.TrimPrefix(w, whoRole)) {
				add("unknown_role")
			}
		default:
			add("unknown_who")
		}
	}
}

func riskyPermission(p Permission) bool {
	for _, d := range PermissionCatalog {
		if d.Key == p {
			return d.Risk
		}
	}
	return false
}

// Problems checks the graph (spec §6.3) and returns everything wrong with it; none means it can be published.
func (p Process) Problems(refs ProcessRefs) []ProcessProblem {
	var out []ProcessProblem
	addNode := func(id, code string) { out = append(out, ProcessProblem{Node: id, Code: code}) }
	addEdge := func(id, field, code string) { out = append(out, ProcessProblem{Edge: id, Field: field, Code: code}) }
	if len(p.Nodes) > MaxProcessNodes {
		out = append(out, ProcessProblem{Code: "too_many_nodes"})
	}
	if len(p.Edges) > MaxProcessEdges {
		out = append(out, ProcessProblem{Code: "too_many_edges"})
	}
	if longName(p.Name) {
		out = append(out, ProcessProblem{Code: "name_too_long"})
	}
	ids := map[string]bool{}
	starts, finals, projects := 0, 0, 0
	for _, n := range p.Nodes {
		if !processIDRe.MatchString(n.ID) || ids[n.ID] {
			addNode(n.ID, "bad_id")
			continue
		}
		ids[n.ID] = true
		switch n.Kind {
		case NodeStart:
			starts++
		case NodeFinal:
			finals++
		case "", NodeNormal:
		default:
			addNode(n.ID, "unknown_kind")
		}
		if n.Project {
			projects++
			if projects > 1 {
				addNode(n.ID, "many_project_steps")
			}
			if n.Kind == NodeStart || n.Kind == NodeFinal {
				addNode(n.ID, "project_step_kind")
			}
		}
		if !hasName(n.Name) {
			addNode(n.ID, "no_name")
		}
		if longName(n.Name) || longName(n.PublicName) {
			addNode(n.ID, "name_too_long")
		}
	}
	if starts != 1 {
		out = append(out, ProcessProblem{Code: "one_start"})
	}
	if finals == 0 {
		out = append(out, ProcessProblem{Code: "no_final"})
	}
	// The keys steps set, for conditions: a condition reads a value field set somewhere in the process.
	valueKeys := map[string]bool{}
	for _, e := range p.Edges {
		for _, f := range e.Require {
			if valueField(f.Type) {
				valueKeys[f.Key] = true
			}
		}
	}
	edges := map[string]bool{}
	for _, e := range p.Edges {
		if !processIDRe.MatchString(e.ID) || edges[e.ID] {
			addEdge(e.ID, "", "bad_id")
			continue
		}
		edges[e.ID] = true
		if (e.From != "*" && !ids[e.From]) || !ids[e.To] {
			addEdge(e.ID, "", "unknown_node")
		}
		if e.From == e.To {
			addEdge(e.ID, "", "loop")
		}
		if !hasName(e.Label) {
			addEdge(e.ID, "", "no_label")
		}
		if longName(e.Label) {
			addEdge(e.ID, "", "label_too_long")
		}
		if a := e.Approvals; a != nil {
			if len(e.Who) > 0 || len(e.Require) > 0 {
				addEdge(e.ID, "", "approvals_alone")
			}
			if len(a.Who) == 0 {
				addEdge(e.ID, "", "no_approvers")
			}
			if a.Count < 1 || a.Count > MaxProcessApprove {
				addEdge(e.ID, "", "bad_count")
			}
			if a.RejectTo != "" && !ids[a.RejectTo] {
				addEdge(e.ID, "", "unknown_node")
			}
			if e.From == "*" {
				addEdge(e.ID, "", "approvals_from_any")
			}
			for _, w := range a.Who {
				if w == WhoModule || w == WhoAuthor {
					addEdge(e.ID, "", "bad_approver")
				}
			}
			checkWho(a.Who, refs, func(code string) { addEdge(e.ID, "", code) })
		} else if len(e.Who) == 0 {
			addEdge(e.ID, "", "nobody")
		}
		checkWho(e.Who, refs, func(code string) { addEdge(e.ID, "", code) })
		if len(e.Require) > MaxProcessFields {
			addEdge(e.ID, "", "too_many_fields")
		}
		keys := map[string]bool{}
		for _, f := range e.Require {
			if !processIDRe.MatchString(f.Key) || keys[f.Key] {
				addEdge(e.ID, f.Key, "bad_key")
				continue
			}
			keys[f.Key] = true
			if !slices.Contains(ProcessFieldTypes, f.Type) {
				addEdge(e.ID, f.Key, "bad_type")
				continue
			}
			if longName(f.Label) {
				addEdge(e.ID, f.Key, "label_too_long")
			}
			if f.Type == PFieldSelect {
				if len(f.Options) == 0 || len(f.Options) > MaxProcessOptions {
					addEdge(e.ID, f.Key, "bad_options")
				}
				seen := map[string]bool{}
				for _, o := range f.Options {
					if strings.TrimSpace(o.Value) == "" || seen[o.Value] || !hasName(o.Label) || longName(o.Label) {
						addEdge(e.ID, f.Key, "bad_options")
						break
					}
					seen[o.Value] = true
				}
			}
		}
		for _, c := range e.When {
			if c.Field != CondFieldUrgency && c.Field != CondFieldCategory && !valueKeys[c.Field] {
				addEdge(e.ID, c.Field, "unknown_condition_field")
			}
			switch c.Op {
			case CondSet, CondUnset:
			case CondIn, CondNotIn:
				if len(c.Values) == 0 {
					addEdge(e.ID, c.Field, "no_value")
				}
			case CondEq, CondNe, CondGt, CondLt:
				if c.Value == "" {
					addEdge(e.ID, c.Field, "no_value")
				}
			default:
				addEdge(e.ID, c.Field, "unknown_op")
			}
		}
	}
	if len(out) > 0 {
		return out // reachability means little on a broken graph
	}
	// Every node must reach a final one.
	reach := map[string]bool{}
	for _, n := range p.Nodes {
		if n.Kind == NodeFinal {
			reach[n.ID] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, n := range p.Nodes {
			if reach[n.ID] {
				continue
			}
			for _, e := range p.Leaving(n.ID) {
				if reach[e.To] {
					reach[n.ID], changed = true, true
					break
				}
			}
		}
	}
	for _, n := range p.Nodes {
		if !reach[n.ID] {
			addNode(n.ID, "no_way_out")
		}
	}
	return out
}

// Validate checks the graph without the community's roles; nil when it can be published.
func (p Process) Validate() error { return p.validate(ProcessRefs{}) }

func (p Process) validate(refs ProcessRefs) error {
	if ps := p.Problems(refs); len(ps) > 0 {
		return &ProcessError{Problems: ps}
	}
	return nil
}

func names(uk, en string) map[string]string { return map[string]string{"uk": uk, "en": en} }

// BasicProcess is the process every category starts with (spec §6.1, owner's corrections of 2026-12-15): the
// dispatcher accepts and assigns, the assignee works, the dispatcher closes with an outcome the resident gets.
var BasicProcess = Process{
	ID: "basic", Version: 1, Name: names("Базовий", "Basic"),
	Nodes: []ProcessNode{
		{ID: "new", Kind: NodeStart, Name: names("Нове", "New"), PublicName: names("Отримано", "Received"), X: 0, Y: 0},
		{ID: "accepted", Name: names("Прийняте", "Accepted"), PublicName: names("Прийнято в роботу", "Accepted"), X: 300, Y: 0},
		{ID: "in_work", Name: names("В роботі", "In progress"), X: 600, Y: 0},
		{ID: "in_project", Name: names("У проєкті", "In a project"), PublicName: names("У межах проєкту", "Part of a project"), Project: true, X: 600, Y: -220},
		{ID: "done", Name: names("Виконане", "Done"), PublicName: names("Роботи виконано", "Work done"), X: 900, Y: 0},
		{ID: "closed", Kind: NodeFinal, Name: names("Закрите", "Closed"), X: 1200, Y: 0},
		{ID: "rejected", Kind: NodeFinal, Name: names("Відхилене", "Rejected"), X: 600, Y: 220},
		{ID: "cancelled", Kind: NodeFinal, Name: names("Скасоване", "Cancelled"), PublicName: names("Скасовано вами", "Cancelled by you"), X: 0, Y: 220},
	},
	Edges: []ProcessEdge{
		{ID: "accept", From: "new", To: "accepted", Who: []string{whoPerm + string(PermRequestsDispatch)},
			Label:   names("Прийняти", "Accept"),
			Require: []ProcessField{{Key: "assignee", Type: PFieldAssignee, Required: true, Label: names("Виконавець", "Assignee")}}},
		{ID: "start", From: "accepted", To: "in_work", Who: []string{WhoAssignee, whoPerm + string(PermRequestsDispatch)},
			Label: names("Почати роботу", "Start work")},
		{ID: "finish", From: "in_work", To: "done", Who: []string{WhoAssignee, whoPerm + string(PermRequestsDispatch)},
			Label: names("Виконано", "Mark done"),
			Require: []ProcessField{{Key: "note", Type: PFieldTextarea, Public: true, Label: names("Що зроблено", "What was done")},
				{Key: "photos", Type: PFieldFiles, Public: true, Label: names("Фото після", "Photos after")}}},
		{ID: "close", From: "done", To: "closed", Who: []string{whoPerm + string(PermRequestsDispatch)},
			Label:   names("Закрити", "Close"),
			Require: []ProcessField{{Key: "outcome", Type: PFieldTextarea, Required: true, Public: true, Label: names("Підсумок для мешканця", "Outcome for the resident")}}},
		{ID: "reject", From: "*", To: "rejected", Who: []string{whoPerm + string(PermRequestsDispatch)},
			Label:   names("Відхилити", "Reject"),
			Require: []ProcessField{{Key: "reason", Type: PFieldTextarea, Required: true, Public: true, Label: names("Причина", "Reason")}}},
		{ID: "cancel", From: "new", To: "cancelled", Who: []string{WhoAuthor}, Label: names("Скасувати звернення", "Cancel the request"),
			Require: []ProcessField{{Key: "reason", Type: PFieldTextarea, Public: true, Label: names("Чому", "Why")}}},
	},
}

// nodeName is a node's name in a language, falling back to Ukrainian, then English, then its id.
func nodeName(n ProcessNode, public bool, loc string) string {
	m := n.Name
	if public && len(n.PublicName) > 0 {
		m = n.PublicName
	}
	for _, l := range []string{loc, "uk", "en"} {
		if v := m[l]; v != "" {
			return v
		}
	}
	return n.ID
}
