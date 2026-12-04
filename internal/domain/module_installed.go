package domain

import (
	"context"
	"encoding/json"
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
	ID        int64
	Module    string
	Kind      string // "install", "bus:power.state_changed", "data.changed:house.address", …
	Payload   json.RawMessage
	Hops      int // how many module runs led to it (a loop guard, see ModuleMaxHops)
	Attempts  int
	State     string
	NextAt    time.Time
	LastError string
	CreatedAt time.Time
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
	KVSet(ctx context.Context, module, key string, value json.RawMessage, expires *time.Time) error
	KVDelete(ctx context.Context, module, key string) error
	// KVCount counts the module's keys that have not expired.
	KVCount(ctx context.Context, module string, now time.Time) (int, error)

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

	AddLog(ctx context.Context, entries []ModuleLogEntry) error
	// Logs returns a module's newest lines first, those with an ID below
	// before (0: from the newest).
	Logs(ctx context.Context, module string, before int64, limit int) ([]ModuleLogEntry, error)
	// PruneLogs keeps each module's newest keep lines and drops lines older than t.
	PruneLogs(ctx context.Context, keep int, before time.Time) (int, error)
}

// Audit actions of installed modules (also ActModuleEnabled, ActModuleDisabled
// and ActModuleSettingsSaved).
const (
	ActModuleInstalled = "module.installed"
	ActModulePaused    = "module.paused"
	ActModuleResumed   = "module.resumed"
)
