package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Resident actions of modules (#236): a module declares actions ("Open the barrier", "Status") in its manifest, each
// guarded by one of its own permissions, which people hold through roles (labels only route messages). The core shows
// them only to the people allowed, checks the permission again on every call before the module runs, and gives the module an action:<name> event with the caller's user id; the
// module answers at once with what the resident sees: a text, and optionally a state ("closed") surfaces may show.

// ModuleEventAction starts the event of a resident's action: action:<name>. A module gets the events of the actions
// it declares; it does not list them in events.
const ModuleEventAction = "action:"

// Action surfaces: where a resident called it from.
const (
	ActionSurfaceBot     = "bot"
	ActionSurfaceCabinet = "cabinet"
)

// Guards of actions.
const (
	moduleMaxActions      = 20
	moduleActionMaxText   = 1000
	moduleActionMaxState  = 4 << 10
	moduleActionMaxCool   = 24 * 60 * 60
	moduleActionStatusKey = 200
)

var moduleActionNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,23}$`)

// ModuleAction is an action a module offers residents.
type ModuleAction struct {
	Name        string            `json:"name"`
	Label       map[string]string `json:"label"`
	Description map[string]string `json:"description,omitempty"`
	// Permission is the short key of one of the module's own permissions: whoever holds it may call the action.
	// Every action names one.
	Permission string `json:"permission,omitempty"`
	// Confirm asks the resident "Are you sure?" before the call.
	Confirm bool `json:"confirm,omitempty"`
	// CooldownS is how long one person waits before calling it again (0: no wait).
	CooldownS int `json:"cooldown_s,omitempty"`
}

// ModuleActionResult is what a module answers an action with, and what the resident sees.
type ModuleActionResult struct {
	// OK is false when the module says the action did not work (the device did not answer); Text says why.
	OK   bool   `json:"ok"`
	Text string `json:"text"`
	// State is a short state the surfaces may show next to the actions ("closed").
	State string `json:"state,omitempty"`
	// Error is the core's reason when the module did not answer: cooldown, limited (the core's limits), timeout or
	// failed.
	Error string `json:"error,omitempty"`
	// Wait is how many seconds are left of the cooldown, with Error "cooldown".
	Wait int `json:"wait,omitempty"`
	// Buttons lead on from the answer: the module's pages, forms or a link (module pages, 2026-12-14).
	Buttons []PageButton `json:"buttons,omitempty"`
}

// outcome is the answer's result in the audit log.
func (r ModuleActionResult) outcome() string {
	switch {
	case r.Error != "":
		return r.Error
	case r.OK:
		return "ok"
	}
	return "not_ok"
}

// Errors of RunAction a surface turns into a message.
var (
	ErrActionForbidden   = errors.New("the person may not use this action")
	ErrActionUnavailable = errors.New("the action is not available")
)

func checkActions(v validation, m *ModuleManifest) {
	if len(m.Actions) > moduleMaxActions {
		v.add("actions", "too_many")
	}
	seen := map[string]bool{}
	for i, a := range m.Actions {
		f := "actions." + strconv.Itoa(i)
		if !moduleActionNameRe.MatchString(a.Name) {
			v.add(f+".name", "invalid")
		} else if seen[a.Name] {
			v.add(f+".name", "duplicate")
		}
		seen[a.Name] = true
		checkLocalized(v, f+".label", a.Label, 40, true)
		checkLocalized(v, f+".description", a.Description, 200, false)
		if a.Permission == "" {
			v.add(f+".permission", "required")
		} else if _, ok := m.RolePermission(a.Permission); !ok {
			v.add(f+".permission", "unknown_permission")
		}
		if a.CooldownS < 0 || a.CooldownS > moduleActionMaxCool {
			v.add(f+".cooldown_s", "invalid")
		}
	}
	if m.Status != "" && (!strings.HasPrefix(m.Status, m.Code+".") || len(m.Status) > moduleActionStatusKey || !m.CanWrite(m.Status)) {
		v.add("status", "not_own")
	}
}

// Action returns the declared action named name.
func (m *ModuleManifest) Action(name string) (ModuleAction, bool) {
	i := slices.IndexFunc(m.Actions, func(a ModuleAction) bool { return a.Name == name })
	if i < 0 {
		return ModuleAction{}, false
	}
	return m.Actions[i], true
}

// ModuleActionView is an action a person may use now, for the bot and the cabinet.
type ModuleActionView struct {
	Module      string            `json:"module"`
	ModuleName  map[string]string `json:"moduleName"`
	Name        string            `json:"name"`
	Label       map[string]string `json:"label"`
	Description map[string]string `json:"description,omitempty"`
	Confirm     bool              `json:"confirm"`
	// State is the module's status value (manifest status), when it keeps one.
	State string `json:"state,omitempty"`
	// ModuleVersion is the module's version, for staff only; "" for residents.
	ModuleVersion string `json:"moduleVersion,omitempty"`
}

// ActionsFor lists the actions a person may use now: of running modules, not switched off, and guarded by a module
// permission they hold, in module and manifest order.
func (r *ModuleRuntime) ActionsFor(ctx context.Context, userID int64) ([]ModuleActionView, error) {
	u, err := r.presser(ctx, userID)
	if err != nil {
		return nil, err
	}
	return r.actionsFor(ctx, u)
}

// BotActionsFor is ActionsFor in the bot, where a guest pass counts too (#412).
func (r *ModuleRuntime) BotActionsFor(ctx context.Context, userID int64) ([]ModuleActionView, error) {
	u, err := r.botPresser(ctx, userID)
	if err != nil {
		return nil, err
	}
	return r.actionsFor(ctx, u)
}

// botPresser is presser with the rights the person's guest passes give now.
func (r *ModuleRuntime) botPresser(ctx context.Context, userID int64) (User, error) {
	u, err := r.presser(ctx, userID)
	if err == nil && u.Status == StatusActive {
		u.GuestPerms, err = guestPerms(ctx, r.R, u.ID, r.Now())
	}
	return u, err
}

func (r *ModuleRuntime) actionsFor(ctx context.Context, u User) ([]ModuleActionView, error) {
	out := []ModuleActionView{}
	if u.Status != StatusActive {
		return out, nil
	}
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range mods {
		if !m.Running() || len(m.Manifest.Actions) == 0 {
			continue
		}
		var views []ModuleActionView
		version := ""
		if u.HasRole() {
			version = m.Version
		}
		for _, a := range m.Manifest.Actions {
			if m.ActionOff(a.Name) {
				continue
			}
			if !mayRun(m, a, u) {
				continue
			}
			views = append(views, ModuleActionView{Module: m.Code, ModuleName: m.Manifest.Name, Name: a.Name, Label: a.Label,
				Description: a.Description, Confirm: a.Confirm, ModuleVersion: version})
		}
		if len(views) == 0 {
			continue
		}
		state, err := r.actionState(ctx, m)
		if err != nil {
			return nil, err
		}
		for i := range views {
			views[i].State = state
		}
		out = append(out, views...)
	}
	return out, nil
}

// presser loads the person behind a press or a call; someone unknown (or no id) is a zero User, who may do nothing.
func (r *ModuleRuntime) presser(ctx context.Context, userID int64) (User, error) {
	if userID <= 0 {
		return User{}, nil
	}
	u, err := r.R.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return User{}, nil
	}
	return u, err
}

// mayRun says whether a person may call a module's action: an active person holding the module's permission that
// guards it (an Administrator holds them all). A manifest stored without one lets nobody.
func mayRun(m InstalledModule, a ModuleAction, u User) bool {
	return a.Permission != "" && u.Can(ModulePermission(m.Code, a.Permission))
}

// presserRights are what a module's button and action events say the presser may do (D5): their keys among this
// module's own permissions, short form, in manifest order, and whether they are a resident. Someone unregistered,
// unknown or not active: none (never nil) and false.
func (r *ModuleRuntime) presserRights(ctx context.Context, m InstalledModule, userID int64) (perms []string, resident bool, err error) {
	u, err := r.presser(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	perms, resident = rightsOf(m, u)
	return perms, resident, nil
}

// rightsOf is presserRights for a loaded person.
func rightsOf(m InstalledModule, u User) ([]string, bool) {
	perms := []string{}
	if u.Status != StatusActive {
		return perms, false
	}
	for _, p := range m.Manifest.Permissions {
		if u.Can(ModulePermission(m.Code, p.Key)) {
			perms = append(perms, p.Key)
		}
	}
	return perms, u.Resident()
}

// actionGuards are a manifest's actions as name and guard, sorted: when they change, /services may appear in or leave
// anyone's menu (D7).
func actionGuards(m ModuleManifest) []string {
	out := make([]string, 0, len(m.Actions))
	for _, a := range m.Actions {
		out = append(out, a.Name+"\x00permission:"+a.Permission)
	}
	out = append(out, pageGuards(m)...)
	slices.Sort(out)
	return out
}

// menusFollowActions queues every person's menu when a module's actions (name and guard) changed (D7). Call it
// inside the change's transaction.
func (r *ModuleRuntime) menusFollowActions(ctx context.Context, before, after []string) error {
	if r.R.Menus == nil || slices.Equal(before, after) {
		return nil
	}
	_, err := r.R.Menus.EnqueueAll(ctx)
	return err
}

// actionState is the module's status value as a line: a string, or an object's "text".
func (r *ModuleRuntime) actionState(ctx context.Context, m InstalledModule) (string, error) {
	if m.Manifest.Status == "" {
		return "", nil
	}
	it, err := r.R.Data.GetByKey(ctx, m.Manifest.Status)
	if errors.Is(err, ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return stateLine(it.Value), nil
}

func stateLine(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return clip(s, 200)
	}
	var o struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &o) == nil {
		return clip(o.Text, 200)
	}
	return ""
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n-1]) + "…"
}

// actionCooldowns remembers when each person last called each action.
type actionCooldowns struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// wait is how long the person must wait before calling again; 0 takes the call.
func (c *actionCooldowns) wait(key string, now time.Time, cool time.Duration) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[string]time.Time{}
	}
	if t, ok := c.last[key]; ok && now.Sub(t) < cool {
		return cool - now.Sub(t)
	}
	c.last[key] = now
	if len(c.last) > 10000 {
		for k, t := range maps.Clone(c.last) {
			if now.Sub(t) > moduleActionMaxCool*time.Second {
				delete(c.last, k)
			}
		}
	}
	return 0
}

// RunAction calls a module's action for a person, from a surface, and returns what they see. The core checks that the
// module runs, declares the action, has not been switched off and that the person may use it before the module runs,
// then applies the action's cooldown and the core's limits; then the module answers within its time limit.
// ErrActionForbidden and ErrActionUnavailable say why not; a module that fails or does not answer gives a result with
// Error "failed" or "timeout" (and a line in its log), never an error. Every call is in the audit log (#239).
func (r *ModuleRuntime) RunAction(ctx context.Context, code, name string, userID int64, surface string) (ModuleActionResult, error) {
	return r.RunActionAt(ctx, code, name, userID, surface, nil)
}

// RunActionAt is RunAction at a QR point, which the module gets in the event; nil: at none.
func (r *ModuleRuntime) RunActionAt(ctx context.Context, code, name string, userID int64, surface string, at *ActionPoint) (ModuleActionResult, error) {
	m, err := r.R.InstalledModules.Get(ctx, code)
	if errors.Is(err, ErrNotFound) {
		return ModuleActionResult{}, ErrActionUnavailable
	}
	if err != nil {
		return ModuleActionResult{}, err
	}
	a, ok := m.Manifest.Action(name)
	if !ok || !m.Running() {
		return ModuleActionResult{}, ErrActionUnavailable
	}
	refuse := func(result string, err error, res ModuleActionResult) (ModuleActionResult, error) {
		if aerr := r.auditAction(ctx, code, name, userID, surface, result); aerr != nil {
			return ModuleActionResult{}, aerr
		}
		return res, err
	}
	load := r.presser
	if surface == ActionSurfaceBot {
		load = r.botPresser
	}
	u, err := load(ctx, userID)
	if err != nil {
		return ModuleActionResult{}, err
	}
	if !mayRun(m, a, u) {
		return refuse(ActionResultForbidden, ErrActionForbidden, ModuleActionResult{})
	}
	if m.ActionOff(name) {
		return refuse(ActionResultOff, ErrActionUnavailable, ModuleActionResult{})
	}
	if a.CooldownS > 0 {
		key := code + "/" + name + "/" + strconv.FormatInt(userID, 10)
		if w := r.cooldowns.wait(key, r.Now(), time.Duration(a.CooldownS)*time.Second); w > 0 {
			return refuse(ActionResultCooldown, nil, ModuleActionResult{Error: "cooldown", Wait: int((w + time.Second - 1) / time.Second)})
		}
	}
	if r.actionLimited(code, name, userID) {
		return refuse(ActionResultLimited, nil, ModuleActionResult{Error: "limited"})
	}
	perms, resident := rightsOf(m, u)
	payload := map[string]any{"action": name, "user": userID, "surface": surface, "request": newRunID(),
		"permissions": perms, "resident": resident}
	if at != nil {
		payload["point"] = at
	}
	own := u
	if own.GuestPerms = nil; !mayRun(m, a, own) {
		payload["guest"] = true // only a guest pass lets them
	}
	if m.Manifest.Stock.Read {
		if payload["premises"], err = r.callerPremises(ctx, userID); err != nil {
			return ModuleActionResult{}, err
		}
	}
	res, err := r.runAction(ctx, m, ModuleEventAction+name, payload)
	if err != nil {
		return res, err
	}
	result := res.outcome()
	r.actionOutcome(ctx, m, name, result)
	return refuse(result, nil, res)
}

// runAction runs an action event at once, outside the queue, and reads the module's answer.
func (r *ModuleRuntime) runAction(ctx context.Context, m InstalledModule, kind string, payload map[string]any) (ModuleActionResult, error) {
	out, code, err := r.runSync(ctx, m, kind, payload, func(out json.RawMessage) (json.RawMessage, error) {
		res, ok := parseActionResult(out, m.Manifest)
		if !ok {
			return nil, fmt.Errorf("%s returned %s: an action answers {ok?, text, state?, buttons?}", kind, clip(string(out), 200))
		}
		return json.Marshal(res)
	})
	if err != nil {
		return ModuleActionResult{}, err
	}
	if code != "" {
		return ModuleActionResult{Error: code}, nil
	}
	var res ModuleActionResult
	_ = json.Unmarshal(out, &res)
	return res, nil
}

// runSync runs an event at once, outside the queue (an action, a page, a call, a form), and gives parse what the module
// returned; parse's error fails the run like a module error. code is "timeout" or "failed" when the run failed (it is
// in the module's log, never an error of the call); err is the core's own trouble.
func (r *ModuleRuntime) runSync(ctx context.Context, m InstalledModule, kind string, payload map[string]any,
	parse func(json.RawMessage) (json.RawMessage, error)) (out json.RawMessage, code string, err error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	now := r.Now()
	from := traceOf(inTrace(ctx))
	ev := QueuedModuleEvent{Module: m.Code, Kind: kind, Payload: body, CreatedAt: now, Trace: from.Trace, Step: newRunID(), Parent: from.Step}
	run := &moduleRun{rt: r, mod: m, ev: ev, id: newRunID()}
	if strings.HasPrefix(kind, ModuleEventForm) || strings.HasPrefix(kind, ModuleEventMessage) {
		run.claim, _ = ctx.Value(formClaimKey{}).(*formClaim)
	}
	event, err := json.Marshal(map[string]any{"type": kind, "id": 0, "at": now.UTC().Format(time.RFC3339Nano), "attempt": 1,
		"hops": 0, "data": ev.Payload})
	if err != nil {
		return nil, "", err
	}
	start := time.Now()
	runCtx := withTrace(context.WithValue(ctx, runKey{}, run), TraceRef{Trace: ev.Trace, Step: ev.Step})
	runErr := r.R.Tx.InTx(runCtx, func(ctx context.Context) error {
		ctx = withModuleHops(ctx, 1)
		slot, err := r.slot(ctx, m)
		if err != nil {
			return err
		}
		slot.mu.Lock()
		defer slot.mu.Unlock()
		slot.run.Store(run)
		defer slot.run.Store(nil)
		raw, err := slot.inst.Call(ctx, "on_event", event)
		if err != nil {
			return err
		}
		if err := run.broke(); err != nil {
			return err
		}
		if out, err = parse(raw); err != nil {
			return err
		}
		if err := run.claim.commit(ctx, r, out); err != nil {
			return err
		}
		// Opening a page only reads, and people do it all the time: the trace keeps it only when it fails or does something.
		if !strings.HasPrefix(kind, ModuleEventView) || len(run.did)+len(run.children) > 0 {
			run.traceStep(ctx, TraceOK, nil, time.Since(start))
			run.traceChildren(ctx, false)
		}
		return nil
	})
	if runErr == nil && run.queuedSends() {
		r.wakeSends()
	}
	r.finishAction(ctx, run, runErr, time.Since(start))
	if runErr != nil {
		if errorCode(runErr) == "timeout" {
			return nil, "timeout", nil
		}
		return nil, "failed", nil
	}
	return out, "", nil
}

// parseActionResult reads what on_event returned for an action: {ok?, text, state?, buttons?}, or a bare string as the
// text. Buttons may open the module's pages and forms, or a link (no calls: an action has no page).
func parseActionResult(raw json.RawMessage, man ModuleManifest) (ModuleActionResult, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.TrimSpace(s)
		return ModuleActionResult{OK: true, Text: clip(s, moduleActionMaxText)}, s != ""
	}
	var in struct {
		OK      *bool           `json:"ok"`
		Text    string          `json:"text"`
		State   json.RawMessage `json:"state"`
		Buttons []PageButton    `json:"buttons"`
	}
	if json.Unmarshal(raw, &in) != nil || strings.TrimSpace(in.Text) == "" || len(in.State) > moduleActionMaxState {
		return ModuleActionResult{}, false
	}
	res := ModuleActionResult{OK: in.OK == nil || *in.OK, Text: clip(in.Text, moduleActionMaxText)}
	if len(in.Buttons) > 0 {
		pv := pageCheck{man: man, noCall: true}
		pv.buttons("buttons", in.Buttons, pageMaxButtons)
		if pv.problem != "" {
			return ModuleActionResult{}, false
		}
		res.Buttons = in.Buttons
	}
	if len(in.State) > 0 && string(in.State) != "null" {
		res.State = stateLine(in.State)
	}
	return res, true
}

// finishAction logs an action's run and counts it; unlike a queued event, a failed action is not retried and does not
// count towards pausing the module (a resident pressing a broken button must not pause it for everyone).
func (r *ModuleRuntime) finishAction(ctx context.Context, run *moduleRun, runErr error, d time.Duration) {
	code := errorCode(runErr)
	if code == "timeout" || code == "internal" {
		r.drop(run.mod.Code)
	}
	ms := float64(d.Microseconds()) / 1000
	attrs := map[string]any{"event": run.ev.Kind, "duration_ms": ms, "host_calls": run.calls}
	result := "ok"
	if runErr != nil {
		result = code
		attrs["error"] = code
		msg := run.ev.Kind + " failed: " + runErr.Error()
		if code == "timeout" {
			msg = fmt.Sprintf("%s ran out of time (%s)", run.ev.Kind, r.limits().Timeout)
		}
		run.add("error", msg, attrs)
	} else {
		run.add("info", fmt.Sprintf("%s answered in %.1f ms", run.ev.Kind, ms), attrs)
	}
	if err := r.R.InstalledModules.AddLog(ctx, run.logs); err != nil {
		r.Log.Warn("writing a module log failed", "module", run.mod.Code, "err", err)
	}
	r.Log.Info("module action", "module", run.mod.Code, "event", run.ev.Kind, "run", run.id, "duration_ms", ms, "result", result)
	r.m.run(ctx, run.mod.Code, eventKind(run.ev.Kind), result, d)
	if runErr != nil {
		run.traceStep(ctx, TraceFailed, runErr, d)
		run.traceChildren(ctx, true)
	}
	r.finishCalls(ctx, run, runErr != nil)
}
