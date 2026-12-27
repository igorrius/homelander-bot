package domain

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Guards of the event trace. It is kept as long as the modules' logs (moduleLogKeep, moduleLogMaxAge).
const (
	moduleTraceMaxDid   = 20  // different things a step names; the rest are only in the log
	moduleTraceMaxError = 500 // characters
	moduleTraceMaxSteps = 200 // steps of one chain read at once
	moduleTraceDefault  = 20
	ModuleTraceMaxPage  = 100
)

// States of a step and of a whole chain. TraceRetried is only a chain's: all went well, but not at the first attempt.
const (
	TraceOK       = "ok"
	TraceRetrying = "retrying"
	TraceFailed   = "failed"
	TraceRetried  = "retried"
)

// TraceRef is a place in the event trace: the chain and the step (one delivery to one module) that causes what
// happens next. The zero value is outside any chain.
type TraceRef struct {
	Trace string
	Step  string
}

type traceKey struct{}

func withTrace(ctx context.Context, t TraceRef) context.Context {
	return context.WithValue(ctx, traceKey{}, t)
}

func traceOf(ctx context.Context) TraceRef {
	t, _ := ctx.Value(traceKey{}).(TraceRef)
	return t
}

// inTrace returns ctx as it is inside a chain, and with a new chain otherwise, so that every module one event reaches
// is in the same one.
func inTrace(ctx context.Context) context.Context {
	if traceOf(ctx).Trace != "" {
		return ctx
	}
	return withTrace(ctx, TraceRef{Trace: newRunID()})
}

// ModuleTraceDid is one kind of thing a run did: the host call, what it was about (a data key, a topic, a host; empty
// for messages and people) and how many times.
type ModuleTraceDid struct {
	Call  string `json:"call"`
	On    string `json:"on,omitempty"`
	Times int    `json:"times"`
}

// ModuleTraceStep is one delivery of an event to one module, its retries included. Payloads are not kept.
type ModuleTraceStep struct {
	ID         int64
	Trace      string
	Step       string
	Parent     string // the step that caused it; "" when it started the chain
	Module     string
	Kind       string // "webhook:meter", "bus:power.low", "data.changed:house.state", …
	At         time.Time
	DurationMS float64 // of the last attempt
	Attempts   int
	State      string
	Error      string // masked, like the log
	Did        []ModuleTraceDid
}

// ModuleTrace is a chain: everything one outside event led to, first step first.
type ModuleTrace struct {
	ID    int64 // of its first step; pass it as Before to read older chains
	Trace string
	At    time.Time
	State string
	Steps []ModuleTraceStep
}

// ModuleTraceFilter picks chains, newest first.
type ModuleTraceFilter struct {
	Module string // chains this module took part in
	Failed bool   // chains with a step that failed for good
	Trace  string // one chain
	Before int64
	Limit  int
}

// traceState sums up a chain's steps.
func traceState(steps []ModuleTraceStep) string {
	state := TraceOK
	for _, s := range steps {
		switch {
		case s.State == TraceFailed:
			return TraceFailed
		case s.State == TraceRetrying:
			state = TraceRetrying
		case s.Attempts > 1 && state == TraceOK:
			state = TraceRetried
		}
	}
	return state
}

// Traces reads chains of module runs, newest first, and whether there may be older ones.
func (r *ModuleRuntime) Traces(ctx context.Context, f ModuleTraceFilter) ([]ModuleTrace, bool, error) {
	if f.Limit <= 0 {
		f.Limit = moduleTraceDefault
	}
	f.Limit = min(f.Limit, ModuleTraceMaxPage)
	heads, err := r.R.InstalledModules.TraceHeads(ctx, f)
	if err != nil {
		return nil, false, err
	}
	out := make([]ModuleTrace, 0, len(heads))
	for _, h := range heads {
		steps, err := r.R.InstalledModules.TraceSteps(ctx, h.Trace, moduleTraceMaxSteps)
		if err != nil {
			return nil, false, err
		}
		if len(steps) == 0 {
			continue
		}
		out = append(out, ModuleTrace{ID: h.ID, Trace: h.Trace, At: steps[0].At, State: traceState(steps), Steps: steps})
	}
	return out, len(heads) == f.Limit, nil
}

// traceCalls are the host calls worth naming in the trace: those that change something or reach outside. True means
// the first argument names what it was about.
var traceCalls = map[string]bool{
	"data.set": true, "table.upsert": true, "table.delete": true, "bus.publish": true,
	"http.fetch": true, "http.send": true, "modules.call": true,
	"msg.send": false, "msg.send_premise": false, "msg.edit": false, "msg.delete": false, "msg.delete_group": false,
	"msg.pin": false, "msg.unpin": false, "msg.tag_members": false,
	"chat.approve": false, "chat.decline": false, "chat.invite": false,
	"requests.create": false, "requests.comment": false, "requests.transition": false,
}

// noteDid notes a host call that worked.
func (run *moduleRun) noteDid(name string, args []json.RawMessage) {
	named, ok := traceCalls[name]
	if !ok {
		return
	}
	on := ""
	if named && len(args) > 0 {
		on = traceTarget(name, args[0])
	}
	for i := range run.did {
		if run.did[i].Call == name && run.did[i].On == on {
			run.did[i].Times++
			return
		}
	}
	if len(run.did) < moduleTraceMaxDid {
		run.did = append(run.did, ModuleTraceDid{Call: name, On: on, Times: 1})
	}
}

// traceTarget is the key or topic a call names; of an address only the host, since the rest may hold a secret.
func traceTarget(name string, arg json.RawMessage) string {
	var s string
	if json.Unmarshal(arg, &s) != nil {
		var in struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(arg, &in)
		s = in.URL
	}
	if strings.HasPrefix(name, "http.") {
		u, err := url.Parse(s)
		if err != nil {
			return ""
		}
		return u.Host
	}
	return s
}

// fetched are the requests among what a run did: they happened even when the rest was rolled back.
func fetched(did []ModuleTraceDid) []ModuleTraceDid {
	var out []ModuleTraceDid
	for _, x := range did {
		if x.Call == "http.fetch" {
			out = append(out, x)
		}
	}
	return out
}

// traceStep records how the run went. A failure to write it never fails the run.
func (run *moduleRun) traceStep(ctx context.Context, state string, runErr error, d time.Duration) {
	s := ModuleTraceStep{Trace: run.ev.Trace, Step: run.ev.Step, Parent: run.ev.Parent, Module: run.mod.Code, Kind: run.ev.Kind,
		At: run.ev.CreatedAt, DurationMS: float64(d.Microseconds()) / 1000, Attempts: run.ev.Attempts + 1, State: state, Did: run.did}
	if runErr != nil {
		s.Error = maskText(runErr.Error(), run.mod.Manifest.Settings.Secrets(run.mod.Settings))
		if utf8.RuneCountInString(s.Error) > moduleTraceMaxError {
			s.Error = string([]rune(s.Error)[:moduleTraceMaxError]) + "…"
		}
		// The run's writes and messages were rolled back with it; only a request already made has happened.
		s.Did = fetched(run.did)
	}
	if err := run.rt.R.InstalledModules.TraceSave(ctx, s); err != nil {
		run.rt.Log.Warn("writing the event trace failed", "module", run.mod.Code, "err", err)
	}
}
