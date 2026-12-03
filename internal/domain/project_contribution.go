package domain

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// ContributionState is where a contribution stands (§5.2).
type ContributionState string

// Contribution states: a resident's "I contributed" is pending until the Money team confirms or rejects it,
// or the resident withdraws it; a confirmed one may be cancelled with a reason.
const (
	ContribPending   ContributionState = "pending"
	ContribConfirmed ContributionState = "confirmed"
	ContribRejected  ContributionState = "rejected"
	ContribWithdrawn ContributionState = "withdrawn"
	ContribCancelled ContributionState = "cancelled"
)

// ContributionOrigin says who recorded a contribution: a resident from the cabinet, or the team.
type ContributionOrigin string

// Contribution origins.
const (
	OriginResident ContributionOrigin = "resident"
	OriginTeam     ContributionOrigin = "team"
)

// Contribution is money given to a project's collection by a premise or another source (exactly one of
// PremiseID and OtherName). Amount is in minor units; Day is "YYYY-MM-DD".
type Contribution struct {
	ID          int64
	ProjectID   int64
	StageID     int64
	PremiseID   *int64
	OtherName   string
	Amount      int64
	Day         string
	Way         PayWayKind
	Note        string
	State       ContributionState
	Reason      string // why it was rejected or cancelled
	Origin      ContributionOrigin
	CreatedBy   *int64
	ConfirmedBy *int64
	UpdatedBy   *int64
	CreatedAt   time.Time
	DecidedAt   *time.Time
	UpdatedAt   time.Time
}

// ContributionSnapshot is a contribution's fields as one version of its history keeps them.
type ContributionSnapshot struct {
	StageID   int64             `json:"stageId"`
	PremiseID *int64            `json:"premiseId,omitempty"`
	OtherName string            `json:"otherName,omitempty"`
	Amount    int64             `json:"amount"`
	Day       string            `json:"day"`
	Way       PayWayKind        `json:"way"`
	Note      string            `json:"note,omitempty"`
	State     ContributionState `json:"state"`
}

// Snapshot returns the contribution's fields for its history.
func (c Contribution) Snapshot() ContributionSnapshot {
	return ContributionSnapshot{StageID: c.StageID, PremiseID: c.PremiseID, OtherName: c.OtherName, Amount: c.Amount,
		Day: c.Day, Way: c.Way, Note: c.Note, State: c.State}
}

// ContributionEvent is one version of a contribution: what happened, who did it, when and why.
type ContributionEvent struct {
	ID             int64
	ContributionID int64
	At             time.Time
	By             *int64
	Action         string // the audit action without its "contribution." prefix
	Snapshot       ContributionSnapshot
	Reason         string
}

// ContributionFilter narrows a listing of contributions; zero fields do not filter.
type ContributionFilter struct {
	ProjectID int64
	// ProjectIDs keeps only these projects when not nil.
	ProjectIDs []int64
	StageID    int64
	States     []ContributionState
	CreatedBy  int64
	Origin     ContributionOrigin
	// OldestFirst orders by id ascending (the queue); otherwise newest first.
	OldestFirst bool
	Limit       int
	Offset      int
}

// StageSums are a stage's money: confirmed, of which from other sources, and pending (with its count).
type StageSums struct {
	Collected    int64
	OtherSources int64
	Pending      int64
	PendingCount int
}

// OtherSourceSum is the confirmed money of one other source on one stage.
type OtherSourceSum struct {
	StageID int64
	Name    string
	Amount  int64
}

// PremiseStageMoney is one premise's money on one stage: confirmed and pending (the project report, closed level).
type PremiseStageMoney struct {
	PremiseID int64
	StageID   int64
	Confirmed int64
	Pending   int64
}

// ScopeQuery is which premises count for a project (§4.2): its scope and premise types.
type ScopeQuery struct {
	Scope       ProjectScope
	HouseIDs    []int64
	EntranceIDs []int64
	Types       []PremiseType
}

// ScopeOf returns the premises that count for p.
func ScopeOf(p Project) ScopeQuery {
	return ScopeQuery{Scope: p.Scope, HouseIDs: p.HouseIDs, EntranceIDs: p.EntranceIDs, Types: p.PremiseTypes}
}

// ContributionMessage is a team member's bot message about a contribution, kept so a decision can edit it.
type ContributionMessage struct {
	ContributionID int64
	Messenger      string
	To             Destination
	MessageID      string
	UserID         *int64
	CreatedAt      time.Time
}

// ReasonWait is the bot waiting for a team member's reason to reject a contribution.
type ReasonWait struct {
	Messenger      string
	ExternalID     string
	ContributionID int64
	ChatID         string
	MessageID      string
	Until          time.Time
}

// ContributionRepo stores contributions, their history, their bot messages and the bot's reason waits.
type ContributionRepo interface {
	// Create inserts c and sets its ID.
	Create(ctx context.Context, c *Contribution) error
	Update(ctx context.Context, c *Contribution) error
	Get(ctx context.Context, id int64) (Contribution, error)
	// List returns contributions (newest first unless OldestFirst) and their number.
	List(ctx context.Context, f ContributionFilter) ([]Contribution, int, error)
	// AddEvent appends a version to a contribution's history.
	AddEvent(ctx context.Context, e *ContributionEvent) error
	// Events returns a contribution's history, oldest first.
	Events(ctx context.Context, contributionID int64) ([]ContributionEvent, error)
	// Sums returns each stage's money of a project, by stage id (stages without money are absent).
	Sums(ctx context.Context, projectID int64) (map[int64]StageSums, error)
	// OtherSources returns the confirmed money of other sources by stage and name, by name.
	OtherSources(ctx context.Context, projectID int64) ([]OtherSourceSum, error)
	// Contributed counts the premises that count for q with a confirmed contribution to the project:
	// per stage and over the whole project.
	Contributed(ctx context.Context, projectID int64, q ScopeQuery) (map[int64]int, int, error)
	// CountedAmong returns those of premiseIDs that count for q, in the given order.
	CountedAmong(ctx context.Context, q ScopeQuery, premiseIDs []int64) ([]int64, error)
	// CountedAreas returns how many premises that count for q have a total area, and the sum of those areas
	// (hundredths of m²).
	CountedAreas(ctx context.Context, q ScopeQuery) (int, int64, error)
	// PremiseTotals returns the confirmed money of each of the premises to the project (absent: none).
	PremiseTotals(ctx context.Context, projectID int64, premiseIDs []int64) (map[int64]int64, error)
	// Contributors returns the premises with a confirmed contribution to the project.
	Contributors(ctx context.Context, projectID int64) ([]int64, error)
	// CountedPremises returns the ids of the premises that count for q, by id.
	CountedPremises(ctx context.Context, q ScopeQuery) ([]int64, error)
	// PremiseMoney returns each premise's confirmed and pending money per stage of a project (other sources left
	// out), by premise and stage.
	PremiseMoney(ctx context.Context, projectID int64) ([]PremiseStageMoney, error)
	// AnonymizeBy takes a resident off the contributions they entered: who entered them, their notes,
	// and the history's actor and notes. The amounts, days and premises stay for the accounts.
	AnonymizeBy(ctx context.Context, userID int64) error
	// StageInUse reports whether a stage has contributions that are not withdrawn.
	StageInUse(ctx context.Context, stageID int64) (bool, error)
	AddMessage(ctx context.Context, m ContributionMessage) error
	Messages(ctx context.Context, contributionID int64) ([]ContributionMessage, error)
	// SetWait makes w the one wait of its person, replacing an earlier one.
	SetWait(ctx context.Context, w ReasonWait) error
	// Wait returns the person's wait whose time has not passed; ErrNotFound when none.
	Wait(ctx context.Context, messenger, externalID string, now time.Time) (ReasonWait, error)
	DropWait(ctx context.Context, messenger, externalID string) error
}

// Contribution audit actions (§12); the target is the project, the contribution is in the details.
const (
	ActContribSubmitted = "contribution.submitted"
	ActContribWithdrawn = "contribution.withdrawn"
	ActContribRecorded  = "contribution.recorded"
	ActContribConfirmed = "contribution.confirmed"
	ActContribRejected  = "contribution.rejected"
	ActContribUpdated   = "contribution.updated"
	ActContribCancelled = "contribution.cancelled"
)

// ErrNotPending says the contribution was already confirmed, rejected or withdrawn.
var ErrNotPending = fmt.Errorf("contribution_not_pending: %w", ErrConflict)

// ErrNotConfirmed says only a confirmed contribution may be edited or cancelled.
var ErrNotConfirmed = fmt.Errorf("contribution_not_confirmed: %w", ErrConflict)

// ErrCollectionOff says the project has no collection from residents (§4.3): its money is hidden and unchanged.
var ErrCollectionOff = fmt.Errorf("collection_off: %w", ErrConflict)

// moneyOn returns ErrCollectionOff unless p's collection is switched on.
func moneyOn(p Project) error {
	if !p.CollectionOn {
		return ErrCollectionOff
	}
	return nil
}

// ErrProjectHasMoney says a project with confirmed contributions is not deleted: cancel it instead (§4).
var ErrProjectHasMoney = fmt.Errorf("project_has_contributions: %w", ErrConflict)

// ContributionOriginOf is the outbox origin of a bot message about a contribution.
func ContributionOriginOf(id int64) string { return "contribution:" + strconv.FormatInt(id, 10) }
