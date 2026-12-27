package domain

import (
	"context"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/bus"
)

// Events on the core bus (see package bus). Each names itself with a subject
// in NATS style; subscribers are wired in cmd/homelander.

// Subject is group.message.<messenger>.<chat>, such as
// group.message.telegram.-1001234.
func (e GroupEvent) Subject() string {
	return "group.message." + subjectToken(e.Messenger) + "." + subjectToken(e.ChatID)
}

// GroupPublisher puts group messages a messenger adapter reports on the bus.
type GroupPublisher struct{ Bus *bus.Bus }

// OnGroupEvent publishes e and returns at once.
func (p GroupPublisher) OnGroupEvent(_ context.Context, e GroupEvent) { bus.Publish(p.Bus, e) }

// DataOp is what happened to a data item.
type DataOp string

// What happened to a data item: created, updated (its value, description,
// columns or visibility), deleted, or rows of a table changed.
const (
	DataCreated     DataOp = "created"
	DataUpdated     DataOp = "updated"
	DataDeleted     DataOp = "deleted"
	DataRowsChanged DataOp = "rows"
)

// DataChanged is published once a change to a data item is saved.
type DataChanged struct {
	Key        string
	Kind       DataKind
	Owner      string // the module that owns it; empty for admins' items
	Visibility Visibility
	Op         DataOp
	At         time.Time
	// Hops is how many module runs led to the change (0: a person or the
	// core made it); see ModuleMaxHops.
	Hops int
	// Trace is the module run that made the change, for the event trace.
	Trace TraceRef
}

// Subject is data.changed.<key>, such as data.changed.house.address; a
// subscriber to data.changed.house.> would get every key under house.
func (e DataChanged) Subject() string { return "data.changed." + e.Key }

// subjectToken makes s one subject token: the characters NATS gives a
// meaning to become '_'.
func subjectToken(s string) string {
	if s == "" {
		return "_"
	}
	return strings.Map(func(r rune) rune {
		switch r {
		case '.', '*', '>', ' ', '\t', '\r', '\n':
			return '_'
		}
		return r
	}, s)
}
