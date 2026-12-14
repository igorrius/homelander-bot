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
// guarded by one of its access settings (#235). The core shows them only to the people allowed, checks access again on
// every call before the module runs, and gives the module an action:<name> event with the caller's user id; the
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
	// Access is the key of the access setting (#235) naming who may call it; nobody chosen: nobody. An action has
	// either Access or Permission.
	Access string `json:"access,omitempty"`
	// Permission is the short key of one of the module's own permissions: whoever holds it may call the action.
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
		switch {
		case a.Access != "" && a.Permission != "":
			v.add(f+".permission", "access_and_permission")
		case a.Permission != "":
			if _, ok := m.RolePermission(a.Permission); !ok {
				v.add(f+".permission", "unknown_permission")
			}
		case !slices.ContainsFunc(m.Settings.Fields, func(s ModuleSettingField) bool { return s.Key == a.Access && s.Type == SettingAccess }):
			v.add(f+".access", "no_access_setting")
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
}

// ActionsFor lists the actions a person may use now: of running modules, not switched off, and guarded by a module
// permission they hold or by an access setting naming a label they carry, in module and manifest order.
func (r *ModuleRuntime) ActionsFor(ctx context.Context, userID int64) ([]ModuleActionView, error) {
	out := []ModuleActionView{}
	u, err := r.presser(ctx, userID)
	if err != nil || u.Status != StatusActive {
		return out, err
	}
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	var have []int64 // the person's labels, read once the first access-guarded action asks
	haveRead := false
	for _, m := range mods {
		if !m.Running() || len(m.Manifest.Actions) == 0 {
			continue
		}
		var views []ModuleActionView
		for _, a := range m.Manifest.Actions {
			if m.ActionOff(a.Name) {
				continue
			}
			if a.Permission == "" && !haveRead {
				if have, err = accessLabelsOf(ctx, r.R, u.ID); err != nil {
					return nil, err
				}
				haveRead = true
			}
			if !actionAllowed(m, a, u, have) {
				continue
			}
			views = append(views, ModuleActionView{Module: m.Code, ModuleName: m.Manifest.Name, Name: a.Name, Label: a.Label,
				Description: a.Description, Confirm: a.Confirm})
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

// mayRun says whether a person may call a module's action: one guarded by a permission, whoever holds the module's
// permission (an Administrator holds them all); one guarded by an access setting, an active person carrying one of
// the labels it names (as before module permissions).
func (r *ModuleRuntime) mayRun(ctx context.Context, m InstalledModule, a ModuleAction, u User) (bool, error) {
	var have []int64
	if a.Permission == "" && u.Status == StatusActive {
		var err error
		if have, err = accessLabelsOf(ctx, r.R, u.ID); err != nil {
			return false, err
		}
	}
	return actionAllowed(m, a, u, have), nil
}

// actionAllowed is mayRun with the person's labels at hand (have; read only for an access-guarded action).
func actionAllowed(m InstalledModule, a ModuleAction, u User, have []int64) bool {
	if a.Permission != "" {
		return u.Can(ModulePermission(m.Code, a.Permission))
	}
	if u.Status != StatusActive {
		return false
	}
	labels := m.AccessLabels(a.Access)
	return slices.ContainsFunc(have, func(id int64) bool { return slices.Contains(labels, id) })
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
		guard := "access:" + a.Access
		if a.Permission != "" {
			guard = "permission:" + a.Permission
		}
		out = append(out, a.Name+"\x00"+guard)
	}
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
	u, err := r.presser(ctx, userID)
	if err != nil {
		return ModuleActionResult{}, err
	}
	allowed, err := r.mayRun(ctx, m, a, u)
	if err != nil {
		return ModuleActionResult{}, err
	}
	if !allowed {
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
	if m.Manifest.Stock.Read {
		if payload["premises"], err = r.callerPremises(ctx, userID); err != nil {
			return ModuleActionResult{}, err
		}
	}
	res, err := r.runAction(ctx, m, ModuleEventAction+name, payload)
	if err != nil {
		return res, err
	}
	result := res.Error
	switch {
	case result != "":
	case res.OK:
		result = "ok"
	default:
		result = "not_ok"
	}
	r.actionOutcome(ctx, m, name, result)
	return refuse(result, nil, res)
}

// runAction runs an action event at once, outside the queue, and reads the module's answer.
func (r *ModuleRuntime) runAction(ctx context.Context, m InstalledModule, kind string, payload map[string]any) (ModuleActionResult, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return ModuleActionResult{}, err
	}
	now := r.Now()
	ev := QueuedModuleEvent{Module: m.Code, Kind: kind, Payload: body, CreatedAt: now}
	run := &moduleRun{rt: r, mod: m, ev: ev, id: newRunID()}
	event, err := json.Marshal(map[string]any{"type": kind, "id": 0, "at": now.UTC().Format(time.RFC3339Nano), "attempt": 1,
		"hops": 0, "data": ev.Payload})
	if err != nil {
		return ModuleActionResult{}, err
	}
	var out json.RawMessage
	start := time.Now()
	runErr := r.R.Tx.InTx(context.WithValue(ctx, runKey{}, run), func(ctx context.Context) error {
		ctx = withModuleHops(ctx, 1)
		slot, err := r.slot(ctx, m)
		if err != nil {
			return err
		}
		slot.mu.Lock()
		defer slot.mu.Unlock()
		slot.run.Store(run)
		defer slot.run.Store(nil)
		out, err = slot.inst.Call(ctx, "on_event", event)
		if err != nil {
			return err
		}
		res, ok := parseActionResult(out)
		if !ok {
			return fmt.Errorf("%s returned %s: an action answers {ok?, text, state?}", kind, clip(string(out), 200))
		}
		out, _ = json.Marshal(res)
		return nil
	})
	if runErr == nil && run.sends > 0 && !m.Shadow {
		r.wakeSends()
	}
	r.finishAction(ctx, run, runErr, time.Since(start))
	if runErr != nil {
		if errorCode(runErr) == "timeout" {
			return ModuleActionResult{Error: "timeout"}, nil
		}
		return ModuleActionResult{Error: "failed"}, nil
	}
	var res ModuleActionResult
	_ = json.Unmarshal(out, &res)
	return res, nil
}

// parseActionResult reads what on_event returned for an action: {ok?, text, state?}, or a bare string as the text.
func parseActionResult(raw json.RawMessage) (ModuleActionResult, bool) {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		s = strings.TrimSpace(s)
		return ModuleActionResult{OK: true, Text: clip(s, moduleActionMaxText)}, s != ""
	}
	var in struct {
		OK    *bool           `json:"ok"`
		Text  string          `json:"text"`
		State json.RawMessage `json:"state"`
	}
	if json.Unmarshal(raw, &in) != nil || strings.TrimSpace(in.Text) == "" || len(in.State) > moduleActionMaxState {
		return ModuleActionResult{}, false
	}
	res := ModuleActionResult{OK: in.OK == nil || *in.OK, Text: clip(in.Text, moduleActionMaxText)}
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
}
