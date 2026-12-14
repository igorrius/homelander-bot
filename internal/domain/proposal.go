package domain

import (
	"context"
	"encoding/json"
	"time"
)

// A Proposal is a change an admin's AI agent asked for that waits for a
// person: deleting something, making data more visible, an Apply of the
// housing stock that removes premises. Whoever holds the permission of its kind
// (ProposalPermission) applies or rejects it in the panel; the agent reads the
// outcome (MCP design §5).
type Proposal struct {
	ID     int64
	Kind   string // e.g. "data.visibility"
	Target string // e.g. "data:house.address"
	// Payload is what to do, in the kind's own JSON.
	Payload json.RawMessage
	// Preview is what applying would do, computed by the server when the
	// proposal was made or last checked; the panel shows it.
	Preview json.RawMessage
	// Summary is one line written by the server (never by the agent), in the
	// community's language.
	Summary string
	// Note is the agent's reason.
	Note      string
	Status    ProposalStatus
	UserID    int64  // the admin behind the agent
	GrantID   int64  // the agent's connection (0 when it is gone)
	Client    string // the agent's name
	Created   time.Time
	Decided   *time.Time
	DecidedBy *int64
	// Comment is the deciding admin's, for the agent to read.
	Comment string
	// Result is what applying did, or why it failed.
	Result json.RawMessage
}

// ProposalStatus is where a proposal is.
type ProposalStatus string

// Proposal statuses.
const (
	ProposalPending    ProposalStatus = "pending"
	ProposalApplied    ProposalStatus = "applied"
	ProposalRejected   ProposalStatus = "rejected"
	ProposalSuperseded ProposalStatus = "superseded" // a newer proposal on the same target replaced it
	ProposalExpired    ProposalStatus = "expired"
	ProposalFailed     ProposalStatus = "failed" // it became impossible
)

// Limits of proposals.
const (
	ProposalTTL        = 14 * 24 * time.Hour
	maxProposalNote    = 500
	maxProposalComment = 500
)

// Audit actions of proposals.
const (
	ActProposalCreated  = "proposal.created"
	ActProposalApplied  = "proposal.applied"
	ActProposalRejected = "proposal.rejected"
)

// ProposalFilter narrows a listing.
type ProposalFilter struct {
	Status  ProposalStatus // "" = any
	UserID  int64          // 0 = any
	GrantID int64          // 0 = any
	// Kinds keeps only these kinds; nil = any, empty = none.
	Kinds  []string
	Limit  int
	Offset int
}

// ProposalRepo stores proposals; they are never deleted.
type ProposalRepo interface {
	Create(ctx context.Context, p *Proposal) error
	Get(ctx context.Context, id int64) (Proposal, error)
	List(ctx context.Context, f ProposalFilter) ([]Proposal, int, error)
	// Update writes status, preview, summary, decision, comment and result.
	Update(ctx context.Context, p Proposal) error
	// PendingFor returns the pending proposals of a kind and target.
	PendingFor(ctx context.Context, kind, target string) ([]Proposal, error)
	// CountPendingPrefix counts the pending proposals of a kind whose target starts with prefix.
	CountPendingPrefix(ctx context.Context, kind, prefix string) (int, error)
	// ExpirePending marks pending proposals created before t as expired.
	ExpirePending(ctx context.Context, before time.Time) (int, error)
	CountPending(ctx context.Context, since time.Time) (int, error)
}

// ProposalKind is what a service plugs in for one kind of proposal.
type ProposalKind struct {
	// Check validates a payload and says what applying it would do now:
	// the preview (JSON) and a one-line summary in lang. An error that makes
	// the proposal impossible is returned as is.
	Check func(ctx context.Context, payload json.RawMessage, lang string) (preview any, summary string, err error)
	// Apply does it as a (the deciding admin) and returns what it did.
	Apply func(ctx context.Context, payload json.RawMessage, a Actor) (result any, err error)
	// Proposed, when set, runs in Propose's transaction after the proposal p is stored, as the agent a: e.g. to
	// alert the administrators of what it asks.
	Proposed func(ctx context.Context, p Proposal, a Actor) error
}
