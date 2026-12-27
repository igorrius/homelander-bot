package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// Calls between modules (#6): a module declares methods, another one declares which of them it calls, and
// modules.call runs the method at once, inside the caller's run, and returns its answer. An event stays the way to
// tell whoever cares; a call asks one module to do something and waits for the result.

// ModuleEventMethod + a method's name is the event a called module gets.
const ModuleEventMethod = "method:"

// Guards of calls. The whole run holds the database, so the calls of one event share their time.
const (
	moduleMaxMethods    = 20
	moduleMaxCalls      = 50
	moduleCallsPerRun   = 20
	moduleCallTimeout   = 10 * time.Second
	moduleCallsTime     = 20 * time.Second
	moduleCallRefuseMax = 300 // characters
)

// ModuleMethod is something a module does for other modules.
type ModuleMethod struct {
	Name        string            `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	Input       ModuleSchema      `json:"input,omitempty"`
	Output      ModuleSchema      `json:"output,omitempty"`
}

// Method returns the method named name.
func (m *ModuleManifest) Method(name string) (ModuleMethod, bool) {
	for _, x := range m.Methods {
		if x.Name == name {
			return x, true
		}
	}
	return ModuleMethod{}, false
}

func checkMethods(v validation, m *ModuleManifest) {
	if len(m.Methods) > moduleMaxMethods {
		v.add("methods", "too_many")
	}
	seen := map[string]bool{}
	for i, x := range m.Methods {
		f := "methods." + strconv.Itoa(i)
		if !moduleNameRe.MatchString(x.Name) || len(x.Name) > 50 {
			v.add(f+".name", "invalid")
		} else if seen[x.Name] {
			v.add(f+".name", "duplicate")
		}
		seen[x.Name] = true
		checkLocalized(v, f+".description", x.Description, 500, false)
		checkSchema(v, f+".input", x.Input)
		checkSchema(v, f+".output", x.Output)
		if _, taken := x.Output["refuse"]; taken {
			v.add(f+".output.refuse", "reserved")
		}
	}
	if len(m.Calls) > moduleMaxCalls {
		v.add("calls", "too_many")
	}
	called := map[string]bool{}
	for i, c := range m.Calls {
		f := "calls." + strconv.Itoa(i)
		code, name, _ := strings.Cut(c, ".")
		switch {
		case !moduleCodeRe.MatchString(code) || !moduleNameRe.MatchString(name) || len(name) > 50:
			v.add(f, "invalid")
		case code == m.Code:
			v.add(f, "self")
		case called[c]:
			v.add(f, "duplicate")
		}
		called[c] = true
	}
}

// seesPeople says whether a module may learn something about people, which its methods could pass on: the admin is
// warned, not stopped.
func (m *ModuleManifest) seesPeople() bool {
	return m.People.Read || m.Property.Read || m.Stock.Read || m.Vehicles.Read || m.Requests.Read || m.Members.Admit ||
		len(m.Fields.Read)+len(m.Fields.Write)+len(m.Actions)+len(m.MessageActions)+len(m.Pages)+len(m.Forms) > 0 ||
		slices.Contains(m.Events, ModuleEventGroupMessage) || slices.Contains(m.Events, ModuleEventButton)
}

// ModuleCallsPreview is what an admin should know about a module's calls before installing it.
type ModuleCallsPreview struct {
	// Missing are the methods it calls that no installed module has now.
	Missing []string `json:"missing"`
	// People are the methods it calls of modules that may see something about people.
	People []string `json:"people"`
	// Shares is true when it offers methods and may see something about people itself.
	Shares bool `json:"shares"`
	// Broken are the calls of installed modules this version would leave without their method, "caller → code.method".
	Broken []string `json:"broken"`
}

func (r *ModuleRuntime) callsPreview(ctx context.Context, m ModuleManifest) (ModuleCallsPreview, error) {
	p := ModuleCallsPreview{Missing: []string{}, People: []string{}, Broken: []string{}, Shares: len(m.Methods) > 0 && m.seesPeople()}
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return p, err
	}
	by := map[string]*ModuleManifest{}
	for i := range mods {
		by[mods[i].Code] = &mods[i].Manifest
	}
	for _, c := range m.Calls {
		code, name, _ := strings.Cut(c, ".")
		to := by[code]
		if to == nil {
			p.Missing = append(p.Missing, c)
			continue
		}
		if _, ok := to.Method(name); !ok {
			p.Missing = append(p.Missing, c)
		} else if to.seesPeople() {
			p.People = append(p.People, c)
		}
	}
	old := by[m.Code]
	if old == nil {
		return p, nil
	}
	for _, x := range mods {
		for _, c := range x.Manifest.Calls {
			code, name, _ := strings.Cut(c, ".")
			if code != m.Code {
				continue
			}
			_, had := old.Method(name)
			if _, has := m.Method(name); had && !has {
				p.Broken = append(p.Broken, x.Code+" → "+c)
			}
		}
	}
	return p, nil
}

// callChain is what the runs of one event and the calls it makes share.
type callChain struct {
	calls int
	left  time.Duration
	// broken: the transaction could not be brought back to where a call began, so nothing of the event may be kept.
	broken error
}

// childRun is a call a run made, as it went.
type childRun struct {
	run  *moduleRun
	err  error
	took time.Duration
}

func (run *moduleRun) chainOf() *callChain {
	if run.chain == nil {
		run.chain = &callChain{left: moduleCallsTime}
	}
	return run.chain
}

// broke is the error that spoiled the event's transaction, if any.
func (run *moduleRun) broke() error {
	if run.chain == nil {
		return nil
	}
	return run.chain.broken
}

// callID numbers a call so that a retry of the event makes the same call under the same number: the step stays the
// same between attempts, and n counts the calls of this method in the run.
func (run *moduleRun) callID(method string) string {
	if run.callsOf == nil {
		run.callsOf = map[string]int{}
	}
	run.callsOf[method]++
	sum := sha256.Sum256(fmt.Appendf(nil, "%s\x00%d\x00%s\x00%d", run.ev.Step, run.ev.ID, method, run.callsOf[method]))
	return hex.EncodeToString(sum[:8])
}

// modulesCall runs another module's method and returns its answer.
func (run *moduleRun) modulesCall(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var target string
	if err := arg(args, 0, &target); err != nil {
		return nil, err
	}
	if !slices.Contains(run.mod.Manifest.Calls, target) {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module call %s (calls)", target)
	}
	input := json.RawMessage("{}")
	if len(args) > 1 && string(args[1]) != "null" {
		input = args[1]
	}
	id := run.callID(target)
	if run.test != nil {
		if out, err, found := run.test.mockCall(target); found {
			return out, err
		}
	}
	code, name, _ := strings.Cut(target, ".")
	for p := run; p != nil; p = p.parent {
		if p.mod.Code == code {
			return nil, modrt.Refuse("loop", "%s is already in this chain of calls", code)
		}
	}
	mod, err := run.rt.R.InstalledModules.Get(ctx, code)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	method, ok := mod.Manifest.Method(name)
	switch {
	case err != nil:
		return nil, modrt.Refuse("unavailable", "the module %s is not installed", code)
	case !ok:
		return nil, modrt.Refuse("unavailable", "the module %s has no method %s", code, name)
	case !mod.Running():
		return nil, modrt.Refuse("unavailable", "the module %s is turned off or paused", code)
	}
	if problem := method.Input.CheckPayload(input); problem != "" {
		return nil, modrt.Refuse("invalid", "%s: %s", target, problem)
	}
	chain := run.chainOf()
	if chain.calls >= moduleCallsPerRun {
		return nil, modrt.Refuse("limit", "at most %d calls per event", moduleCallsPerRun)
	}
	if chain.left <= 0 {
		return nil, modrt.Refuse("limit", "the calls of one event take at most %s together", dur(moduleCallsTime))
	}
	chain.calls++
	return run.callMethod(ctx, mod, method, target, id, input)
}

// callMethod runs the method in a savepoint of the caller's transaction: what it wrote goes when it fails, or later
// when the caller fails.
func (run *moduleRun) callMethod(ctx context.Context, mod InstalledModule, method ModuleMethod, target, id string, input json.RawMessage) (json.RawMessage, error) {
	r, now := run.rt, run.rt.Now()
	child := &moduleRun{rt: r, mod: mod, id: newRunID(), parent: run, chain: run.chain}
	// A module on trial must not make another one act for real, and neither must a test.
	child.dry = run.dry || run.test != nil || (run.mod.Shadow && !mod.Shadow)
	if child.dry {
		child.mod.Shadow = true
	}
	payload, err := json.Marshal(map[string]any{"call": id, "from": run.mod.Code, "input": input})
	if err != nil {
		return nil, err
	}
	child.ev = QueuedModuleEvent{Module: mod.Code, Kind: ModuleEventMethod + method.Name, Payload: payload, CreatedAt: now,
		Attempts: run.ev.Attempts, Hops: run.ev.Hops, Trace: run.ev.Trace, Step: id, Parent: run.ev.Step}
	event, err := json.Marshal(map[string]any{"type": child.ev.Kind, "id": 0, "at": now.UTC().Format(time.RFC3339Nano),
		"attempt": run.ev.Attempts + 1, "hops": run.ev.Hops, "data": child.ev.Payload})
	if err != nil {
		return nil, err
	}
	nested, okNested := r.R.Tx.(storage.Nester)
	dry, okDry := r.R.Tx.(storage.DryRunner)
	if !okNested || !okDry {
		return nil, errors.New("calls between modules: the store has no savepoints")
	}
	within := nested.Nested
	if child.dry && !run.dry {
		within = dry.DryRun
	}
	start := time.Now()
	var (
		out     json.RawMessage
		inner   error // how the module's run went; what within adds to it is the store's own trouble
		expired bool
	)
	err = within(ctx, func(ctx context.Context) error {
		// Only the run gets the time limit: the savepoint is undone in the caller's own ctx.
		cctx, cancel := context.WithTimeout(ctx, min(moduleCallTimeout, run.chain.left))
		defer cancel()
		cctx = withTrace(context.WithValue(cctx, runKey{}, child), TraceRef{Trace: child.ev.Trace, Step: child.ev.Step})
		out, inner = r.answer(cctx, child, method, event)
		expired = errors.Is(cctx.Err(), context.DeadlineExceeded)
		return inner
	})
	took := time.Since(start)
	undoErr := err != nil && !errors.Is(err, inner) // not how the method went: the savepoint itself
	if run.parent == nil {                          // a nested call's time is already in its caller's
		run.chain.left -= took
	}
	if expired && inner != nil {
		inner = modrt.ErrTimeout
	}
	switch {
	case child.broke() != nil:
	case ctx.Err() != nil: // the whole event is being stopped
		run.chain.broken = ctx.Err()
	case undoErr:
		run.chain.broken = fmt.Errorf("undoing the call of %s: %w", target, err)
	}
	if c := errorCode(inner); c == "timeout" || c == "internal" {
		r.drop(mod.Code)
	}
	run.children = append(run.children, childRun{run: child, err: inner, took: took})
	switch {
	case run.chain.broken != nil:
		return nil, run.chain.broken
	case inner == nil:
	case child.blocked != "":
		return nil, modrt.Refuse("shadow", "%s did not finish: nothing is done for real here, and it needed %s", target, child.blocked)
	case errorCode(inner) == "timeout":
		return nil, modrt.Refuse("timeout", "%s did not answer in time", target)
	default:
		return nil, modrt.Refuse("failed", "%s failed: the log of the module %s says why", target, mod.Code)
	}
	var said struct {
		Refuse *string `json:"refuse"`
	}
	if json.Unmarshal(out, &said) == nil && said.Refuse != nil {
		return nil, modrt.Refuse("refused", "%s", clip(*said.Refuse, moduleCallRefuseMax))
	}
	return out, nil
}

// answer runs the method on the called module's instance and checks what it returned.
func (r *ModuleRuntime) answer(ctx context.Context, child *moduleRun, method ModuleMethod, event json.RawMessage) (json.RawMessage, error) {
	ctx = withModuleHops(ctx, child.ev.Hops+1)
	slot, err := r.slot(ctx, child.mod)
	if err != nil {
		return nil, err
	}
	slot.mu.Lock()
	defer slot.mu.Unlock()
	slot.run.Store(child)
	defer slot.run.Store(nil)
	out, err := slot.inst.Call(ctx, "on_event", event)
	if err != nil {
		return nil, err
	}
	if err := child.broke(); err != nil {
		return nil, err
	}
	return parseMethodAnswer(method, out)
}

// parseMethodAnswer checks a method's answer: an object of its output schema ({} for nothing), or {refuse: "why"}.
func parseMethodAnswer(method ModuleMethod, out json.RawMessage) (json.RawMessage, error) {
	if len(out) == 0 || string(out) == "null" {
		out = json.RawMessage("{}")
	}
	var said struct {
		Refuse *string `json:"refuse"`
	}
	if json.Unmarshal(out, &said) == nil && said.Refuse != nil {
		if strings.TrimSpace(*said.Refuse) == "" {
			return nil, fmt.Errorf("the method %s refused without saying why", method.Name)
		}
		return out, nil
	}
	if problem := method.Output.CheckPayload(out); problem != "" {
		return nil, fmt.Errorf("the method %s returned something else than its output: %s", method.Name, problem)
	}
	return out, nil
}

// queuedSends says whether the run or a call it made queued a request to send.
func (run *moduleRun) queuedSends() bool {
	if run.sends > 0 && !run.mod.Shadow {
		return true
	}
	return slices.ContainsFunc(run.children, func(c childRun) bool { return c.err == nil && c.run.queuedSends() })
}

// traceChildren records the steps of the calls the run made, after its own. undone: the caller failed, so nothing they
// did is kept.
func (run *moduleRun) traceChildren(ctx context.Context, undone bool) {
	for _, c := range run.children {
		switch {
		case c.err != nil:
			c.run.traceStep(ctx, TraceFailed, c.err, c.took)
		default:
			if undone {
				c.run.did = append([]ModuleTraceDid{{Call: "undone", Times: 1}}, fetched(c.run.did)...)
			} else if c.run.dry {
				c.run.did = append([]ModuleTraceDid{{Call: "shadow", Times: 1}}, c.run.did...)
			}
			c.run.traceStep(ctx, TraceOK, nil, c.took)
		}
		c.run.traceChildren(ctx, undone || c.err != nil)
	}
}

// finishCalls writes the logs and metrics of the calls a run made, once its transaction is over.
func (r *ModuleRuntime) finishCalls(ctx context.Context, run *moduleRun, undone bool) {
	for _, c := range run.children {
		code := errorCode(c.err)
		ms := float64(c.took.Microseconds()) / 1000
		attrs := map[string]any{"event": c.run.ev.Kind, "from": run.mod.Code, "call": c.run.ev.Step, "duration_ms": ms, "host_calls": c.run.calls}
		result := "ok"
		switch {
		case c.err != nil:
			result, attrs["error"] = code, code
			msg := c.run.ev.Kind + " failed: " + c.err.Error()
			if code == "timeout" {
				msg = c.run.ev.Kind + " ran out of time"
			}
			c.run.add("error", msg, attrs)
		case undone:
			c.run.add("warn", fmt.Sprintf("%s answered %s, but %s failed afterwards: what it wrote was undone", c.run.ev.Kind, run.mod.Code, run.mod.Code), attrs)
		case c.run.dry:
			c.run.add("info", fmt.Sprintf("%s answered %s, which is in shadow mode: nothing was done for real", c.run.ev.Kind, run.mod.Code), attrs)
		default:
			c.run.add("info", fmt.Sprintf("%s answered %s in %.1f ms", c.run.ev.Kind, run.mod.Code, ms), attrs)
		}
		if err := r.R.InstalledModules.AddLog(ctx, c.run.logs); err != nil {
			r.Log.Warn("writing a module log failed", "module", c.run.mod.Code, "err", err)
		}
		r.Log.Info("module method", "module", c.run.mod.Code, "event", c.run.ev.Kind, "from", run.mod.Code, "run", c.run.id, "duration_ms", ms, "result", result)
		r.m.run(ctx, c.run.mod.Code, eventKind(c.run.ev.Kind), result, c.took)
		r.finishCalls(ctx, c.run, undone || c.err != nil)
	}
}

// ModuleTestCall answers the tested module's calls of a method.
type ModuleTestCall struct {
	Method string          `json:"method"` // "barrier.open"
	Result json.RawMessage `json:"result,omitempty"`
	// Error is the code the call throws instead: refused, unavailable, failed, timeout.
	Error string `json:"error,omitempty"`
}

func (t *moduleTest) mockCall(method string) (json.RawMessage, error, bool) { //nolint:revive // found reads best last
	for _, c := range append(slices.Clone(t.evCalls), t.calls...) {
		if c.Method != method {
			continue
		}
		if c.Error != "" {
			return nil, modrt.Refuse(c.Error, "%s: the test's answer", method), true
		}
		if len(c.Result) == 0 || string(c.Result) == "null" {
			return json.RawMessage("{}"), nil, true
		}
		return c.Result, nil, true
	}
	return nil, nil, false
}

// ModuleMethodInfo is a method another module may call, for whoever builds one.
type ModuleMethodInfo struct {
	Call        string            `json:"call"` // what to list in calls
	Description map[string]string `json:"description,omitempty"`
	Input       ModuleSchema      `json:"input"`
	Output      ModuleSchema      `json:"output"`
}

// MethodsOf lists a manifest's methods as others call them.
func MethodsOf(m ModuleManifest) []ModuleMethodInfo {
	out := make([]ModuleMethodInfo, 0, len(m.Methods))
	for _, x := range m.Methods {
		out = append(out, ModuleMethodInfo{Call: m.Code + "." + x.Name, Description: x.Description, Input: x.Input, Output: x.Output})
	}
	return out
}
