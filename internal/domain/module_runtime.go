package domain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/obs"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// ModuleRuntime runs installed modules: it installs them, queues the events
// they listen to in SQLite and delivers each to the module's on_event in a
// sandbox (package modrt), one at a time, serving its host API calls.
//
// One run is one transaction: the event leaves the queue together with
// everything the module wrote, so a failed run leaves no trace but its log
// and is tried again (three retries, then the event fails for good). After
// MaxFailures failed runs in a row the module is paused and admins are told.
type ModuleRuntime struct {
	R        Repos
	Now      Clock
	Engine   *modrt.Engine
	Data     *DataService
	Modules  *ModuleService // the built-in modules, whose codes are taken
	Notifier *Notifier      // nil: admins are not told about a pause
	// Admitters let modules approve join requests and invite people, by
	// messenger type (#328); nil: modules cannot.
	Admitters map[string]ChatAdmitter
	// Vehicles serves vehicles.lookup and vehicles.call (#344); nil: modules cannot.
	Vehicles *VehicleService
	// Requests serves requests.* (#445); nil: modules cannot.
	Requests *RequestService
	// OnTopic is told of every topic a module or the core published, once it is saved (rules open requests from them);
	// nil: nobody.
	OnTopic func(ctx context.Context, topic string, payload json.RawMessage, hops int) error
	// Fields serves fields.* (#382); nil: modules cannot.
	Fields *FieldService
	// Files is the file store behind form files, page files, files.* and messages with files (#499); nil: modules
	// have no files.
	Files *FileService
	// Bus gets a ModuleTopicEvent for each event on a topic residents may
	// follow, once the run is saved; nil: none.
	Bus  *bus.Bus
	I18n Translator
	// DefaultLocale is the site's language, for admins without one.
	DefaultLocale func(ctx context.Context) string
	PublicURL     string
	// MenuChanged is called when the bot's command menu may change: a module offering residents actions was installed
	// or the last one removed. nil: nothing to refresh.
	MenuChanged func()
	Log         *slog.Logger
	// Random serves random(); nil: math/rand.
	Random func() float64
	// Limits are each module's technical guards (time, memory).
	Limits modrt.Limits
	// MaxFailures pauses a module after this many failed runs in a row (default 10).
	MaxFailures int
	// Tick is how often Run looks for due events without being woken (default 1 s).
	Tick time.Duration
	// Location is where schedule events are read (nil: the server's TZ).
	Location *time.Location
	// HTTP makes the modules' http.fetch requests (nil: a direct client
	// that refuses every address that is not public).
	HTTP     *http.Client
	httpOnce sync.Once
	// LocalHTTP makes requests to the local network addresses an admin
	// allowed (nil: a direct client that refuses every other address).
	LocalHTTP *http.Client
	localOnce sync.Once
	sendOnce  sync.Once
	sendWake  chan struct{}

	mu    sync.Mutex
	insts map[string]*moduleSlot
	codes atomic.Pointer[[]string]
	once  sync.Once
	wake  chan struct{}

	m       *moduleInstruments
	backlog atomic.Int64
	oldest  atomic.Int64 // unix seconds of the oldest pending event, 0: none
	// scheduled is the minute (unix seconds) Schedule last looked at.
	scheduled atomic.Int64
	sendRate  moduleSendRate
	// privateRate counts msg.send_premise calls per module and hour.
	privateRate modulePrivateRate
	cooldowns   actionCooldowns
	actionFails actionFailures
	// actionLimits are the core-wide limits of action calls (#239).
	actionLimits *ratelimit.Limiter
	actionOnce   sync.Once
	// withActions says whether an installed module offers residents actions: the bot's /services is in its menu.
	withActions atomic.Bool
}

// moduleSlot is a module's loaded instance and the run it serves now.
type moduleSlot struct {
	// mu keeps one run at a time on the instance: a resident's action runs beside the queue.
	mu      sync.Mutex
	version string
	updated time.Time
	inst    *modrt.Instance
	run     atomic.Pointer[moduleRun]
}

// Module guards and timings.
const (
	moduleMaxSource   = 512 << 10
	moduleRetries     = 3
	moduleBatch       = 20
	moduleLogKeep     = 10000
	moduleLogMaxAge   = 7 * 24 * time.Hour
	moduleFailedKeep  = 7 * 24 * time.Hour
	moduleMaxFailures = 10
)

var moduleBackoff = []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute}

func (r *ModuleRuntime) maxFailures() int {
	if r.MaxFailures > 0 {
		return r.MaxFailures
	}
	return moduleMaxFailures
}

// Refresh reloads the codes of installed modules and of removed ones whose
// data waits (call it at startup).
func (r *ModuleRuntime) Refresh(ctx context.Context) error {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return err
	}
	removed, err := r.R.InstalledModules.RemovalList(ctx)
	if err != nil {
		return err
	}
	codes := make([]string, 0, len(mods)+len(removed))
	for _, m := range mods {
		codes = append(codes, m.Code)
	}
	for _, m := range removed {
		codes = append(codes, m.Code)
	}
	r.codes.Store(&codes)
	actions := slices.ContainsFunc(mods, func(m InstalledModule) bool {
		return len(m.Manifest.Actions) > 0 || slices.ContainsFunc(m.Manifest.Pages, func(p ModulePage) bool { return p.On(PageSurfaceBot) })
	})
	if r.withActions.Swap(actions) != actions && r.MenuChanged != nil {
		r.MenuChanged()
	}
	return nil
}

// Reserved reports whether key lies under the prefix of an installed module,
// which only that module may write, or of a removed one whose data waits.
func (r *ModuleRuntime) Reserved(key string) bool {
	if r == nil {
		return false
	}
	p := r.codes.Load()
	if p == nil {
		return false
	}
	for _, c := range *p {
		if strings.HasPrefix(key, c+".") {
			return true
		}
	}
	return false
}

func (r *ModuleRuntime) builtinCodes() []string {
	if r.Modules == nil {
		return nil
	}
	out := make([]string, 0, len(r.Modules.Defs))
	for _, d := range r.Modules.Defs {
		out = append(out, d.Code)
	}
	return out
}

// Get returns an installed module.
func (r *ModuleRuntime) Get(ctx context.Context, code string) (InstalledModule, error) {
	return r.R.InstalledModules.Get(ctx, code)
}

// List returns every installed module.
func (r *ModuleRuntime) List(ctx context.Context) ([]InstalledModule, error) {
	return r.R.InstalledModules.List(ctx)
}

// Logs returns a module's log, newest first.
func (r *ModuleRuntime) Logs(ctx context.Context, code string, before int64, limit int) ([]ModuleLogEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	return r.R.InstalledModules.Logs(ctx, code, before, limit)
}

// Check validates a manifest and its source without installing: the manifest
// on its own and against the data space, and that the source loads and
// exports on_event. Top-level code runs, but host calls there are refused.
func (r *ModuleRuntime) Check(ctx context.Context, m ModuleManifest, source string) error {
	if err := m.Validate(r.builtinCodes()); err != nil {
		return err
	}
	if err := r.checkPageCommands(ctx, m); err != nil {
		return err
	}
	if err := r.checkMessageCommands(ctx, m); err != nil {
		return err
	}
	items, err := r.R.Data.List(ctx)
	if err != nil {
		return err
	}
	for _, it := range items {
		if strings.HasPrefix(it.Key, m.Code+".") && it.Owner != ModuleOwner(m.Code) {
			return &ValidationError{Fields: map[string]string{"code": "prefix_taken"}, Details: map[string]string{"key": it.Key}}
		}
	}
	if len(source) > moduleMaxSource {
		return &ValidationError{Fields: map[string]string{"source": "too_long"}}
	}
	refuse := func(context.Context, string, json.RawMessage) (json.RawMessage, error) {
		return nil, modrt.Refuse("not_in_event", "host calls work only while handling an event")
	}
	inst, err := r.Engine.Load(ctx, source, refuse, nil, r.Limits)
	if err != nil {
		var js *modrt.JSError
		switch {
		case errors.As(err, &js):
			return &ValidationError{Fields: map[string]string{"source": "error"}, Details: map[string]string{"message": maskText(js.Message, nil)}}
		case errors.Is(err, modrt.ErrTimeout):
			return &ValidationError{Fields: map[string]string{"source": "timeout"}}
		}
		return err
	}
	defer inst.Close()
	if !inst.Has("on_event") {
		return &ValidationError{Fields: map[string]string{"source": "no_on_event"}}
	}
	return nil
}

// Install installs a module, or a new version of it, turned on. An upgrade
// keeps the module's settings, whether it is on and its shadow mode; a new
// module starts in shadow mode. The module gets an install or upgrade event
// when it listens to one. Every installed version is kept for a rollback.
func (r *ModuleRuntime) Install(ctx context.Context, m ModuleManifest, source string, a Actor) (InstalledModule, error) {
	return r.install(ctx, m, source, a, false)
}

// Rollback installs a version of a module that was installed before, as an
// upgrade from the current one. Settings the old version does not know are
// dropped; ones it requires and lacks get its defaults or refuse the rollback.
func (r *ModuleRuntime) Rollback(ctx context.Context, code, version string, a Actor) (InstalledModule, error) {
	cur, err := r.R.InstalledModules.Get(ctx, code)
	if err != nil {
		return InstalledModule{}, err
	}
	if cur.Version == version {
		return InstalledModule{}, ErrConflict
	}
	v, err := r.R.InstalledModules.VersionGet(ctx, code, version)
	if err != nil {
		return InstalledModule{}, err
	}
	return r.install(ctx, v.Manifest, v.Source, a, true)
}

func (r *ModuleRuntime) install(ctx context.Context, m ModuleManifest, source string, a Actor, rollback bool) (InstalledModule, error) {
	if err := r.Check(ctx, m, source); err != nil {
		return InstalledModule{}, err
	}
	var out InstalledModule
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		now := r.Now()
		out = InstalledModule{Code: m.Code, Version: m.Version, Manifest: m, Source: source, Enabled: true,
			Settings: json.RawMessage("{}"), InstalledBy: a.UserID, InstalledAt: now, UpdatedAt: now, Shadow: true}
		prev, err := r.R.InstalledModules.Get(ctx, m.Code)
		upgrade := err == nil
		switch {
		case upgrade:
			out.Enabled, out.Shadow, out.ShadowLabels = prev.Enabled, prev.Shadow, prev.ShadowLabels
			out.Settings = m.Settings.Keep(prev.Settings)
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := r.R.InstalledModules.Save(ctx, out); err != nil {
			return err
		}
		// A module installed again takes back the data it left.
		if err := r.R.InstalledModules.RemovalDelete(ctx, m.Code); err != nil {
			return err
		}
		if err := r.R.InstalledModules.VersionSave(ctx, ModuleVersion{Code: m.Code, Version: m.Version, Manifest: m, Source: source,
			Hash: ModuleHash(m, source), InstalledBy: a.UserID, InstalledAt: now}); err != nil {
			return err
		}
		details := map[string]any{"version": m.Version}
		action, kind, payload := ActModuleInstalled, ModuleEventInstall, map[string]any{"version": m.Version}
		if upgrade {
			details["previous"] = prev.Version
			kind, payload = ModuleEventUpgrade, map[string]any{"version": m.Version, "previous": prev.Version}
		}
		if rollback {
			action = ActModuleRollback
		}
		if err := r.audit(ctx, a, action, m.Code, details); err != nil {
			return err
		}
		// Roles keep only the permissions this manifest declares (Residents only its ordinary ones), and menus follow
		// its actions (D7).
		if err := pruneModulePerms(ctx, r.R, r.Now, m.Code, m.Permissions, a, StripModuleUpgrade); err != nil {
			return err
		}
		if err := r.menusFollowActions(ctx, actionGuards(prev.Manifest), actionGuards(m)); err != nil {
			return err
		}
		if out.Running() && m.Listens(kind) {
			if err := r.enqueue(ctx, m.Code, kind, payload, 0); err != nil {
				return err
			}
		}
		// ctx holds the finished transaction: Refresh needs a fresh one.
		storage.AfterCommit(ctx, func() { r.drop(m.Code); r.refresh() })
		return nil
	})
	return out, err
}

// SetShadow switches a module's shadow mode: on, its messages go to admins
// privately instead of the groups.
func (r *ModuleRuntime) SetShadow(ctx context.Context, code string, on bool, a Actor) (InstalledModule, error) {
	var out InstalledModule
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		out = m
		if m.Shadow == on {
			return nil
		}
		m.Shadow, m.UpdatedAt = on, r.Now()
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		out = m
		return r.audit(ctx, a, ActModuleShadow, code, map[string]any{"shadow": on})
	})
	return out, err
}

// SetShadowLabels chooses who gets a module's messages in shadow mode: the
// chats, topics and people carrying the labels; none, every active admin.
func (r *ModuleRuntime) SetShadowLabels(ctx context.Context, code string, labels []int64, a Actor) (InstalledModule, error) {
	var out InstalledModule
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(labels))
		seen := map[int64]bool{}
		for _, id := range labels {
			if seen[id] {
				continue
			}
			if _, err := r.R.Labels.Get(ctx, id); err != nil {
				if errors.Is(err, ErrNotFound) {
					return &ValidationError{Fields: map[string]string{"shadowLabels": "unknown_label"}}
				}
				return err
			}
			seen[id] = true
			ids = append(ids, id)
		}
		out = m
		if slices.Equal(m.ShadowLabels, ids) || (len(m.ShadowLabels) == 0 && len(ids) == 0) {
			return nil
		}
		m.ShadowLabels, m.UpdatedAt = ids, r.Now()
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		out = m
		return r.audit(ctx, a, ActModuleShadowTo, code, map[string]any{"labels": ids})
	})
	return out, err
}

// DisabledOwners returns the owners of installed modules that are off and
// of removed ones whose data waits: their data is hidden outside the admin
// panel and MCP (ModuleService.InstalledOff).
func (r *ModuleRuntime) DisabledOwners(ctx context.Context) (map[string]bool, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, m := range mods {
		if !m.Enabled {
			out[ModuleOwner(m.Code)] = true
		}
	}
	removed, err := r.R.InstalledModules.RemovalList(ctx)
	for _, m := range removed {
		out[ModuleOwner(m.Code)] = true
	}
	return out, err
}

// Versions returns a module's installed versions, newest first.
func (r *ModuleRuntime) Versions(ctx context.Context, code string) ([]ModuleVersion, error) {
	return r.R.InstalledModules.VersionList(ctx, code)
}

// SetEnabled turns a module on or off. Turning it off drops its pending
// events; turning it on also lifts a pause.
func (r *ModuleRuntime) SetEnabled(ctx context.Context, code string, on bool, a Actor) (InstalledModule, error) {
	var out InstalledModule
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		was := m.Running()
		m.Enabled, m.UpdatedAt = on, r.Now()
		if on {
			m.PausedAt, m.PauseReason, m.Failures = nil, "", 0
		} else if _, err := r.R.InstalledModules.DropPending(ctx, code); err != nil {
			return err
		}
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		out = m
		if was == on {
			return nil
		}
		action := ActModuleDisabled
		if on {
			action = ActModuleEnabled
		}
		storage.AfterCommit(ctx, func() { r.drop(code) })
		// What the module offers in people's bot menus comes and goes with it (#425).
		if err := r.menusFollowActions(ctx, actionGuards(m.Manifest), nil); err != nil {
			return err
		}
		return r.audit(ctx, a, action, code, nil)
	})
	return out, err
}

// Resume lifts a pause.
func (r *ModuleRuntime) Resume(ctx context.Context, code string, a Actor) (InstalledModule, error) {
	var out InstalledModule
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		if m.PausedAt == nil {
			out = m
			return nil
		}
		m.PausedAt, m.PauseReason, m.Failures, m.UpdatedAt = nil, "", 0, r.Now()
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		out = m
		return r.audit(ctx, a, ActModuleResumed, code, nil)
	})
	return out, err
}

// SaveSettings checks settings against the module's schema, saves them and
// tells the module (settings.changed) when it listens. A secret left out (or
// empty) keeps its saved value; secret values never reach the audit log.
func (r *ModuleRuntime) SaveSettings(ctx context.Context, code string, raw json.RawMessage, a Actor) (json.RawMessage, error) {
	var norm json.RawMessage
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		if norm, err = m.Manifest.Settings.Normalize(m.Manifest.Settings.withSecrets(raw, m.Settings)); err != nil {
			return err
		}
		if err := r.checkPeople(ctx, m, m.Manifest.Settings.Fields, norm); err != nil {
			return err
		}
		m.Settings, m.UpdatedAt = norm, r.Now()
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		var details map[string]any
		_ = json.Unmarshal(norm, &details)
		for _, f := range m.Manifest.Settings.Fields {
			if _, ok := details[f.Key]; ok && f.Type == SettingSecret {
				details[f.Key] = "••••"
			}
		}
		if err := r.audit(ctx, a, ActModuleSettingsSaved, code, details); err != nil {
			return err
		}
		if m.Running() && m.Manifest.Listens(ModuleEventSettingsChanged) {
			return r.enqueue(ctx, code, ModuleEventSettingsChanged, map[string]any{}, 0)
		}
		return nil
	})
	return norm, err
}

func (r *ModuleRuntime) audit(ctx context.Context, a Actor, action, code string, details map[string]any) error {
	return r.R.Audit.Add(ctx, AuditEntry{At: r.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: ModuleTarget(code), Details: a.AuditDetails(details), IP: a.IP})
}

// enqueue queues one event for one module and wakes the worker once the
// transaction commits.
func (r *ModuleRuntime) enqueue(ctx context.Context, code, kind string, payload any, hops int) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	now, from := r.Now(), traceOf(inTrace(ctx))
	if err := r.R.InstalledModules.Enqueue(ctx, &QueuedModuleEvent{Module: code, Kind: kind, Payload: b, Hops: hops,
		Trace: from.Trace, Step: newRunID(), Parent: from.Step, NextAt: now, CreatedAt: now}); err != nil {
		return err
	}
	storage.AfterCommit(ctx, r.Wake)
	return nil
}

// deliver queues an event of this kind for every running module that listens
// to it, except skip; it returns how many got it.
func (r *ModuleRuntime) deliver(ctx context.Context, kind string, payload any, hops int, skip string) (int, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return 0, err
	}
	n, ctx := 0, inTrace(ctx)
	err = r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		for _, m := range mods {
			if m.Code == skip || !m.Running() || !m.Manifest.Listens(kind) {
				continue
			}
			if err := r.enqueue(ctx, m.Code, kind, payload, hops); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

// listeners counts the running modules that listen to kind, except skip.
func (r *ModuleRuntime) listeners(ctx context.Context, kind, skip string) (int, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	n := 0
	for _, m := range mods {
		if m.Code != skip && m.Running() && m.Manifest.Listens(kind) {
			n++
		}
	}
	return n, err
}

// OnDataChanged queues data.changed for the modules that read the key. A
// module does not hear about its own items.
func (r *ModuleRuntime) OnDataChanged(ctx context.Context, e DataChanged) {
	if e.Hops > ModuleMaxHops {
		r.Log.Warn("module event dropped: too many hops", "event", "data.changed", "key", e.Key, "hops", e.Hops)
		return
	}
	payload := map[string]any{"key": e.Key, "op": string(e.Op), "kind": string(e.Kind), "at": e.At.UTC().Format(time.RFC3339Nano)}
	if _, err := r.deliver(withTrace(ctx, e.Trace), ModuleEventDataChanged+e.Key, payload, e.Hops, ModuleOf(e.Owner)); err != nil {
		r.Log.Warn("queueing data.changed for modules failed", "key", e.Key, "err", err)
	}
}

// OnCoreEvent queues an event of a built-in module (such as questionnaire.response) for the modules that listen to
// "bus:<topic>"; the publisher is "core". A module does not hear about what it did itself, and what it caused counts
// as one more hop.
func (r *ModuleRuntime) OnCoreEvent(ctx context.Context, topic string, payload map[string]any) {
	by, hops := actingOf(ctx), 0
	if by.code != "" {
		if hops = by.hops + 1; hops > ModuleMaxHops {
			r.Log.Warn("module event dropped: too many hops", "event", topic, "module", by.code, "hops", hops)
			return
		}
	}
	if _, err := r.deliver(ctx, ModuleEventBus+topic, map[string]any{"topic": topic, "payload": payload, "publisher": "core"}, hops, by.code); err != nil {
		r.Log.Warn("queueing a core event for modules failed", "topic", topic, "err", err)
	}
	if raw, err := json.Marshal(payload); err == nil {
		r.published(ctx, topic, raw, hops)
	}
	if topic == UserActivatedTopic {
		if id, ok := payload["user"].(int64); ok {
			r.joinRequestsAgain(ctx, id)
		}
	}
}

// published tells OnTopic about a topic once the transaction is done.
func (r *ModuleRuntime) published(ctx context.Context, topic string, payload json.RawMessage, hops int) {
	if r.OnTopic == nil {
		return
	}
	storage.AfterCommitCtx(ctx, func(ctx context.Context) {
		if err := r.OnTopic(context.WithoutCancel(ctx), topic, payload, hops); err != nil {
			r.Log.Warn("a rule on a topic failed", "topic", topic, "err", err)
		}
	})
}

// PublishedTopic is a topic an installed module publishes, for people and agents writing rules.
type PublishedTopic struct {
	Topic  string            `json:"topic"`
	Module string            `json:"module"`
	Name   map[string]string `json:"name"`
	// Fields are its payload's fields and their types, as the module declares them.
	Fields ModuleSchema `json:"fields"`
}

// PublishedTopics lists the topics the installed modules publish.
func (r *ModuleRuntime) PublishedTopics(ctx context.Context) ([]PublishedTopic, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []PublishedTopic{}
	for _, m := range mods {
		for _, t := range m.Manifest.Publishes {
			f := t.Schema
			if f == nil {
				f = ModuleSchema{}
			}
			out = append(out, PublishedTopic{Topic: t.Topic, Module: m.Code, Name: m.Manifest.Name, Fields: f})
		}
	}
	return out, nil
}

// OnGroupEvent queues group.message for the modules that listen to it: a
// message in an accepted chat, without who wrote it.
func (r *ModuleRuntime) OnGroupEvent(ctx context.Context, e GroupEvent) {
	r.joinedChat(ctx, e)
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		r.Log.Warn("listing modules failed", "err", err)
		return
	}
	if !slices.ContainsFunc(mods, func(m InstalledModule) bool {
		return m.Running() && m.Manifest.Listens(ModuleEventGroupMessage)
	}) {
		return
	}
	chat, err := r.R.Chats.GetByExternal(ctx, e.Messenger, e.ChatID)
	if err != nil || chat.State != ChatAccepted {
		return
	}
	payload := map[string]any{"chat": chat.ID, "chat_title": chat.Title, "thread": e.ThreadID, "message": e.MessageID,
		"text": e.Text, "kind": e.Kind, "bot": e.FromBot, "at": e.At.UTC().Format(time.RFC3339Nano)}
	body, err := json.Marshal(payload)
	if err != nil {
		r.Log.Warn("queueing group.message for modules failed", "err", err)
		return
	}
	// Who the message is about stays beside the event, for msg.tag_members
	// only: the module never sees it (#329).
	var private json.RawMessage
	if who := groupEventMembers(e); len(who) > 0 {
		if private, err = json.Marshal(groupEventPrivate{Messenger: e.Messenger, Members: who}); err != nil {
			r.Log.Warn("queueing group.message for modules failed", "err", err)
			return
		}
	}
	now := r.Now()
	err = r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		for _, m := range mods {
			if !m.Running() || !m.Manifest.Listens(ModuleEventGroupMessage) {
				continue
			}
			ev := QueuedModuleEvent{Module: m.Code, Kind: ModuleEventGroupMessage, Payload: body, NextAt: now, CreatedAt: now}
			if m.Manifest.Messages.Tag {
				ev.Private = private
			}
			if err := r.R.InstalledModules.Enqueue(ctx, &ev); err != nil {
				return err
			}
		}
		storage.AfterCommit(ctx, r.Wake)
		return nil
	})
	if err != nil {
		r.Log.Warn("queueing group.message for modules failed", "err", err)
	}
}

// groupEventPrivate is what a queued group.message keeps for the core alone:
// whom msg.tag_members may tag.
type groupEventPrivate struct {
	Messenger string          `json:"messenger"`
	Members   []groupEventWho `json:"members"`
}

// groupEventWho is the author of a group message, or someone who joined.
type groupEventWho struct {
	ExternalID string `json:"id"`
	Name       string `json:"name,omitempty"`
	Username   string `json:"username,omitempty"`
	// Tag is the member's tag as the message showed it; TagKnown is false when
	// the message could not say (a join notice).
	Tag      string `json:"tag,omitempty"`
	TagKnown bool   `json:"tag_known,omitempty"`
}

// groupEventMembers is whom a group message is about: the people who joined,
// for a join notice, or its author; never bots or admins posting as the chat.
func groupEventMembers(e GroupEvent) []groupEventWho {
	if e.Kind == "member_joined" {
		var out []groupEventWho
		for _, j := range e.Joined {
			if !j.Bot && j.ExternalID != "" {
				out = append(out, groupEventWho{ExternalID: j.ExternalID, Name: j.Name, Username: j.Username})
			}
		}
		return out
	}
	if e.Kind == "member_left" || e.FromBot || e.AnonymousAdmin || e.FromExternalID == "" {
		return nil
	}
	return []groupEventWho{{ExternalID: e.FromExternalID, Name: e.FromName, Username: e.FromUsername, Tag: e.FromTag, TagKnown: true}}
}

func (r *ModuleRuntime) wakeCh() chan struct{} {
	r.once.Do(func() { r.wake = make(chan struct{}, 1) })
	return r.wake
}

// Wake asks Run to look for events now; it never blocks.
func (r *ModuleRuntime) Wake() {
	select {
	case r.wakeCh() <- struct{}{}:
	default:
	}
}

// Run delivers events until ctx ends and prunes old log lines and failed
// events every hour.
func (r *ModuleRuntime) Run(ctx context.Context) {
	tick := r.Tick
	if tick <= 0 {
		tick = time.Second
	}
	t := time.NewTicker(tick)
	defer t.Stop()
	prune := time.NewTicker(time.Hour)
	defer prune.Stop()
	defer r.closeAll()
	sendsDone := make(chan struct{})
	defer func() { <-sendsDone }()
	go func() {
		defer close(sendsDone)
		r.runSends(ctx, tick)
	}()
	for {
		if _, err := r.Schedule(ctx); err != nil && ctx.Err() == nil {
			r.Log.Warn("module schedules failed", "err", err)
		}
		for {
			n, err := r.RunOnce(ctx)
			if err != nil && ctx.Err() == nil {
				r.Log.Warn("module round failed", "err", err)
			}
			if n < moduleBatch || ctx.Err() != nil {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-r.wakeCh():
		case <-prune.C:
			if err := r.Prune(ctx); err != nil && ctx.Err() == nil {
				r.Log.Warn("module log cleanup failed", "err", err)
			}
		}
	}
}

// Prune drops old log lines and old failed events, and the data of removed
// modules whose time has come.
func (r *ModuleRuntime) Prune(ctx context.Context) error {
	if err := r.pruneRemoved(ctx); err != nil {
		return err
	}
	now := r.Now()
	if _, err := r.R.InstalledModules.PruneLogs(ctx, moduleLogKeep, now.Add(-moduleLogMaxAge)); err != nil {
		return err
	}
	if _, err := r.R.InstalledModules.PruneTrace(ctx, moduleLogKeep, now.Add(-moduleLogMaxAge)); err != nil {
		return err
	}
	_, err := r.R.InstalledModules.PruneFailed(ctx, now.Add(-moduleFailedKeep))
	return err
}

// RunOnce handles the events that are due and returns how many.
func (r *ModuleRuntime) RunOnce(ctx context.Context) (int, error) {
	defer r.countBacklog(ctx)
	due, err := r.R.InstalledModules.Due(ctx, r.Now(), moduleBatch)
	if err != nil {
		return 0, err
	}
	for _, ev := range due {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		if err := r.handle(ctx, ev); err != nil {
			return 0, err
		}
	}
	return len(due), nil
}

func (r *ModuleRuntime) countBacklog(ctx context.Context) {
	n, oldest, err := r.R.InstalledModules.Backlog(ctx)
	if err != nil {
		return
	}
	r.backlog.Store(int64(n))
	if oldest == nil {
		r.oldest.Store(0)
	} else {
		r.oldest.Store(oldest.Unix())
	}
}

// runKey carries the run a host call belongs to.
type runKey struct{}

// moduleRun is one delivery of one event to one module.
type moduleRun struct {
	rt      *ModuleRuntime
	mod     InstalledModule
	ev      QueuedModuleEvent
	id      string
	logs    []ModuleLogEntry
	dropped int
	calls   int
	sent    int  // messages sent in this run
	deleted int  // msg.delete calls in this run
	edited  int  // msg.edit calls in this run
	pinned  int  // msg.pin and msg.unpin calls in this run
	admits  int  // chat.approve, chat.decline and chat.invite calls in this run
	tagged  int  // members msg.tag_members tagged (or would have) in this run
	replay  bool // redoes what earlier events of a module test wrote
	noted   int  // requests.comment and requests.transition calls in this run
	private int  // msg.send_premise calls in this run
	// shadowed counts private messages shown to the shadow recipients in this run.
	shadowed int
	fetches  int // HTTP requests made in this run
	sends    int // requests queued by http.send in this run
	// claim is the submitted form's own uploads while form:<name> runs: its messages may send them, and they become
	// the module's files when the run commits (see formClaim).
	claim *formClaim
	// test is set while module_test runs a draft: writes are recorded and
	// rolled back, key-value state lives in memory.
	test *moduleTest
	// did is what the run changed and sent, for the event trace.
	did []ModuleTraceDid
	// Calls between modules: who called this run, the calls it made, and what the whole chain shares.
	parent   *moduleRun
	children []childRun
	chain    *callChain
	callsOf  map[string]int
	// dry: nothing the run does is kept or reaches outside; blocked is what it needed and did not get.
	dry     bool
	blocked string
}

func newRunID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// handle runs one event. It returns an error only when the queue itself
// failed; a module's failure is recorded on the event and in the log.
func (r *ModuleRuntime) handle(ctx context.Context, ev QueuedModuleEvent) error {
	mod, err := r.R.InstalledModules.Get(ctx, ev.Module)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return r.R.InstalledModules.Done(ctx, ev.ID)
		}
		return err
	}
	if ev.Trace == "" { // queued by an earlier version
		ev.Trace, ev.Step = newRunID(), newRunID()
	}
	run := &moduleRun{rt: r, mod: mod, ev: ev, id: newRunID()}
	if !mod.Running() {
		if ev.Attempts > 0 { // its earlier attempts are in the trace as still retrying
			run.traceStep(ctx, TraceFailed, errors.New("the module was stopped before the next attempt"), 0)
		}
		return r.R.InstalledModules.Done(ctx, ev.ID)
	}
	if ev.Hops > ModuleMaxHops {
		r.Log.Warn("module event dropped: too many hops", "module", mod.Code, "event", ev.Kind, "hops", ev.Hops)
		run.traceStep(ctx, TraceFailed, fmt.Errorf("the event passed %d modules already", ModuleMaxHops), 0)
		return r.R.InstalledModules.Done(ctx, ev.ID)
	}
	event, err := json.Marshal(map[string]any{"type": ev.Kind, "id": ev.ID, "at": ev.CreatedAt.UTC().Format(time.RFC3339Nano),
		"attempt": ev.Attempts + 1, "hops": ev.Hops, "data": ev.Payload})
	if err != nil {
		return err
	}
	start := time.Now()
	runCtx := withTrace(context.WithValue(ctx, runKey{}, run), TraceRef{Trace: ev.Trace, Step: ev.Step})
	runErr := r.R.Tx.InTx(runCtx, func(ctx context.Context) error {
		ctx = withModuleHops(ctx, ev.Hops+1)
		slot, err := r.slot(ctx, mod)
		if err != nil {
			return err
		}
		slot.mu.Lock()
		defer slot.mu.Unlock()
		slot.run.Store(run)
		defer slot.run.Store(nil)
		if _, err := slot.inst.Call(ctx, "on_event", event); err != nil {
			return err
		}
		if err := run.broke(); err != nil {
			return err
		}
		// In the same transaction, so the step is there before anything it caused runs.
		run.traceStep(ctx, TraceOK, nil, time.Since(start))
		run.traceChildren(ctx, false)
		return r.R.InstalledModules.Done(ctx, ev.ID)
	})
	if runErr == nil && run.queuedSends() {
		r.wakeSends()
	}
	return r.finish(ctx, run, runErr, time.Since(start))
}

// slot returns the module's loaded instance, loading it when missing, dead
// or of another version.
func (r *ModuleRuntime) slot(ctx context.Context, m InstalledModule) (*moduleSlot, error) {
	r.mu.Lock()
	s := r.insts[m.Code]
	r.mu.Unlock()
	if s != nil && s.version == m.Version && s.updated.Equal(m.UpdatedAt) && !s.inst.Dead() {
		return s, nil
	}
	if s != nil {
		s.inst.Close()
	}
	s = &moduleSlot{version: m.Version, updated: m.UpdatedAt}
	out := func(level, line string) {
		if run := s.run.Load(); run != nil {
			run.log(level, line, nil)
		}
	}
	if run, _ := ctx.Value(runKey{}).(*moduleRun); run != nil {
		s.run.Store(run) // top-level code's host calls belong to this run
	}
	inst, err := r.Engine.Load(ctx, m.Source, r.host, out, r.Limits)
	s.run.Store(nil)
	if err != nil {
		return nil, fmt.Errorf("load: %w", err)
	}
	s.inst = inst
	r.mu.Lock()
	if r.insts == nil {
		r.insts = map[string]*moduleSlot{}
	}
	r.insts[m.Code] = s
	r.mu.Unlock()
	return s, nil
}

// drop closes a module's instance so the next event loads it afresh.
func (r *ModuleRuntime) drop(code string) {
	r.mu.Lock()
	s := r.insts[code]
	delete(r.insts, code)
	r.mu.Unlock()
	if s != nil && s.inst != nil {
		s.inst.Close()
	}
}

func (r *ModuleRuntime) closeAll() {
	r.mu.Lock()
	insts := r.insts
	r.insts = nil
	r.mu.Unlock()
	for _, s := range insts {
		if s.inst != nil {
			s.inst.Close()
		}
	}
}

// errorCode is the safe name of a run's failure: it goes to stdout and
// metrics, the message only to the module's log.
func errorCode(err error) string {
	var js *modrt.JSError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, modrt.ErrTimeout):
		return "timeout"
	case errors.Is(err, modrt.ErrTooLarge):
		return "too_large"
	case errors.As(err, &js) && strings.HasPrefix(err.Error(), "load: "):
		return "load_error"
	case errors.As(err, &js):
		return "js_error"
	case strings.HasPrefix(err.Error(), "load: "):
		return "load_error"
	}
	return "internal"
}

// finish records a run: its log, metrics and stdout line, and on failure a
// retry or a failed event, and a pause after too many failures in a row.
func (r *ModuleRuntime) finish(ctx context.Context, run *moduleRun, runErr error, d time.Duration) error {
	code := errorCode(runErr)
	if code == "timeout" || code == "internal" {
		r.drop(run.mod.Code)
	}
	ms := float64(d.Microseconds()) / 1000
	attrs := map[string]any{"event": run.ev.Kind, "event_id": run.ev.ID, "attempt": run.ev.Attempts + 1, "duration_ms": ms, "host_calls": run.calls}
	if run.dropped > 0 {
		attrs["log_lines_dropped"] = run.dropped
	}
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
		run.add("info", fmt.Sprintf("%s handled in %.1f ms", run.ev.Kind, ms), attrs)
	}
	if err := r.R.InstalledModules.AddLog(ctx, run.logs); err != nil {
		r.Log.Warn("writing a module log failed", "module", run.mod.Code, "err", err)
	}
	r.Log.Info("module run", "module", run.mod.Code, "event", eventKind(run.ev.Kind), "run", run.id,
		"duration_ms", ms, "result", result)
	r.m.run(ctx, run.mod.Code, eventKind(run.ev.Kind), result, d)
	if runErr != nil {
		state := TraceRetrying
		if run.ev.Attempts+1 > moduleRetries {
			state = TraceFailed
		}
		run.traceStep(ctx, state, runErr, d)
		run.traceChildren(ctx, true)
	}
	r.finishCalls(ctx, run, runErr != nil)

	return r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, run.mod.Code)
		if err != nil {
			return ignoreNotFound(err)
		}
		if runErr == nil {
			if m.Failures == 0 {
				return nil
			}
			m.Failures = 0
			return r.R.InstalledModules.Save(ctx, m)
		}
		attempts := run.ev.Attempts + 1
		if attempts <= moduleRetries {
			err = r.R.InstalledModules.Retry(ctx, run.ev.ID, attempts, r.Now().Add(moduleBackoff[attempts-1]), code)
		} else {
			err = r.R.InstalledModules.Fail(ctx, run.ev.ID, attempts, code)
		}
		if err != nil {
			return ignoreNotFound(err)
		}
		m.Failures++
		if m.Failures < r.maxFailures() || m.PausedAt != nil {
			return r.R.InstalledModules.Save(ctx, m)
		}
		now := r.Now()
		m.PausedAt, m.PauseReason = &now, code
		if err := r.R.InstalledModules.Save(ctx, m); err != nil {
			return err
		}
		if err := r.audit(ctx, ModuleActor(m.Code), ActModulePaused, m.Code, map[string]any{"failures": m.Failures, "error": code}); err != nil {
			return err
		}
		r.Log.Warn("module paused", "module", m.Code, "failures", m.Failures, "error", code)
		return r.tellAdmins(ctx, m, code)
	})
}

func ignoreNotFound(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func (r *ModuleRuntime) limits() modrt.Limits {
	l := r.Limits
	if l.Timeout <= 0 {
		l.Timeout = modrt.DefaultTimeout
	}
	return l
}

// eventKind is an event's kind without its argument: bus, data.changed, install.
func eventKind(kind string) string {
	k, _, _ := strings.Cut(kind, ":")
	return k
}

// ModulesOrigin is the outbox origin of private notices to an admin about modules.
func ModulesOrigin(userID int64) string { return fmt.Sprintf("modules:%d", userID) }

// tellAdmins tells whoever the notification settings choose for module problems that a module was paused.
func (r *ModuleRuntime) tellAdmins(ctx context.Context, m InstalledModule, code string) error {
	if r.Notifier == nil || r.I18n == nil {
		return nil
	}
	return r.Notifier.Notice(ctx, NoticeModules, func(loc string) (OutMessage, error) {
		name := moduleName(m.Manifest.Name, loc, m.Code)
		return OutMessage{Text: r.I18n.T(loc, "bot.modules.paused", map[string]any{"Module": name, "Failures": m.Failures, "Error": code}, nil)}, nil
	}, ModulesOrigin)
}

// moduleInstruments are the runtime's metrics.
type moduleInstruments struct {
	meter    metric.Meter
	runs     metric.Int64Counter
	duration metric.Float64Histogram
	calls    metric.Int64Counter
	sends    metric.Int64Counter

	mu     sync.Mutex
	custom map[string]*customMetric // "<module>/<name>"
}

type customMetric struct {
	counter metric.Float64Counter
	gauge   metric.Float64Gauge
	series  map[string]bool
}

// Instrument makes the runtime's instruments from m: runs by module, event
// and result, how long they took, host calls, the queue and each module's
// memory; modules' own metrics come from it too. Call it before Run.
func (r *ModuleRuntime) Instrument(m metric.Meter) {
	m = obs.Meter(m)
	r.m = &moduleInstruments{meter: m, custom: map[string]*customMetric{},
		runs: obs.Must(m.Int64Counter("homelander.module.runs",
			metric.WithDescription("Module runs by module, event kind and result (ok or an error code)."))),
		duration: obs.Must(m.Float64Histogram("homelander.module.run.duration", metric.WithUnit("s"),
			metric.WithDescription("How long a module takes over one event."), obs.Seconds)),
		calls: obs.Must(m.Int64Counter("homelander.module.host.calls",
			metric.WithDescription("Host API calls by module, function and result (ok, refused, error)."))),
		sends: obs.Must(m.Int64Counter("homelander.module.http.sends",
			metric.WithDescription("Attempts to deliver modules' outgoing requests (http.send) by module and result (sent, retry, failed)."))),
	}
	pending := obs.Must(m.Int64ObservableGauge("homelander.module.events.pending",
		metric.WithDescription("Events waiting in the queue for modules.")))
	age := obs.Must(m.Float64ObservableGauge("homelander.module.events.oldest.age", metric.WithUnit("s"),
		metric.WithDescription("How long the oldest pending module event has waited; 0 when none.")))
	memory := obs.Must(m.Int64ObservableGauge("homelander.module.memory", metric.WithUnit("By"),
		metric.WithDescription("WASM memory of each loaded module.")))
	_, _ = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		o.ObserveInt64(pending, r.backlog.Load())
		if t := r.oldest.Load(); t > 0 {
			o.ObserveFloat64(age, max(0, r.Now().Sub(time.Unix(t, 0)).Seconds()))
		} else {
			o.ObserveFloat64(age, 0)
		}
		r.mu.Lock()
		slots := make(map[string]*moduleSlot, len(r.insts))
		for k, v := range r.insts {
			slots[k] = v
		}
		r.mu.Unlock()
		for code, s := range slots {
			o.ObserveInt64(memory, s.inst.MemoryBytes(), metric.WithAttributes(attribute.String("module", code)))
		}
		return nil
	}, pending, age, memory)
}

func (mi *moduleInstruments) run(ctx context.Context, module, kind, result string, d time.Duration) {
	if mi == nil {
		return
	}
	mi.runs.Add(ctx, 1, metric.WithAttributes(attribute.String("module", module), attribute.String("event", kind),
		attribute.String("result", result)))
	mi.duration.Record(ctx, d.Seconds(), metric.WithAttributes(attribute.String("module", module)))
}

func (mi *moduleInstruments) call(ctx context.Context, module, fn, result string) {
	if mi == nil {
		return
	}
	mi.calls.Add(ctx, 1, metric.WithAttributes(attribute.String("module", module), attribute.String("call", fn),
		attribute.String("result", result)))
}

// checkPageCommands refuses a page command another installed module's page already has: the bot has one menu.
func (r *ModuleRuntime) checkPageCommands(ctx context.Context, m ModuleManifest) error {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return err
	}
	taken := map[string]string{}
	for _, o := range mods {
		if o.Code == m.Code {
			continue
		}
		for _, p := range o.Manifest.Pages {
			if c := p.BotCommand(); c != "" {
				taken[c] = o.Code
			}
		}
	}
	for i, p := range m.Pages {
		if by, ok := taken[p.BotCommand()]; ok {
			return &ValidationError{Fields: map[string]string{"pages." + strconv.Itoa(i) + ".command": "taken"},
				Details: map[string]string{"module": by}}
		}
	}
	return nil
}
