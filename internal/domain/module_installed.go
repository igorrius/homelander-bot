package domain

import (
	"context"
	"encoding/json"
	"slices"
	"time"
)

// InstalledModule is a module the core runs: JavaScript and its manifest
// (see ModuleManifest), as opposed to the built-in modules in Go (ModuleDef).
type InstalledModule struct {
	Code     string
	Version  string
	Manifest ModuleManifest
	Source   string
	Enabled  bool
	// Settings are what an admin saved, checked against the manifest's schema.
	Settings json.RawMessage
	// Failures counts failed runs in a row; past the limit the module is paused.
	Failures    int
	PausedAt    *time.Time
	PauseReason string
	InstalledBy *int64
	InstalledAt time.Time
	UpdatedAt   time.Time
	// Shadow sends the module's messages to admins privately instead of the
	// groups, until an admin switches it off. New installs start in it.
	Shadow bool
	// ShadowLabels, when set, send the module's shadow-mode messages to the
	// chats, topics and people carrying these labels instead of every admin:
	// admins have different duties and not all of them test every module.
	ShadowLabels []int64
	// ActionsOff are the actions an admin switched off (#239); "*" switches off all of them.
	ActionsOff []string
}

// ActionOff reports whether an admin switched the action off, alone or with all the module's actions.
func (m InstalledModule) ActionOff(name string) bool {
	return slices.Contains(m.ActionsOff, "*") || slices.Contains(m.ActionsOff, name)
}

// ModuleVersion is a version of a module that was installed; an admin can
// roll back to it.
type ModuleVersion struct {
	Code        string
	Version     string
	Manifest    ModuleManifest
	Source      string
	Hash        string
	InstalledBy *int64
	InstalledAt time.Time
}

// Running reports whether the module gets events: on and not paused.
func (m InstalledModule) Running() bool { return m.Enabled && m.PausedAt == nil }

// Module event states in the queue.
const (
	ModuleEventPending = "pending"
	ModuleEventFailed  = "failed"
)

// QueuedModuleEvent is an event waiting in the durable queue for one module.
type QueuedModuleEvent struct {
	ID      int64
	Module  string
	Kind    string // "install", "bus:power.state_changed", "data.changed:house.address", …
	Payload json.RawMessage
	// Private is what the core keeps beside the event and never hands to the
	// module, such as who wrote a group message (see msg.tag_members); empty
	// for most events.
	Private json.RawMessage
	Hops    int // how many module runs led to it (a loop guard, see ModuleMaxHops)
	// Trace, Step and Parent are its place in the event trace: the chain, this delivery, and the one that caused it.
	Trace, Step, Parent string
	Attempts            int
	State               string
	NextAt              time.Time
	LastError           string
	CreatedAt           time.Time
}

// ModuleLogEntry is one line of a module's log.
type ModuleLogEntry struct {
	ID      int64
	Module  string
	At      time.Time
	Level   string // debug, info, warn, error
	RunID   string // ties the lines of one run together; "" outside a run
	Message string
	Attrs   json.RawMessage // a JSON object
}

// InstalledModuleRepo stores installed modules, their state, their event
// queue and their log.
type InstalledModuleRepo interface {
	// Get returns ErrNotFound for an unknown code.
	Get(ctx context.Context, code string) (InstalledModule, error)
	List(ctx context.Context) ([]InstalledModule, error)
	// Save inserts or replaces a module.
	Save(ctx context.Context, m InstalledModule) error

	// KVGet returns ErrNotFound for a missing or expired key.
	KVGet(ctx context.Context, module, key string, now time.Time) (json.RawMessage, error)
	KVSet(ctx context.Context, module, key string, value json.RawMessage, expires *time.Time, at time.Time) error
	// KVList returns the keys that have not expired, without values, in key order: those starting with prefix,
	// after the key after, at most limit.
	KVList(ctx context.Context, module, prefix, after string, limit int, now time.Time) ([]ModuleKVEntry, error)
	// KVEntry returns a key with its value; ErrNotFound for a missing or expired key.
	KVEntry(ctx context.Context, module, key string, now time.Time) (ModuleKVEntry, json.RawMessage, error)
	// KVStats sums up the keys that have not expired.
	KVStats(ctx context.Context, module string, now time.Time) (ModuleKVStats, error)
	KVDelete(ctx context.Context, module, key string) error
	// KVCount counts the module's keys that have not expired.
	KVCount(ctx context.Context, module string, now time.Time) (int, error)

	// SetPageBadge sets the number on a module page's menu item; 0 removes it.
	SetPageBadge(ctx context.Context, module, page string, count int, at time.Time) error
	// PageBadges are the numbers on module pages' menu items, by module and page.
	PageBadges(ctx context.Context) (map[string]map[string]int, error)

	// MemberTag is the tag the core last set for user in chat on the module's behalf; ErrNotFound when none.
	MemberTag(ctx context.Context, module string, chat, user int64) (string, error)
	// SetMemberTag records the tag the core set (or queued) for user in chat on the module's behalf.
	SetMemberTag(ctx context.Context, module string, chat, user int64, tag string, at time.Time) error

	Enqueue(ctx context.Context, e *QueuedModuleEvent) error
	// Due returns pending events whose time has come, oldest first.
	Due(ctx context.Context, now time.Time, limit int) ([]QueuedModuleEvent, error)
	// Done removes a handled event.
	Done(ctx context.Context, id int64) error
	// Retry keeps an event pending for another attempt at next.
	Retry(ctx context.Context, id int64, attempts int, next time.Time, lastErr string) error
	// Fail marks an event failed for good.
	Fail(ctx context.Context, id int64, attempts int, lastErr string) error
	// DropPending removes a module's pending events.
	DropPending(ctx context.Context, module string) (int, error)
	// Backlog counts pending events and returns when the oldest was queued.
	Backlog(ctx context.Context) (int, *time.Time, error)
	// PruneFailed removes failed events queued before t.
	PruneFailed(ctx context.Context, before time.Time) (int, error)
	// ScheduleList returns when each module's schedule events were last
	// looked at, by {code, event}.
	ScheduleList(ctx context.Context) (map[[2]string]time.Time, error)
	// ScheduleSave records when a schedule event was last looked at.
	ScheduleSave(ctx context.Context, code, event string, at time.Time) error

	AddLog(ctx context.Context, entries []ModuleLogEntry) error
	// Logs returns a module's newest lines first, those with an ID below
	// before (0: from the newest).
	Logs(ctx context.Context, module string, before int64, limit int) ([]ModuleLogEntry, error)
	// PruneLogs keeps each module's newest keep lines and drops lines older than t.
	PruneLogs(ctx context.Context, keep int, before time.Time) (int, error)

	// TraceSave writes a step of the event trace, replacing what an earlier attempt of it wrote.
	TraceSave(ctx context.Context, s ModuleTraceStep) error
	// TraceHeads returns the first steps of the chains f picks (ID and Trace only), newest first.
	TraceHeads(ctx context.Context, f ModuleTraceFilter) ([]ModuleTraceStep, error)
	// TraceSteps returns a chain's steps, first first, at most limit.
	TraceSteps(ctx context.Context, trace string, limit int) ([]ModuleTraceStep, error)
	// PruneTrace keeps each module's newest keep steps and drops steps older than t.
	PruneTrace(ctx context.Context, keep int, before time.Time) (int, error)

	// DraftGet returns ErrNotFound for a code without a draft.
	DraftGet(ctx context.Context, code string) (ModuleDraft, error)
	DraftList(ctx context.Context) ([]ModuleDraft, error)
	// DraftSave inserts or replaces a draft.
	DraftSave(ctx context.Context, d ModuleDraft) error
	DraftDelete(ctx context.Context, code string) error

	// VersionSave keeps an installed version (replacing the same version).
	VersionSave(ctx context.Context, v ModuleVersion) error
	// VersionGet returns ErrNotFound for a version never installed.
	VersionGet(ctx context.Context, code, version string) (ModuleVersion, error)
	// VersionList returns a module's versions, newest install first.
	VersionList(ctx context.Context, code string) ([]ModuleVersion, error)

	// Delete removes a module with its state, queue, log, versions and
	// schedules; ErrNotFound for an unknown code.
	Delete(ctx context.Context, code string) error
	// RemovalSave inserts or replaces a removed module's record.
	RemovalSave(ctx context.Context, m ModuleRemoval) error
	// RemovalGet returns ErrNotFound for a code without a record.
	RemovalGet(ctx context.Context, code string) (ModuleRemoval, error)
	RemovalList(ctx context.Context) ([]ModuleRemoval, error)
	RemovalDelete(ctx context.Context, code string) error

	// SendEnqueue saves an outgoing request of a module and sets its ID.
	SendEnqueue(ctx context.Context, s *ModuleSend) error
	// SendDue returns requests whose time has come, of modules that run,
	// oldest first.
	SendDue(ctx context.Context, now time.Time, limit int) ([]ModuleSend, error)
	// SendDone removes a request: delivered or given up.
	SendDone(ctx context.Context, id int64) error
	// SendRetry keeps a request for another attempt at next.
	SendRetry(ctx context.Context, id int64, attempts int, next time.Time, lastErr string) error
	// SendCount counts a module's requests waiting to go.
	SendCount(ctx context.Context, module string) (int, error)

	// LocalNetworkGet returns the local network addresses an admin allowed
	// (none when never saved).
	LocalNetworkGet(ctx context.Context) (ModuleLocalNetwork, error)
	LocalNetworkSave(ctx context.Context, n ModuleLocalNetwork, at time.Time) error
}

// ModuleSend is an outgoing request of a module (http.send, a webhook to
// another system), waiting to be delivered.
type ModuleSend struct {
	ID      int64
	Module  string
	RunID   string // the run that sent it, for the log
	Method  string
	URL     string
	Headers map[string]string
	Body    []byte
	// Sign is the key of the secret setting whose value signs the request
	// ("": not signed).
	Sign      string
	Attempts  int
	NextAt    time.Time
	LastError string
	CreatedAt time.Time
}

// ModuleRemoval is a module an admin removed while it had data of its own:
// the data stays hidden until DeleteAt, then is deleted, unless an admin
// keeps it or installs the module again.
type ModuleRemoval struct {
	Code      string
	Version   string
	Name      map[string]string
	RemovedBy *int64
	RemovedAt time.Time
	DeleteAt  time.Time
}

// ModuleDataGrace is how long a removed module's data waits.
const ModuleDataGrace = 30 * 24 * time.Hour

// ModuleDraft is a module a model is building through MCP: not installed,
// never run outside module_test. One draft per code; for an installed module
// it is the next version.
type ModuleDraft struct {
	Code     string
	Version  string
	Manifest ModuleManifest
	Source   string
	// Hash identifies the manifest and source (ModuleHash).
	Hash string
	// Test is the last module_test of this very draft (nil: not tested).
	Test      *ModuleTestSummary
	UpdatedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ModuleTestSummary is what an admin sees of a draft's last test.
type ModuleTestSummary struct {
	Hash   string    `json:"hash"`
	At     time.Time `json:"at"`
	Passed bool      `json:"passed"`
	// Runs are the scenario's events and how each went ("ok" or an error code).
	Runs []ModuleTestRunSummary `json:"runs"`
	// Actions counts what the module would have done, by host call.
	Actions map[string]int `json:"actions,omitempty"`
}

// ModuleTestRunSummary is one event of a test.
type ModuleTestRunSummary struct {
	Type   string `json:"type"`
	Result string `json:"result"`
	Error  string `json:"error,omitempty"`
}

// Audit actions of installed modules (also ActModuleEnabled, ActModuleDisabled
// and ActModuleSettingsSaved).
const (
	ActModuleInstalled = "module.installed"
	ActModulePaused    = "module.paused"
	ActModuleResumed   = "module.resumed"
	ActModuleDraft     = "module.draft_saved"
	ActModuleRollback  = "module.rolled_back"
	ActModuleShadow    = "module.shadow_changed"
	ActModuleShadowTo  = "module.shadow_labels_changed"
	ActModuleRemoved   = "module.removed"
	// ActModuleDataKept: an admin kept a removed module's data as their own.
	ActModuleDataKept = "module.data_kept"
	// ActModuleDataDeleted: a removed module's data was deleted.
	ActModuleDataDeleted = "module.data_deleted"
)
