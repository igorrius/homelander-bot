package domain

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// ErrPollClosed says the poll is not open (any more) for votes; it is an ErrConflict.
var ErrPollClosed = fmt.Errorf("poll_closed: %w", ErrConflict)

// PollState is where a poll is in its life.
type PollState string

// Poll states.
const (
	PollDraft     PollState = "draft"
	PollOpen      PollState = "open"
	PollClosed    PollState = "closed"
	PollCancelled PollState = "cancelled"
)

// CountMode says what one vote stands for.
type CountMode string

// Count modes.
const (
	CountApartment CountMode = "apartment" // one apartment = one vote
	CountPerson    CountMode = "person"    // one person = one vote
)

// RuleBase is what a decision rule's percentage is taken of.
type RuleBase string

// Decision rule bases.
const (
	RuleOfEligible RuleBase = "eligible" // all units that may vote
	RuleOfCast     RuleBase = "cast"     // the units that voted
)

// Poll is a question residents vote on. Standard polls carry the option keys
// "for" and "against", translated when shown.
type Poll struct {
	ID          int64
	Question    string
	Description string
	Standard    bool
	Options     []PollOption
	Multiple    bool
	MaxChoices  int // 0 = no limit (multiple choice only)
	HouseIDs    []int64
	// EntranceIDs limit the poll to these entrances' residents too (with HouseIDs: either).
	EntranceIDs []int64
	StatusIDs   []int64
	// PremiseTypes are the premise types that vote in apartment mode.
	PremiseTypes []PremiseType
	LabelIDs     []int64
	Count        CountMode
	EndsAt       time.Time
	LiveResults  bool
	OpenVote     bool
	ShowOnSite   bool
	// RuleOption is the option a decision rule is about; nil = no rule.
	RuleOption   *int
	RulePercent  int
	RuleBase     RuleBase
	State        PollState
	PublishedAt  *time.Time
	ClosedAt     *time.Time
	CancelReason string
	Result       *PollResult // frozen at closing
	// Dirty says votes changed since the chats' messages were last edited.
	Dirty      bool
	RemindedAt *time.Time
	EditedAt   *time.Time
	CreatedBy  *int64
	UpdatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// PollOption is one answer of a poll.
type PollOption struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// PollResult is the tally of a poll.
type PollResult struct {
	Counts   []int `json:"counts"`
	Cast     int   `json:"cast"`
	Eligible int   `json:"eligible"`
	Passed   *bool `json:"passed,omitempty"`
}

// PollUnit is what votes: a premise in apartment mode, a person in person mode.
type PollUnit struct {
	PremiseID int64
	UserID    int64
}

// Key is the unit's stored form: "p<premise>" or "u<user>".
func (u PollUnit) Key() string {
	if u.UserID != 0 {
		return "u" + strconv.FormatInt(u.UserID, 10)
	}
	return "p" + strconv.FormatInt(u.PremiseID, 10)
}

// EligibleUnit is a unit that could vote in a poll and the premise it counts
// in: its own premise, or a person's first residency in the poll's scope (0
// when unknown).
type EligibleUnit struct {
	Unit      PollUnit
	PremiseID int64
}

var errBadUnit = errors.New("bad poll unit")

// ParsePollUnit reads a key made by PollUnit.Key.
func ParsePollUnit(s string) (PollUnit, error) {
	if len(s) < 2 {
		return PollUnit{}, errBadUnit
	}
	n, err := strconv.ParseInt(s[1:], 10, 64)
	if err != nil || n <= 0 || strconv.FormatInt(n, 10) != s[1:] {
		return PollUnit{}, errBadUnit
	}
	switch s[0] {
	case 'u':
		return PollUnit{UserID: n}, nil
	case 'p':
		return PollUnit{PremiseID: n}, nil
	}
	return PollUnit{}, errBadUnit
}

// legacyUnit matches a unit key from before the premises register: "h<house>a<apartment>".
var legacyUnit = regexp.MustCompile(`^h[1-9][0-9]*a[1-9][0-9]*$`)

// Ballot is a unit's current vote. Mask bit i is option i; Version grows with
// every change, so a stale press can be told from a fresh one.
type Ballot struct {
	PollID  int64
	Unit    PollUnit
	Mask    uint16
	CastBy  int64
	Via     string // "telegram", "cabinet"
	Version int
	CastAt  time.Time
}

// BallotChange is one cast or change of a ballot (From 0 = first cast).
type BallotChange struct {
	ID     int64
	PollID int64
	Unit   PollUnit
	From   uint16
	To     uint16
	By     int64
	Via    string
	At     time.Time
}

// Poll message kinds.
const (
	PollMsgBallot       = "ballot"
	PollMsgAnnouncement = "announcement"
)

// PollMessage is a message the bot sent for a poll: a private ballot or a
// chat announcement, kept so it can be edited later.
type PollMessage struct {
	ID         int64
	PollID     int64
	Kind       string
	UserID     *int64
	Unit       string // the ballot's unit key; "" for a unit chooser or an announcement
	Messenger  string
	To         Destination
	MessageID  string
	Superseded bool // a newer ballot was sent to the same person
	CreatedAt  time.Time
}

// PollRepo stores polls, their ballots and messages.
type PollRepo interface {
	Create(ctx context.Context, p *Poll) error
	Update(ctx context.Context, p *Poll) error
	Get(ctx context.Context, id int64) (Poll, error)
	// List returns polls in the given states (all when empty), newest first, and their number.
	List(ctx context.Context, states []PollState, limit, offset int) ([]Poll, int, error)
	// Due returns open polls whose end has come.
	Due(ctx context.Context, now time.Time) ([]Poll, error)
	Open(ctx context.Context) ([]Poll, error)
	Delete(ctx context.Context, id int64) error
	// Ballot returns a unit's ballot; ErrNotFound when it has not voted.
	Ballot(ctx context.Context, pollID int64, unit string) (Ballot, error)
	Ballots(ctx context.Context, pollID int64) ([]Ballot, error)
	// PutBallot inserts (seenVersion 0) or updates a ballot whose stored
	// version is seenVersion, and sets b.Version; ErrConflict otherwise.
	PutBallot(ctx context.Context, b *Ballot, seenVersion int) error
	AddChange(ctx context.Context, c *BallotChange) error
	// Changes returns the history of one unit ("" = all units), oldest first.
	Changes(ctx context.Context, pollID int64, unit string) ([]BallotChange, error)
	AddMessage(ctx context.Context, m *PollMessage) error
	// Messages returns a poll's messages of a kind ("" = all), by id.
	Messages(ctx context.Context, pollID int64, kind string) ([]PollMessage, error)
	// SupersedeBallots marks a person's ballot messages of a poll as old.
	SupersedeBallots(ctx context.Context, pollID, userID int64) error
	// BallotMessage returns a person's ballot message by its id; ErrNotFound when there is none.
	BallotMessage(ctx context.Context, pollID, userID int64, messageID string) (PollMessage, error)
	// SetMessageUnit records which unit a person's ballot message now shows.
	SetMessageUnit(ctx context.Context, pollID, userID int64, messageID, unit string) error
	// KeepEligible stores the units that could vote in a poll at its closing
	// (replacing any stored before) and marks them kept.
	KeepEligible(ctx context.Context, pollID int64, units []EligibleUnit) error
	// KeptEligible returns the stored units; kept is false for a poll closed
	// before they were stored. ErrNotFound for an unknown poll.
	KeptEligible(ctx context.Context, pollID int64) (units []EligibleUnit, kept bool, err error)
}
