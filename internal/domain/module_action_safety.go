package domain

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// Safety of module actions (#239): actions can move physical things (gates, barriers, doors), so every call is in
// the audit log, calls are rate-limited per person and per action beyond the action's own cooldown, an admin can
// switch one action or all of a module's actions off at once, and admins hear when an action keeps failing.

// Audit actions of module actions.
const (
	// ActModuleAction is a person's call of a module action, whatever came of it: the person, the module, the
	// action, the surface and the result.
	ActModuleAction = "module.action"
	// ActModuleCall and ActModuleForm are a person's call button on a module's page and a form they submitted, whatever
	// came of it (module pages).
	ActModuleCall = "module.call"
	ActModuleForm = "module.form"
	// ActModuleActionsOff is an admin switching a module's actions off or on.
	ActModuleActionsOff = "module.actions_off"
)

// Results of an action call in the audit log, besides the module's own ok, not_ok, failed and timeout.
const (
	ActionResultForbidden = "forbidden"
	ActionResultOff       = "off"
	ActionResultCooldown  = "cooldown"
	ActionResultLimited   = "limited"
)

// Core-wide limits of action calls, beyond each action's cooldown.
const (
	actionPerPersonMinute = 20 // one person, all actions
	actionPerActionMinute = 60 // one action, all people
	// actionFailAlert is how many failures of an action in a row make the core tell the admins, once until it works.
	actionFailAlert = 5
)

// actionFailures counts each action's failures in a row.
type actionFailures struct {
	mu   sync.Mutex
	runs map[string]int
}

// add records a call's outcome and reports whether this failure is the one to tell the admins about.
func (f *actionFailures) add(key string, failed bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.runs == nil {
		f.runs = map[string]int{}
	}
	if !failed {
		delete(f.runs, key)
		return false
	}
	f.runs[key]++
	return f.runs[key] == actionFailAlert
}

// SetActionsOff switches a module's actions off (the names given, "message:<name>" for a message action; "*" all of them) and every other one on. A switched
// off action disappears from the bot and the cabinet and is refused.
func (r *ModuleRuntime) SetActionsOff(ctx context.Context, code string, off []string, a Actor) (InstalledModule, error) {
	var out InstalledModule
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		names := []string{}
		for _, n := range off {
			if n != "*" {
				_, ok := m.Manifest.Action(n)
				if msg, isMsg := strings.CutPrefix(n, ModuleEventMessage); isMsg {
					_, ok = m.Manifest.MessageAction(msg)
				}
				if !ok {
					return &ValidationError{Fields: map[string]string{"off": "unknown_action"}}
				}
			}
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		if slices.Contains(names, "*") {
			names = []string{"*"}
		}
		out = m
		if slices.Equal(names, m.ActionsOff) || (len(names) == 0 && len(m.ActionsOff) == 0) {
			return nil
		}
		prev := m.ActionsOff
		m.ActionsOff, m.UpdatedAt = names, r.Now()
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		out = m
		// A switched off action leaves people's bot menus, a switched on one comes back (#425).
		if r.R.Menus != nil {
			if _, err := r.R.Menus.EnqueueAll(ctx); err != nil {
				return err
			}
		}
		return r.audit(ctx, a, ActModuleActionsOff, code, map[string]any{"off": names, "before": orEmpty(prev)})
	})
	return out, err
}

// auditAction records a call of an action, as the person who made it.
func (r *ModuleRuntime) auditAction(ctx context.Context, code, name string, userID int64, surface, result string) error {
	var by *int64
	if userID > 0 {
		by = &userID
	}
	return r.R.Audit.Add(ctx, AuditEntry{At: r.Now(), ActorUserID: by, Action: ActModuleAction, Target: ModuleTarget(code),
		Details: map[string]any{"action": name, "surface": surface, "result": result}})
}

// actionLimited applies the core-wide limits of action calls; true refuses this one.
func (r *ModuleRuntime) actionLimited(code, name string, userID int64) bool {
	l := r.actionRate()
	return !l.Allow("person:"+strconv.FormatInt(userID, 10), actionPerPersonMinute, time.Minute) ||
		!l.Allow("action:"+code+"/"+name, actionPerActionMinute, time.Minute)
}

func (r *ModuleRuntime) actionRate() *ratelimit.Limiter {
	r.actionOnce.Do(func() { r.actionLimits = ratelimit.New(r.Now) })
	return r.actionLimits
}

// actionOutcome tells whoever the notification settings choose for module problems when an action has failed
// actionFailAlert times in a row.
func (r *ModuleRuntime) actionOutcome(ctx context.Context, m InstalledModule, name, result string) {
	failed := result == "failed" || result == "timeout"
	if !r.actionFails.add(m.Code+"/"+name, failed) || r.Notifier == nil || r.I18n == nil {
		return
	}
	err := r.Notifier.Notice(ctx, NoticeModules, func(loc string) (OutMessage, error) {
		label := name
		if a, ok := m.Manifest.Action(name); ok {
			label = moduleName(a.Label, loc, name)
		} else if a, ok := m.Manifest.MessageAction(strings.TrimPrefix(name, ModuleEventMessage)); ok {
			label = moduleName(a.Title, loc, name)
		}
		return OutMessage{Text: r.I18n.T(loc, "bot.modules.actionFailing", map[string]any{"Module": moduleName(m.Manifest.Name, loc, m.Code),
			"Action": label, "Failures": actionFailAlert, "Error": result}, nil)}, nil
	}, ModulesOrigin)
	if err != nil {
		r.Log.Warn("telling admins about a failing action failed", "module", m.Code, "err", err)
	}
}
