package domain

import (
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Votes of a general meeting (#109): what people answered on paper sheets and at the meeting itself, and the count.

// FileOwnerMeetingVote owns the scans of the sheets in the file store.
const FileOwnerMeetingVote = "meeting-vote"

// How a vote was given.
const (
	BallotSheet   = "sheet"   // a signed paper sheet of the survey
	BallotMeeting = "meeting" // at the meeting itself
)

// Answers, whatever words the sheet uses for them.
const (
	AnswerFor     = "for"
	AnswerAgainst = "against"
	AnswerAbstain = "abstain"
)

// Why a sheet does not count.
const (
	InvalidIncomplete  = "incomplete"   // a question without an answer
	InvalidWords       = "words"        // an answer in other words than the sheet asks for
	InvalidNoSignature = "no_signature" // not signed
	InvalidNotOwner    = "not_owner"    // the person who signed has no right to vote
	InvalidLate        = "late"         // signed outside the days of the survey
	InvalidOther       = "other"        // the note says what
)

// InvalidReasons are the reasons a sheet may be kept without counting.
var InvalidReasons = []string{InvalidIncomplete, InvalidWords, InvalidNoSignature, InvalidNotOwner, InvalidLate, InvalidOther}

// Limits of a ballot.
const (
	MaxBallotShares = 50
	MaxBallotFiles  = 10
	maxBallotText   = 500
	maxBallotName   = 200
	maxOwnersTotal  = 1_000_000
)

// MeetingPremise is a premise that votes.
type MeetingPremise struct {
	ID      int64
	House   string
	Number  string
	Type    PremiseType
	SortKey string
	Area    int64
}

// BallotShare is a part of a premise a ballot votes with. OwnershipID is 0 for an owner who is not in the list of
// voters; OwnerID is 0 when the register has no such owner.
type BallotShare struct {
	OwnershipID int64
	OwnerID     int64
	PremiseID   int64
	OwnerName   string
	House       string
	Number      string
	Type        PremiseType
	Area        int64
	Share       Share
}

func (s BallotShare) weight() *big.Rat {
	return new(big.Rat).Mul(new(big.Rat).SetInt64(s.Area), s.Share.Rat())
}

// Weight is what the share's vote weighs, in hundredths of m².
func (s BallotShare) Weight() int64 { return roundRat(s.weight()) }

// owner tells one voter from another: by the register's id, else by name.
func (s BallotShare) owner() string {
	if s.OwnerID != 0 {
		return "#" + strconv.FormatInt(s.OwnerID, 10)
	}
	return foldName(s.OwnerName)
}

// sameAs reports whether both are the same person's part of the same premise.
func (s BallotShare) sameAs(x BallotShare) bool {
	if s.OwnershipID != 0 && x.OwnershipID != 0 {
		return s.OwnershipID == x.OwnershipID
	}
	return s.PremiseID == x.PremiseID && (s.owner() == x.owner() || foldName(s.OwnerName) == foldName(x.OwnerName))
}

func foldName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// MeetingBallot is what one voter answered.
type MeetingBallot struct {
	ID        int64
	MeetingID int64
	Way       string
	// SignDocID is the electronically signed sheet, 0 for one on paper.
	SignDocID int64
	SignedOn  string // "YYYY-MM-DD", "" when an invalid sheet has no date
	Signer    string // the representative who signed; "" for the owner
	Document  string
	Shares    []BallotShare
	// Answers are by question id.
	Answers     map[int64]string
	Invalid     string // "" or a reason: kept, not counted
	Note        string
	Files       []StoredFile // only the ids in a list of all ballots
	CreatedBy   *int64
	CreatedAt   time.Time
	AnnulledBy  *int64
	AnnulledAt  *time.Time
	AnnulReason string
	// Countersign is the status of the surveyor's signature under an electronic sheet that counts, "" for none (only in
	// the list for the panel).
	Countersign string
}

// Counts reports whether the ballot is in the count.
func (b MeetingBallot) Counts() bool { return b.Invalid == "" && b.AnnulledAt == nil }

// Weight is what the ballot's vote weighs, in hundredths of m².
func (b MeetingBallot) Weight() int64 {
	sum := new(big.Rat)
	for _, s := range b.Shares {
		sum.Add(sum, s.weight())
	}
	return roundRat(sum)
}

// What a question's votes are measured against.
const (
	BaseArea    = "area"    // the area of all premises that vote
	BaseOwners  = "owners"  // all co-owners
	BasePresent = "present" // those who voted on it at the meeting, one owner one vote
)

// Verdicts of a question.
const (
	VerdictAccepted  = "accepted"
	VerdictRejected  = "rejected"  // only once the voting is closed
	VerdictWaiting   = "waiting"   // not enough votes for it yet
	VerdictNoOwners  = "no_owners" // how many co-owners there are is not known
	VerdictWithdrawn = "withdrawn"
)

// QuestionResult is the count of one question. Votes are hundredths of m² when Base is BaseArea, else owners.
type QuestionResult struct {
	QuestionID int64  `json:"questionId"`
	Number     int    `json:"number"`
	Base       string `json:"base"`
	Majority   int    `json:"majority"`
	For        int64  `json:"for"`
	Against    int64  `json:"against"`
	Abstain    int64  `json:"abstain"`
	// Total is what 100 % is; 0 when it is not known.
	Total int64 `json:"total"`
	// Missing is how many votes "for" are still needed to accept the decision.
	Missing int64  `json:"missing"`
	Verdict string `json:"verdict"`
}

// MeetingTurnout sums up who took part.
type MeetingTurnout struct {
	Premises int `json:"premises"`
	// Full and Part are the premises whose whole area voted, and only a part of it.
	Full int   `json:"full"`
	Part int   `json:"part"`
	Area int64 `json:"area"`
	// Voted is the area that voted.
	Voted  int64 `json:"voted"`
	Owners int   `json:"owners"`
	// Sheets and AtMeeting are the ballots that count; NoScan the sheets among them without a scan.
	Sheets    int `json:"sheets"`
	AtMeeting int `json:"atMeeting"`
	NoScan    int `json:"noScan"`
	// Electronic are the sheets among them signed in the cabinet; Checking those signed whose signature is not checked yet.
	Electronic int `json:"electronic"`
	Checking   int `json:"checking"`
	Invalid    int `json:"invalid"`
	Annulled   int `json:"annulled"`
	// Unsigned are the electronic sheets that wait for the surveyor's signature.
	Unsigned int `json:"unsigned"`
}

// MeetingResults is the count of a voting.
type MeetingResults struct {
	Questions []QuestionResult
	Turnout   MeetingTurnout
	// OwnersTotal is how many co-owners there are (0: not known); OwnersKnown says the register covers every premise,
	// so nobody has to enter the number. NeedOwners: a question is measured against it.
	OwnersTotal int64
	OwnersKnown bool
	NeedOwners  bool
}

// Premise turnout.
const (
	TurnoutFull = "full"
	TurnoutPart = "part"
	TurnoutNone = "none"
)

// PremiseTurnout says whether a premise took part, never how it voted.
type PremiseTurnout struct {
	MeetingPremise
	State string
	// Voted is the area that voted.
	Voted int64
}

// questionBase says what q's votes are measured against. The chair and the like are elected by those present.
func questionBase(q MeetingQuestion) string {
	switch {
	case q.Counting == CountByArea:
		return BaseArea
	case q.OnSheet:
		return BaseOwners
	default:
		return BasePresent
	}
}

// countQuestion counts one question. total is what 100 % is for its base (ignored for BasePresent).
func countQuestion(q MeetingQuestion, number int, bs []MeetingBallot, total int64, closed bool) QuestionResult {
	out := QuestionResult{QuestionID: q.ID, Number: number, Base: questionBase(q), Majority: q.Majority, Total: total}
	if q.Withdrawn {
		out.Total, out.Verdict = 0, VerdictWithdrawn
		return out
	}
	sums := map[string]*big.Rat{AnswerFor: new(big.Rat), AnswerAgainst: new(big.Rat), AnswerAbstain: new(big.Rat)}
	if out.Base == BaseArea {
		for _, b := range bs {
			if a := b.Answers[q.ID]; b.Counts() && a != "" {
				for _, s := range b.Shares {
					sums[a].Add(sums[a], s.weight())
				}
			}
		}
	} else {
		// One owner, one vote, whatever number of sheets: the last one signed is their word.
		last := map[string]MeetingBallot{}
		for _, b := range bs {
			if !b.Counts() || b.Answers[q.ID] == "" || len(b.Shares) == 0 {
				continue
			}
			k := b.Shares[0].owner()
			if old, ok := last[k]; !ok || b.SignedOn > old.SignedOn || (b.SignedOn == old.SignedOn && b.ID > old.ID) {
				last[k] = b
			}
		}
		for _, b := range last {
			a := b.Answers[q.ID]
			sums[a].Add(sums[a], big.NewRat(1, 1))
		}
		if out.Base == BasePresent {
			out.Total = int64(len(last))
		}
	}
	out.For, out.Against, out.Abstain = roundRat(sums[AnswerFor]), roundRat(sums[AnswerAgainst]), roundRat(sums[AnswerAbstain])
	if out.Total <= 0 {
		out.Verdict = VerdictWaiting
		switch {
		case out.Base == BaseOwners:
			out.Verdict = VerdictNoOwners
		case closed:
			out.Verdict = VerdictRejected
		}
		return out
	}
	// Accepted: for / total > majority %, compared exactly.
	need := big.NewRat(int64(q.Majority)*out.Total, 100)
	if sums[AnswerFor].Cmp(need) > 0 {
		out.Verdict = VerdictAccepted
		return out
	}
	floor := new(big.Int).Quo(need.Num(), need.Denom()).Int64()
	out.Missing = max(floor+1-out.For, 1)
	out.Verdict = VerdictWaiting
	if closed {
		out.Verdict = VerdictRejected
	}
	return out
}

// votedShares returns the distinct shares that voted on anything, by premise.
func votedShares(bs []MeetingBallot) map[int64][]BallotShare {
	out := map[int64][]BallotShare{}
	for _, b := range bs {
		if !b.Counts() {
			continue
		}
		for _, s := range b.Shares {
			if !slices.ContainsFunc(out[s.PremiseID], s.sameAs) {
				out[s.PremiseID] = append(out[s.PremiseID], s)
			}
		}
	}
	return out
}

// sumShares adds the shares exactly.
func sumShares(ss []BallotShare) *big.Rat {
	sum := new(big.Rat)
	for _, s := range ss {
		sum.Add(sum, s.Share.Rat())
	}
	return sum
}

// premiseTurnout says for each premise whether it took part.
func premiseTurnout(ps []MeetingPremise, bs []MeetingBallot) []PremiseTurnout {
	voted := votedShares(bs)
	one := big.NewRat(1, 1)
	out := make([]PremiseTurnout, 0, len(ps))
	for _, p := range ps {
		x := PremiseTurnout{MeetingPremise: p, State: TurnoutNone}
		if ss := voted[p.ID]; len(ss) > 0 {
			part := sumShares(ss)
			x.State = TurnoutPart
			if part.Cmp(one) >= 0 {
				x.State = TurnoutFull
			}
			x.Voted = roundRat(new(big.Rat).Mul(new(big.Rat).SetInt64(p.Area), part))
		}
		out = append(out, x)
	}
	return out
}

func meetingTurnout(ps []MeetingPremise, area int64, bs []MeetingBallot) MeetingTurnout {
	t := MeetingTurnout{Premises: len(ps), Area: area}
	for _, p := range premiseTurnout(ps, bs) {
		switch p.State {
		case TurnoutFull:
			t.Full++
		case TurnoutPart:
			t.Part++
		}
	}
	owners, sum := map[string]bool{}, new(big.Rat)
	for _, ss := range votedShares(bs) {
		for _, s := range ss {
			owners[s.owner()] = true
			sum.Add(sum, s.weight())
		}
	}
	t.Owners, t.Voted = len(owners), roundRat(sum)
	for _, b := range bs {
		switch {
		case b.AnnulledAt != nil:
			t.Annulled++
		case b.Invalid != "":
			t.Invalid++
		case b.Way == BallotMeeting:
			t.AtMeeting++
		default:
			t.Sheets++
			if b.SignDocID != 0 {
				t.Electronic++
			} else if len(b.Files) == 0 {
				t.NoScan++
			}
		}
	}
	return t
}

// ParseShare reads a share as people write it: "1/2", "½" or "1".
func ParseShare(s string) (Share, bool) { return parseShareText(s) }
