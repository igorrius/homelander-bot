package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// The map of links: which installed module depends on which. Nothing is kept for it: it is read from the manifests,
// the data space and the rules that open requests, so it cannot disagree with them.

// The kinds of links on the map.
const (
	MapEvent = "event" // From publishes On (a topic), To listens to it
	MapData  = "data"  // From writes On (a key or prefix.*), To reads it
	MapCall  = "call"  // From calls On (a method), To answers: here From depends on To
)

// What is wrong with a link.
const (
	MapMissing = "missing" // nobody publishes, writes or answers On
	MapOff     = "off"     // who should is turned off or paused
)

// MapCore stands for the system itself at the end of a link.
const MapCore = "core"

// MapRulePrefix starts the id of a rule that opens requests ("rule:3").
const MapRulePrefix = "rule:"

// ModuleMap is the installed modules, the rules that open requests, and the links between them.
type ModuleMap struct {
	Modules []ModuleMapModule
	Rules   []ModuleMapRule
	Links   []ModuleMapLink
}

// ModuleMapModule is a module on the map, with what it reaches outside the system.
type ModuleMapModule struct {
	Code    string
	Name    map[string]string
	Version string
	// State is "on", "off" or "paused".
	State  string
	Shadow bool
	// HTTP are the hosts it may call; Webhooks the names of those outside systems call it by.
	HTTP     []string
	Webhooks []string
}

// ModuleMapRule is a rule that opens requests from a module's event. Only rules that work are on the map.
type ModuleMapRule struct {
	ID   string // MapRulePrefix + the rule's id
	Name string
}

// ModuleMapLink says how two ends are linked. From and To are a module's code, a rule's id or MapCore; the end that
// is not there is the code it should have been, when On names one.
type ModuleMapLink struct {
	Kind    string `json:"kind" jsonschema:"event (from publishes the topic, to listens), data (from writes the key, to reads it) or call (from calls the method, to answers)"`
	From    string `json:"from" jsonschema:"a module's code, a rule's id, or core for the system itself"`
	To      string `json:"to" jsonschema:"a module's code or a rule's id"`
	On      string `json:"on" jsonschema:"the topic, the data key or the method"`
	Problem string `json:"problem,omitempty" jsonschema:"missing: nobody publishes, writes or answers it; off: the module that should is turned off or paused"`
}

// Needs returns the end the link depends on, and the end that depends on it.
func (l ModuleMapLink) Needs() (needed, by string) {
	if l.Kind == MapCall {
		return l.To, l.From
	}
	return l.From, l.To
}

// coreTopicPrefixes start the topics the core itself publishes (OnCoreEvent).
var coreTopicPrefixes = []string{"user.", "questionnaire.", VehicleTopicPrefix, RequestTopicPrefix, FieldTopicPrefix}

func coreTopic(topic string) bool {
	return slices.ContainsFunc(coreTopicPrefixes, func(p string) bool { return strings.HasPrefix(topic, p) })
}

// Map returns the links between the installed modules, for the panel and agents.
func (r *ModuleRuntime) Map(ctx context.Context) (ModuleMap, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return ModuleMap{}, err
	}
	items, err := r.R.Data.List(ctx)
	if err != nil {
		return ModuleMap{}, err
	}
	keys := make([]string, 0, len(items))
	for _, i := range items {
		keys = append(keys, i.Key)
	}
	rules, err := r.R.Requests.Rules(ctx, "")
	if err != nil {
		return ModuleMap{}, err
	}
	requestsOn := false
	if r.Modules != nil {
		err := r.Modules.Require(ctx, RequestsCode)
		if err != nil && !errors.Is(err, ErrModuleOff) {
			return ModuleMap{}, err
		}
		requestsOn = err == nil
	}
	return buildModuleMap(mods, keys, rules, requestsOn), nil
}

func buildModuleMap(mods []InstalledModule, keys []string, rules []RequestRule, requestsOn bool) ModuleMap {
	out := ModuleMap{Modules: []ModuleMapModule{}, Rules: []ModuleMapRule{}, Links: []ModuleMapLink{}}
	by := map[string]InstalledModule{}
	for _, m := range mods {
		by[m.Code] = m
		x := ModuleMapModule{Code: m.Code, Name: m.Manifest.Name, Version: m.Version, State: "on", Shadow: m.Shadow,
			HTTP: orEmpty(m.Manifest.HTTP), Webhooks: []string{}}
		switch {
		case m.PausedAt != nil:
			x.State = "paused"
		case !m.Running():
			x.State = "off"
		}
		for _, h := range m.Manifest.Webhooks {
			x.Webhooks = append(x.Webhooks, h.Name)
		}
		out.Modules = append(out.Modules, x)
	}
	// link adds a link whose needed end is the module code; there says whether that module offers what is needed.
	link := func(l ModuleMapLink, code string, there bool) {
		switch m, ok := by[code]; {
		case !ok || !there:
			l.Problem = MapMissing
		case !m.Running():
			l.Problem = MapOff
		}
		if !slices.Contains(out.Links, l) {
			out.Links = append(out.Links, l)
		}
	}
	// A module publishes only topics that start with its code, so a topic names its module.
	topic := func(t, to string) {
		if coreTopic(t) {
			out.Links = append(out.Links, ModuleMapLink{Kind: MapEvent, From: MapCore, To: to, On: t})
			return
		}
		code, _, _ := strings.Cut(t, ".")
		m := by[code]
		_, there := m.Manifest.Topic(t)
		link(ModuleMapLink{Kind: MapEvent, From: code, To: to, On: t}, code, there)
	}
	for _, m := range mods {
		for _, e := range m.Manifest.Events {
			if t, ok := strings.CutPrefix(e, ModuleEventBus); ok && !strings.HasPrefix(t, m.Code+".") {
				topic(t, m.Code)
			}
		}
		for _, c := range m.Manifest.Calls {
			code, name, _ := strings.Cut(c, ".")
			callee := by[code]
			_, there := callee.Manifest.Method(name)
			link(ModuleMapLink{Kind: MapCall, From: m.Code, To: code, On: name}, code, there)
		}
		for _, p := range m.Manifest.Data.Read {
			code, _, _ := strings.Cut(p, ".")
			if code == m.Code {
				continue
			}
			if w, ok := by[code]; ok {
				there := slices.ContainsFunc(w.Manifest.Data.Own, func(own string) bool { return coversPattern(own, p) || coversPattern(p, own) })
				link(ModuleMapLink{Kind: MapData, From: code, To: m.Code, On: p}, code, there)
				continue
			}
			l := ModuleMapLink{Kind: MapData, From: MapCore, To: m.Code, On: p}
			if !slices.ContainsFunc(keys, func(k string) bool { return matchPattern(p, k) }) {
				l.From, l.Problem = code, MapMissing
			}
			out.Links = append(out.Links, l)
		}
	}
	for _, x := range rules {
		if !x.Enabled || !requestsOn {
			continue
		}
		id := MapRulePrefix + strconv.FormatInt(x.ID, 10)
		out.Rules = append(out.Rules, ModuleMapRule{ID: id, Name: x.Name})
		topic(x.Topic, id)
	}
	return out
}
