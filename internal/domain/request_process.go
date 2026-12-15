package domain

import (
	"fmt"
	"strings"
)

// A request's process is a graph (spec §6): states are nodes, transitions are edges. This is the format the visual
// flow editor (#6) will reuse. Stage 1 ships one fixed process, Basic; stage 2 stores processes, versions them and
// edits them on a canvas.

// Node kinds.
const (
	NodeStart  = "start"
	NodeNormal = "normal"
	NodeFinal  = "final"
)

// Edge field types (stage 1: the ones Basic needs).
const (
	PFieldAssignee = "assignee"
	PFieldText     = "textarea"
	PFieldFiles    = "files"
)

// Who may take an edge.
const (
	WhoAuthor   = "author"
	WhoAssignee = "assignee"
	WhoModule   = "module"
	whoPerm     = "permission:"
	whoRole     = "role:"
)

// ProcessNode is a state.
type ProcessNode struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"`
	// Name is the team's name and PublicName what the resident reads, per language; an empty PublicName is Name.
	Name       map[string]string `json:"name"`
	PublicName map[string]string `json:"public_name,omitempty"`
	X          float64           `json:"x"`
	Y          float64           `json:"y"`
}

// ProcessField is a value an edge asks for.
type ProcessField struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Required bool   `json:"required,omitempty"`
	// Public: the value lands in the resident's part of the timeline; otherwise in the team's.
	Public bool              `json:"public,omitempty"`
	Label  map[string]string `json:"label,omitempty"`
}

// ProcessEdge is a transition. From "*" is any node that is not final.
type ProcessEdge struct {
	ID      string            `json:"id"`
	From    string            `json:"from"`
	To      string            `json:"to"`
	Who     []string          `json:"who"`
	Require []ProcessField    `json:"require,omitempty"`
	Label   map[string]string `json:"label"`
}

// Process is a request process.
type Process struct {
	ID      string        `json:"id"`
	Version int           `json:"version"`
	Nodes   []ProcessNode `json:"nodes"`
	Edges   []ProcessEdge `json:"edges"`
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

// Validate checks the graph (spec §6.3) and names the first problem it finds.
func (p Process) Validate() error {
	if len(p.Nodes) > 30 || len(p.Edges) > 80 {
		return fmt.Errorf("process: too big")
	}
	ids := map[string]bool{}
	starts, finals := 0, 0
	for _, n := range p.Nodes {
		if n.ID == "" || n.ID == "*" || ids[n.ID] {
			return fmt.Errorf("process: node %q: bad or repeated id", n.ID)
		}
		ids[n.ID] = true
		switch n.Kind {
		case NodeStart:
			starts++
		case NodeFinal:
			finals++
		case "", NodeNormal:
		default:
			return fmt.Errorf("process: node %q: unknown kind %q", n.ID, n.Kind)
		}
	}
	if starts != 1 || finals == 0 {
		return fmt.Errorf("process: needs one start node and at least one final node")
	}
	edges := map[string]bool{}
	for _, e := range p.Edges {
		if e.ID == "" || edges[e.ID] {
			return fmt.Errorf("process: edge %q: bad or repeated id", e.ID)
		}
		edges[e.ID] = true
		if (e.From != "*" && !ids[e.From]) || !ids[e.To] {
			return fmt.Errorf("process: edge %q: unknown node", e.ID)
		}
		if len(e.Who) == 0 {
			return fmt.Errorf("process: edge %q: nobody can take it", e.ID)
		}
		for _, w := range e.Who {
			if w != WhoAuthor && w != WhoAssignee && w != WhoModule && !strings.HasPrefix(w, whoPerm) && !strings.HasPrefix(w, whoRole) {
				return fmt.Errorf("process: edge %q: unknown who %q", e.ID, w)
			}
		}
		for _, f := range e.Require {
			if f.Key == "" || (f.Type != PFieldAssignee && f.Type != PFieldText && f.Type != PFieldFiles) {
				return fmt.Errorf("process: edge %q: bad field %q", e.ID, f.Key)
			}
		}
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
			return fmt.Errorf("process: node %q can't reach a final node", n.ID)
		}
	}
	return nil
}

func names(uk, en string) map[string]string { return map[string]string{"uk": uk, "en": en} }

// BasicProcess is the process every category starts with (spec §6.1, owner's corrections of 2026-12-15): the
// dispatcher accepts and assigns, the assignee works, the dispatcher closes with an outcome the resident gets.
var BasicProcess = Process{
	ID: "basic", Version: 1,
	Nodes: []ProcessNode{
		{ID: "new", Kind: NodeStart, Name: names("Нове", "New"), PublicName: names("Отримано", "Received"), X: 0, Y: 0},
		{ID: "accepted", Name: names("Прийняте", "Accepted"), PublicName: names("Прийнято в роботу", "Accepted"), X: 240, Y: 0},
		{ID: "in_work", Name: names("В роботі", "In progress"), X: 480, Y: 0},
		{ID: "done", Name: names("Виконане", "Done"), PublicName: names("Роботи виконано", "Work done"), X: 720, Y: 0},
		{ID: "closed", Kind: NodeFinal, Name: names("Закрите", "Closed"), X: 960, Y: 0},
		{ID: "rejected", Kind: NodeFinal, Name: names("Відхилене", "Rejected"), X: 480, Y: 200},
		{ID: "cancelled", Kind: NodeFinal, Name: names("Скасоване", "Cancelled"), PublicName: names("Скасовано вами", "Cancelled by you"), X: 0, Y: 200},
	},
	Edges: []ProcessEdge{
		{ID: "accept", From: "new", To: "accepted", Who: []string{whoPerm + string(PermRequestsDispatch)},
			Label:   names("Прийняти", "Accept"),
			Require: []ProcessField{{Key: "assignee", Type: PFieldAssignee, Required: true, Label: names("Виконавець", "Assignee")}}},
		{ID: "start", From: "accepted", To: "in_work", Who: []string{WhoAssignee, whoPerm + string(PermRequestsDispatch)},
			Label: names("Почати роботу", "Start work")},
		{ID: "finish", From: "in_work", To: "done", Who: []string{WhoAssignee, whoPerm + string(PermRequestsDispatch)},
			Label: names("Виконано", "Mark done"),
			Require: []ProcessField{{Key: "note", Type: PFieldText, Public: true, Label: names("Що зроблено", "What was done")},
				{Key: "photos", Type: PFieldFiles, Public: true, Label: names("Фото після", "Photos after")}}},
		{ID: "close", From: "done", To: "closed", Who: []string{whoPerm + string(PermRequestsDispatch)},
			Label:   names("Закрити", "Close"),
			Require: []ProcessField{{Key: "outcome", Type: PFieldText, Required: true, Public: true, Label: names("Підсумок для мешканця", "Outcome for the resident")}}},
		{ID: "reject", From: "*", To: "rejected", Who: []string{whoPerm + string(PermRequestsDispatch)},
			Label:   names("Відхилити", "Reject"),
			Require: []ProcessField{{Key: "reason", Type: PFieldText, Required: true, Public: true, Label: names("Причина", "Reason")}}},
		{ID: "cancel", From: "new", To: "cancelled", Who: []string{WhoAuthor}, Label: names("Скасувати звернення", "Cancel the request"),
			Require: []ProcessField{{Key: "reason", Type: PFieldText, Public: true, Label: names("Чому", "Why")}}},
	},
}

// processByKey returns a process by its key. Stage 1 has only Basic.
func processByKey(key string) (Process, bool) {
	if key == "" || key == BasicProcess.ID {
		return BasicProcess, true
	}
	return Process{}, false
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
