package mcpserver

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/telemetry"
)

// moduleGuide tells a model how to build a module; module_guide returns it
// and it is the resource moduleGuideURI.
//
//go:embed module_guide.md
var moduleGuideSource string

// moduleGuide is the guide with its limits filled in from the core's own
// constants (domain.ModuleLimits), so it says exactly what the core refuses.
var moduleGuide = strings.Replace(moduleGuideSource, "{{limits}}", limitsTable(domain.ModuleLimits()), 1)

func limitsTable(ls []domain.ModuleLimit) string {
	var b strings.Builder
	b.WriteString("| What | Limit |\n|---|---|\n")
	for _, l := range ls {
		b.WriteString("| " + l.Area + " | " + strings.ReplaceAll(l.Limit, "|", "\\|") + " |\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

const moduleGuideURI = "homelander://guide/module"

type (
	jsModuleIn struct {
		Code string `json:"code" jsonschema:"the module's code"`
	}
	installedOut struct {
		Code        string            `json:"code"`
		Version     string            `json:"version"`
		Name        map[string]string `json:"name"`
		Enabled     bool              `json:"enabled"`
		Paused      bool              `json:"paused"`
		PauseReason string            `json:"pause_reason,omitempty" jsonschema:"the error code that paused it"`
		Failures    int               `json:"failures" jsonschema:"failed runs in a row"`
		InstalledAt time.Time         `json:"installed_at"`
		UpdatedAt   time.Time         `json:"updated_at"`
		// Methods are what another module may ask it to do.
		Methods []domain.ModuleMethodInfo `json:"methods,omitempty" jsonschema:"what other modules may ask it to do: list call in their manifest's calls and use homelander.modules.call"`
	}
	moduleDraftOut struct {
		Code      string                    `json:"code"`
		Version   string                    `json:"version"`
		Name      map[string]string         `json:"name"`
		Hash      string                    `json:"hash"`
		Test      *domain.ModuleTestSummary `json:"test,omitempty" jsonschema:"the last module_test of this very draft; none: not tested since it changed"`
		UpdatedAt time.Time                 `json:"updated_at"`
	}
	moduleGetOut struct {
		Installed *installedFull   `json:"installed,omitempty"`
		Draft     *moduleDraftFull `json:"draft,omitempty"`
	}
	installedFull struct {
		installedOut
		Manifest any                   `json:"manifest"`
		Source   string                `json:"source"`
		Settings any                   `json:"settings" jsonschema:"the saved settings; secret fields show as ••••"`
		KV       *domain.ModuleKVStats `json:"kv,omitempty" jsonschema:"what the module keeps in its private state (kv) now: keys, bytes, the largest value; read it with module_kv"`
	}
	moduleDraftFull struct {
		moduleDraftOut
		Manifest any    `json:"manifest"`
		Source   string `json:"source"`
	}
	draftSaveIn struct {
		Manifest map[string]any `json:"manifest" jsonschema:"the module's manifest (see module_guide): code, version, api, name, events, publishes, methods, calls, webhooks, data, settings"`
		Source   string         `json:"source" jsonschema:"the module's JavaScript: an ES module that exports on_event(event)"`
	}
	moduleTestEventIn struct {
		Type  string             `json:"type" jsonschema:"an event the manifest listens to: install, upgrade, settings.changed, group.message, bus:<topic>, data.changed:<key>, schedule:<cron>, schedule:$<setting>, button, webhook:<name>; also the module's own action:<name>, message:<name>, view:<page>, call:<page>, form:<form>, method:<name>"`
		Data  any                `json:"data,omitempty" jsonschema:"the event's data as the module will get it (see module_guide, Events); install, upgrade and settings.changed get theirs when left out"`
		After string             `json:"after,omitempty" jsonschema:"how long after the previous event (or the start) it comes, as 90s, 5m or 36h; none: at once"`
		HTTP  []moduleTestHTTPIn `json:"http,omitempty" jsonschema:"answers to this event's http.fetch requests, tried before the scenario's own: a site that answers differently later"`
		Calls []moduleTestCallIn `json:"calls,omitempty" jsonschema:"answers to this event's modules.call, tried before the scenario's own"`
	}
	moduleTestCallIn struct {
		Method string         `json:"method" jsonschema:"the called method, as barrier.open"`
		Result map[string]any `json:"result,omitempty" jsonschema:"what it returns"`
		Error  string         `json:"error,omitempty" jsonschema:"the code it throws instead: refused, unavailable, failed or timeout"`
	}
	moduleTestIn struct {
		Code     string              `json:"code" jsonschema:"the draft to run"`
		Events   []moduleTestEventIn `json:"events" jsonschema:"the scenario, 1 to 30 events in order"`
		Start    *time.Time          `json:"start,omitempty" jsonschema:"the fake clock at the first event (RFC 3339); default now"`
		Settings map[string]any      `json:"settings,omitempty" jsonschema:"the module's settings for the test, checked by its schema; defaults fill the rest"`
		HTTP     []moduleTestHTTPIn  `json:"http,omitempty" jsonschema:"answers to the module's http.fetch requests, matched by URL prefix (and method when given); a GET without one goes out for real, other methods need one"`
		Calls    []moduleTestCallIn  `json:"calls,omitempty" jsonschema:"answers to the module's modules.call; a method without one runs in its installed module, and everything it did is undone"`
	}
	moduleTestHTTPIn struct {
		URL     string            `json:"url" jsonschema:"the start of the request URLs it answers"`
		Method  string            `json:"method,omitempty" jsonschema:"only requests with this method; any when left out"`
		Status  int               `json:"status,omitempty" jsonschema:"default 200"`
		Headers map[string]string `json:"headers,omitempty"`
		Body    any               `json:"body,omitempty" jsonschema:"a string, or JSON sent as JSON"`
	}
	moduleTestAction struct {
		Event  int    `json:"event" jsonschema:"index of the event that asked for it"`
		Call   string `json:"call" jsonschema:"data.set, table.upsert, table.delete, kv.set, bus.publish, msg.send, msg.send_premise, msg.reply, msg.delete, msg.edit, msg.pin, msg.unpin, msg.delete_group, chat.approve, chat.decline, chat.invite, chat.remove, msg.tag_members, msg.tag_user, vehicles.call, requests.create, requests.comment, requests.transition, modules.call, http.fetch or http.send"`
		Args   any    `json:"args"`
		Result any    `json:"result,omitempty"`
	}
	moduleTestLine struct {
		Event   int    `json:"event"`
		Module  string `json:"module,omitempty" jsonschema:"the installed module a call ran; none: the tested one"`
		Level   string `json:"level"`
		Message string `json:"message"`
		Attrs   any    `json:"attrs,omitempty"`
	}
	// moduleTestRun is a run whose answer is any JSON: a button's values in it are raw JSON, which the output schema
	// would declare as bytes and refuse.
	moduleTestRun struct {
		domain.ModuleTestRun
		Answer any `json:"answer,omitempty" jsonschema:"what an action:<name> or message:<name> event answered: ok, text, state, buttons"`
	}
	moduleTestOut struct {
		Passed      bool                      `json:"passed" jsonschema:"every event ran without an error"`
		Runs        []moduleTestRun           `json:"runs"`
		Actions     []moduleTestAction        `json:"actions" jsonschema:"what the module would have done; nothing was done"`
		Log         []moduleTestLine          `json:"log"`
		Metrics     []domain.ModuleTestMetric `json:"metrics"`
		MemoryBytes int64                     `json:"memory_bytes"`
		Hash        string                    `json:"hash" jsonschema:"the draft that ran"`
	}
	moduleProposeIn struct {
		Code string `json:"code" jsonschema:"the draft to install; its last module_test must have passed"`
		Note string `json:"note,omitempty" jsonschema:"what it does and why, for the admin (up to 500 characters)"`
	}
	moduleRemoveIn struct {
		Code string `json:"code" jsonschema:"the installed module to remove"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin (up to 500 characters)"`
	}
	moduleLogsIn struct {
		Code   string `json:"code"`
		Before int64  `json:"before,omitempty" jsonschema:"lines with an id below this (the last id of the previous page); none: from the newest"`
		Limit  int    `json:"limit,omitempty" jsonschema:"1..500, default 100"`
	}
	moduleLogLine struct {
		ID      int64     `json:"id"`
		At      time.Time `json:"at"`
		Level   string    `json:"level"`
		RunID   string    `json:"run_id,omitempty" jsonschema:"the lines of one run share it"`
		Message string    `json:"message"`
		Attrs   any       `json:"attrs,omitempty"`
	}
	moduleLogsOut struct {
		Lines []moduleLogLine `json:"lines" jsonschema:"newest first"`
	}
	moduleMapModule struct {
		Code     string            `json:"code"`
		Name     map[string]string `json:"name"`
		Version  string            `json:"version"`
		State    string            `json:"state" jsonschema:"on, off or paused"`
		Shadow   bool              `json:"shadow,omitempty"`
		HTTP     []string          `json:"http,omitempty" jsonschema:"hosts it may call"`
		Webhooks []string          `json:"webhooks,omitempty" jsonschema:"webhooks outside systems call it by"`
	}
	moduleMapRule struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	moduleMapOut struct {
		Modules []moduleMapModule      `json:"modules"`
		Rules   []moduleMapRule        `json:"rules,omitempty" jsonschema:"rules that open requests from modules' events, those that are on"`
		Links   []domain.ModuleMapLink `json:"links"`
	}
	moduleTraceIn struct {
		Code   string `json:"code,omitempty" jsonschema:"only chains this installed module took part in; none: every module"`
		Failed bool   `json:"failed,omitempty" jsonschema:"only chains with a step that failed for good"`
		Trace  string `json:"trace,omitempty" jsonschema:"one chain by its trace"`
		Before int64  `json:"before,omitempty" jsonschema:"chains with an id below this (the last id of the previous page); none: from the newest"`
		Limit  int    `json:"limit,omitempty" jsonschema:"1..100, default 20"`
	}
	moduleTraceStep struct {
		Step       string                  `json:"step"`
		Parent     string                  `json:"parent,omitempty" jsonschema:"the step whose run caused this one; none: it started the chain"`
		Module     string                  `json:"module"`
		Event      string                  `json:"event" jsonschema:"what the module got, such as webhook:meter or bus:power.low"`
		At         time.Time               `json:"at" jsonschema:"when the event came"`
		DurationMS float64                 `json:"duration_ms" jsonschema:"of the last attempt"`
		Attempts   int                     `json:"attempts"`
		State      string                  `json:"state" jsonschema:"ok, retrying (another attempt comes) or failed"`
		Error      string                  `json:"error,omitempty"`
		Did        []domain.ModuleTraceDid `json:"did,omitempty" jsonschema:"what it changed or sent: the host call, the data key, topic or host, and how many times"`
	}
	moduleTraceChain struct {
		ID    int64             `json:"id"`
		Trace string            `json:"trace"`
		At    time.Time         `json:"at"`
		State string            `json:"state" jsonschema:"ok, retried (ok after a retry), retrying or failed"`
		Steps []moduleTraceStep `json:"steps" jsonschema:"in the order they ran"`
	}
	moduleTraceOut struct {
		Chains []moduleTraceChain `json:"chains" jsonschema:"newest first"`
		More   bool               `json:"more" jsonschema:"there may be older chains: pass the last id as before"`
	}
	moduleKVIn struct {
		Code   string `json:"code" jsonschema:"the installed module"`
		Key    string `json:"key,omitempty" jsonschema:"one key to read with its value; none: list the keys"`
		Prefix string `json:"prefix,omitempty" jsonschema:"list only keys starting with this"`
		After  string `json:"after,omitempty" jsonschema:"list keys after this one (the last key of the previous page)"`
		Limit  int    `json:"limit,omitempty" jsonschema:"keys per page, 1..500, default 100"`
	}
	moduleKVOut struct {
		Keys   []domain.ModuleKVEntry `json:"keys,omitempty" jsonschema:"in key order, without values: size is the bytes of the value's JSON"`
		More   bool                   `json:"more,omitempty"`
		Stats  *domain.ModuleKVStats  `json:"stats,omitempty"`
		Limits domain.ModuleKVLimits  `json:"limits" jsonschema:"what kv.set refuses past: a value's bytes, the number of keys, a TTL"`
		Entry  *domain.ModuleKVEntry  `json:"entry,omitempty"`
		Value  any                    `json:"value,omitempty"`
	}
	moduleFilesIn struct {
		Code   string `json:"code" jsonschema:"the installed module"`
		Offset int    `json:"offset,omitempty" jsonschema:"files to skip (newest first)"`
		Limit  int    `json:"limit,omitempty" jsonschema:"files per page, 1..100, default 50"`
	}
	moduleFilesOut struct {
		domain.ModuleFilesPage
	}
	moduleMetricsOut struct {
		Summary any `json:"summary" jsonschema:"a promtop.summary/v1 document with this module's metrics only"`
	}
)

func toInstalled(m domain.InstalledModule) installedOut {
	return installedOut{Code: m.Code, Version: m.Version, Name: m.Manifest.Name, Enabled: m.Enabled, Paused: m.PausedAt != nil,
		PauseReason: m.PauseReason, Failures: m.Failures, InstalledAt: m.InstalledAt, UpdatedAt: m.UpdatedAt,
		Methods: domain.MethodsOf(m.Manifest)}
}

func toDraft(d domain.ModuleDraft) moduleDraftOut {
	return moduleDraftOut{Code: d.Code, Version: d.Version, Name: d.Manifest.Name, Hash: d.Hash, Test: d.Test, UpdatedAt: d.UpdatedAt}
}

// asJSON turns a Go value into plain JSON values for a tool answer.
func asJSON(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return decodeJSON(b)
}

// maskedValue stands for a saved secret setting.
const maskedValue = "••••"

// hideSecrets replaces the secret settings of a module with ••••.
func hideSecrets(m domain.InstalledModule) any {
	var s map[string]any
	_ = json.Unmarshal(m.Settings, &s)
	for _, f := range m.Manifest.Settings.Fields {
		if _, ok := s[f.Key]; ok && f.Type == domain.SettingSecret {
			s[f.Key] = maskedValue
		}
	}
	if s == nil {
		s = map[string]any{}
	}
	return s
}

// testHTTP turns module_test's http answers into the scenario's.
func testHTTP(in []moduleTestHTTPIn) []domain.ModuleTestHTTP {
	var out []domain.ModuleTestHTTP
	for _, h := range in {
		m := domain.ModuleTestHTTP{URL: h.URL, Method: h.Method, Status: h.Status, Headers: h.Headers}
		if h.Body != nil {
			m.Body, _ = json.Marshal(h.Body)
		}
		out = append(out, m)
	}
	return out
}

// testCalls turns module_test's answers to modules.call into the scenario's.
func testCalls(in []moduleTestCallIn) []domain.ModuleTestCall {
	var out []domain.ModuleTestCall
	for _, c := range in {
		x := domain.ModuleTestCall{Method: c.Method, Error: c.Error}
		if c.Result != nil {
			x.Result, _ = json.Marshal(c.Result)
		}
		out = append(out, x)
	}
	return out
}

func (t tools) addModules(s *mcp.Server) {
	d := t.d
	s.AddResource(&mcp.Resource{URI: moduleGuideURI, Name: "module-guide", Title: "How to build a module", MIMEType: "text/markdown"},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: moduleGuideURI, MIMEType: "text/markdown", Text: moduleGuide}}}, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "module_guide", Description: "How to build a module with the admin: the process (requirements → plan → code → test → proposal), the manifest, events, settings, the host API, limits and examples. Read it before writing a module."},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: moduleGuide}}}, nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "module_get", Description: "Read a module you or another agent built: the installed version (manifest, code, state, settings with secrets hidden) and the draft, if any, with its last test."},
		handler(t, func(ctx context.Context, _ domain.Actor, in jsModuleIn) (moduleGetOut, error) {
			var out moduleGetOut
			m, err := d.Runtime.Get(ctx, in.Code)
			switch {
			case err == nil:
				out.Installed = &installedFull{installedOut: toInstalled(m), Manifest: asJSON(m.Manifest), Source: m.Source, Settings: hideSecrets(m)}
				st, err := d.Runtime.KVStats(ctx, in.Code)
				if err != nil {
					return out, err
				}
				out.Installed.KV = &st
			case !isNotFound(err):
				return out, err
			}
			dr, err := d.Runtime.Draft(ctx, in.Code)
			switch {
			case err == nil:
				out.Draft = &moduleDraftFull{moduleDraftOut: toDraft(dr), Manifest: asJSON(dr.Manifest), Source: dr.Source}
			case !isNotFound(err):
				return out, err
			}
			if out.Installed == nil && out.Draft == nil {
				return out, domain.ErrNotFound
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_draft_save", Description: "Save the draft of a module: its manifest and JavaScript. The manifest and the code are checked (schema, permissions, syntax, an exported on_event); nothing runs for real. A draft of an installed module must have a higher version. Saving a changed draft drops its last test."},
		handler(t, func(ctx context.Context, a domain.Actor, in draftSaveIn) (moduleDraftOut, error) {
			raw, err := json.Marshal(in.Manifest)
			if err != nil {
				return moduleDraftOut{}, inputError("manifest: %v", err)
			}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			var m domain.ModuleManifest
			if err := dec.Decode(&m); err != nil {
				return moduleDraftOut{}, inputError("manifest: %v (see module_guide, Manifest)", err)
			}
			dr, err := d.Runtime.SaveDraft(ctx, m, in.Source, a)
			return toDraft(dr), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_test", Description: "Run a draft in the sandbox on a scenario of events with a fake clock. Reads see the real data the manifest allows; writes, key-value state, bus publications and messages are recorded and returned, never done. Give http answers for the sites the module calls. Returns each event's result, what the module would have done, its log, metrics and memory. module_propose needs a passing test of the draft as it is."},
		handler(t, func(ctx context.Context, _ domain.Actor, in moduleTestIn) (moduleTestOut, error) {
			sc := domain.ModuleTestScenario{Start: in.Start, Events: make([]domain.ModuleTestEvent, 0, len(in.Events))}
			if in.Settings != nil {
				sc.Settings, _ = json.Marshal(in.Settings)
			}
			sc.HTTP, sc.Calls = testHTTP(in.HTTP), testCalls(in.Calls)
			for _, ev := range in.Events {
				e := domain.ModuleTestEvent{Type: ev.Type, After: ev.After, HTTP: testHTTP(ev.HTTP), Calls: testCalls(ev.Calls)}
				if ev.Data != nil {
					e.Data, _ = json.Marshal(ev.Data)
				}
				sc.Events = append(sc.Events, e)
			}
			res, err := d.Runtime.TestDraft(ctx, in.Code, sc)
			if err != nil {
				return moduleTestOut{}, err
			}
			out := moduleTestOut{Passed: res.Passed, Runs: make([]moduleTestRun, 0, len(res.Runs)), Actions: make([]moduleTestAction, 0, len(res.Actions)),
				Log: make([]moduleTestLine, 0, len(res.Log)), Metrics: res.Metrics, MemoryBytes: res.MemoryBytes, Hash: res.Hash}
			for _, r := range res.Runs {
				run := moduleTestRun{ModuleTestRun: r}
				if r.Answer != nil {
					run.Answer = asJSON(r.Answer)
				}
				out.Runs = append(out.Runs, run)
			}
			for _, a := range res.Actions {
				out.Actions = append(out.Actions, moduleTestAction{Event: a.Event, Call: a.Call, Args: decodeJSON(a.Args), Result: decodeJSON(a.Result)})
			}
			for _, l := range res.Log {
				out.Log = append(out.Log, moduleTestLine{Event: l.Event, Module: l.Module, Level: l.Level, Message: l.Message, Attrs: nonEmpty(l.Attrs)})
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_propose", Description: "Ask an admin to install the draft (or update the installed module to it). Nothing is installed yet: an admin reviews the permissions, the code and the last test in the panel and applies it; give them the admin_url. The draft's last module_test must have passed; changing the draft afterwards makes the proposal fail."},
		handler(t, func(ctx context.Context, a domain.Actor, in moduleProposeIn) (proposalRef, error) {
			dr, err := d.Runtime.Draft(ctx, in.Code)
			if err != nil {
				return proposalRef{}, err
			}
			return t.propose(ctx, domain.ProposalModuleInstall, domain.ModuleTarget(in.Code),
				domain.ModuleInstallPayload{Code: dr.Code, Hash: dr.Hash}, in.Note, a)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_remove", Description: "Ask an admin to remove an installed module. Nothing changes yet: an admin applies it in the panel; give them the admin_url. Removed, the module stops, and its settings, state, log and versions are deleted; its own data is hidden and deleted after 30 days unless an admin keeps it, and installing the module again takes the data back."},
		handler(t, func(ctx context.Context, a domain.Actor, in moduleRemoveIn) (proposalRef, error) {
			if _, err := d.Runtime.Get(ctx, in.Code); err != nil {
				return proposalRef{}, err
			}
			return t.propose(ctx, domain.ProposalModuleRemove, domain.ModuleTarget(in.Code), domain.ModuleRemovePayload{Code: in.Code}, in.Note, a)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_logs", Description: "Read an installed module's log, newest first: its own lines and the core's line per run (event, duration, result, error). Phones, e-mails, tokens and secret settings are masked."},
		handler(t, func(ctx context.Context, _ domain.Actor, in moduleLogsIn) (moduleLogsOut, error) {
			if in.Limit < 0 || in.Limit > 500 {
				return moduleLogsOut{}, inputError("limit must be 1..500")
			}
			if _, err := d.Runtime.Get(ctx, in.Code); err != nil {
				return moduleLogsOut{}, err
			}
			lines, err := d.Runtime.Logs(ctx, in.Code, in.Before, in.Limit)
			out := moduleLogsOut{Lines: make([]moduleLogLine, 0, len(lines))}
			for _, l := range lines {
				out.Lines = append(out.Lines, moduleLogLine{ID: l.ID, At: l.At, Level: l.Level, RunID: l.RunID, Message: l.Message, Attrs: nonEmpty(l.Attrs)})
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_map", Description: "See how the installed modules depend on each other: events, data and calls between them, core events and data they use, and the rules that open requests. Links with a problem are broken: nobody publishes, writes or answers what the other end waits for, or the module that should is off or paused. Read it before changing, turning off or removing a module, and to find what a new one can build on. It is made from the manifests; module_trace shows what really happened."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ struct{}) (moduleMapOut, error) {
			m, err := d.Runtime.Map(ctx)
			out := moduleMapOut{Modules: make([]moduleMapModule, 0, len(m.Modules)), Links: m.Links}
			for _, x := range m.Modules {
				out.Modules = append(out.Modules, moduleMapModule(x))
			}
			for _, x := range m.Rules {
				out.Rules = append(out.Rules, moduleMapRule(x))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_trace", Description: "Follow events across installed modules, newest first: what started each chain (a webhook, a schedule, a data change, an action, a system event), which modules got it, which event of one module reached another, what each did, how long it took and where it failed. Use it when several modules work together; module_logs has one module's own lines. Payloads are not kept; errors are masked. Kept 7 days."},
		handler(t, func(ctx context.Context, _ domain.Actor, in moduleTraceIn) (moduleTraceOut, error) {
			out := moduleTraceOut{Chains: []moduleTraceChain{}}
			if in.Limit < 0 || in.Limit > domain.ModuleTraceMaxPage {
				return out, inputError("limit must be 1..100")
			}
			if in.Code != "" {
				if _, err := d.Runtime.Get(ctx, in.Code); err != nil {
					return out, err
				}
			}
			chains, more, err := d.Runtime.Traces(ctx, domain.ModuleTraceFilter{Module: in.Code, Failed: in.Failed, Trace: in.Trace, Before: in.Before, Limit: in.Limit})
			out.More = more
			for _, c := range chains {
				steps := make([]moduleTraceStep, 0, len(c.Steps))
				for _, x := range c.Steps {
					steps = append(steps, moduleTraceStep{Step: x.Step, Parent: x.Parent, Module: x.Module, Event: x.Kind, At: x.At,
						DurationMS: x.DurationMS, Attempts: x.Attempts, State: x.State, Error: x.Error, Did: x.Did})
				}
				out.Chains = append(out.Chains, moduleTraceChain{ID: c.ID, Trace: c.Trace, At: c.At, State: c.State, Steps: steps})
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_kv", Description: "Read an installed module's private state (kv), which is not in the data space: without key, its keys in order with each value's size, when it was written and when it expires, plus totals and limits; with key, that key's value (phones, e-mails, tokens and secret settings in it are masked unless the agent has the personal scope). Read only: the module alone writes it. Use it to debug a module and to see how close its values come to the limits."},
		handler(t, func(ctx context.Context, _ domain.Actor, in moduleKVIn) (moduleKVOut, error) {
			out := moduleKVOut{Limits: domain.ModuleKVLimitsNow()}
			if in.Limit < 0 || in.Limit > 500 {
				return out, inputError("limit must be 1..500")
			}
			if in.Key != "" {
				read := d.Runtime.KVValue
				if masked(ctx) {
					// A module may keep residents' contacts in its state: without the personal scope they are masked,
					// as in its log.
					read = d.Runtime.KVValueMasked
				}
				e, v, err := read(ctx, in.Code, in.Key)
				if err != nil {
					return out, err
				}
				out.Entry, out.Value = &e, decodeJSON(v)
				return out, nil
			}
			page, err := d.Runtime.KVKeys(ctx, in.Code, in.Prefix, in.After, in.Limit)
			if err != nil {
				return out, err
			}
			out.Keys, out.More, out.Stats = page.Items, page.More, &page.Stats
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_files", Description: "List an installed module's files (photos and PDFs people attached in its forms' files fields), newest first: name, kind, size, who uploaded it and when, and a link that opens it for about an hour (each opening is journaled as yours). Also how much the module keeps and its quota. Read only: the module deletes its files with files.delete."},
		handler(t, func(ctx context.Context, a domain.Actor, in moduleFilesIn) (moduleFilesOut, error) {
			if in.Limit < 0 || in.Limit > 100 || in.Offset < 0 {
				return moduleFilesOut{}, inputError("limit must be 1..100, offset 0 or more")
			}
			if in.Limit == 0 {
				in.Limit = 50
			}
			var viewer int64
			if a.UserID != nil {
				viewer = *a.UserID
			}
			page, err := d.Runtime.ModuleFiles(ctx, in.Code, in.Offset, in.Limit, viewer)
			base := strings.TrimRight(d.PublicURL, "/")
			for i := range page.Items {
				page.Items[i].URL = base + page.Items[i].URL
			}
			return moduleFilesOut{page}, err
		}))

	if d.Health == nil {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "module_metrics", Description: "An installed module's metrics over the last minutes (kept in memory since the last restart, no history): runs by event and result, run durations, host calls, memory, and the module's own metrics (module_<code>_*). A promtop.summary/v1 document."},
		handler(t, func(ctx context.Context, _ domain.Actor, in jsModuleIn) (moduleMetricsOut, error) {
			if _, err := d.Runtime.Get(ctx, in.Code); err != nil {
				return moduleMetricsOut{}, err
			}
			doc, err := telemetry.ModuleSummary(ctx, d.Health, in.Code)
			return moduleMetricsOut{Summary: doc}, err
		}))
}

func nonEmpty(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "{}" {
		return nil
	}
	return decodeJSON(raw)
}

func isNotFound(err error) bool { return errors.Is(err, domain.ErrNotFound) }
