package domain

import (
	"context"
	"math/big"
	"slices"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// General meetings of co-owners (#109): the agenda, how it is voted on, the voting sheet and who votes with what
// weight. People vote on the printed sheets and at the meeting itself; meeting_votes.go has the votes and the count.
// meeting_cabinet.go has voting in the cabinet with a signature.

// MeetingsCode is the module's code; it is off by default.
const MeetingsCode = "meetings"

// FileOwnerMeeting owns the files of the questions in the file store.
const FileOwnerMeeting = "meeting"

// Meeting states.
const (
	MeetingDraft     = "draft"
	MeetingOpen      = "open"   // the voting started: nothing on the sheet changes any more
	MeetingClosed    = "closed" // the count is final
	MeetingCancelled = "cancelled"
)

// How a question's votes are counted.
const (
	CountByArea  = "area"  // a vote weighs the premise's area times the owner's share
	CountByOwner = "owner" // every owner has one vote
)

// Sheets of an owner of several premises.
const (
	SheetEach = "each" // a sheet for each premise
	SheetOne  = "one"  // one sheet for all of them
)

// Who sees something during the voting.
const (
	SeenByResidents = "residents"
	SeenByStaff     = "staff"
)

// Limits of a meeting.
const (
	MaxMeetingTitle     = 200
	MaxMeetingText      = 4000
	MaxQuestionTitle    = 500
	MaxQuestionText     = 20000
	MaxMeetingQuestions = 60
	MaxQuestionFiles    = 10
	MaxAnswerWord       = 30
	MaxMeetingFields    = 5
	MinMajority         = 50
	MaxMajority         = 75
	SurveyDaysByLaw     = 45
	maxMeetingReason    = 500
)

// MeetingAnswers are the words a voter answers with. Abstain is "" when there is no third answer.
type MeetingAnswers struct {
	For     string `json:"for"`
	Against string `json:"against"`
	Abstain string `json:"abstain"`
}

// Words are the answers offered, in order.
func (a MeetingAnswers) Words() []string {
	out := []string{a.For, a.Against}
	if a.Abstain != "" {
		out = append(out, a.Abstain)
	}
	return out
}

// Word is the word for an answer.
func (a MeetingAnswers) Word(answer string) string {
	switch answer {
	case AnswerFor:
		return a.For
	case AnswerAgainst:
		return a.Against
	case AnswerAbstain:
		return a.Abstain
	}
	return ""
}

// MeetingSettings are the rules of one voting; the community sets them for each.
type MeetingSettings struct {
	Answers MeetingAnswers `json:"answers"`
	// Sheet is SheetEach or SheetOne.
	Sheet string `json:"sheet"`
	// Revote lets a person sign a new sheet instead of the one they signed.
	Revote bool `json:"revote"`
	// Results and Turnout say who sees the totals, and which premises voted, while the voting runs.
	Results string `json:"results"`
	Turnout string `json:"turnout"`
	// HouseIDs are the houses that vote (empty: every one); Types are the premise types that vote.
	HouseIDs []int64       `json:"houseIds"`
	Types    []PremiseType `json:"types"`
	// FieldIDs are the ownership records' custom fields the sheet prints, such as the register number.
	FieldIDs []int64 `json:"fieldIds"`
	// Trial makes it a rehearsal for the people of LabelIDs only, with invented apartments.
	Trial bool `json:"trial"`
	// Tell is a Tell… value: whom the bot invites and reminds. LabelIDs are the labels of TellLabels or of a trial.
	Tell     string  `json:"tell"`
	LabelIDs []int64 `json:"labelIds"`
}

// MeetingQuestion is a point of the agenda; its number is its place there, from 1.
type MeetingQuestion struct {
	ID         int64
	Title      string
	Resolution string // Markdown
	Counting   string
	// Majority: the decision is made when more than this percent of all votes are for it.
	Majority int
	// OnSheet is false for a question decided at the meeting itself.
	OnSheet bool
	// Withdrawn keeps the question's number and text on the sheet, with a note instead of a vote.
	Withdrawn bool
	Files     []StoredFile
}

// Voted reports whether people answer the question on the sheet.
func (q MeetingQuestion) Voted() bool { return q.OnSheet && !q.Withdrawn }

// Meeting is a general meeting and its voting.
type Meeting struct {
	ID           int64
	Title        string
	Organisation string // as on the sheet, e.g. ОСББ «Сонячне»
	HeldOn       string // "YYYY-MM-DD" or ""
	HeldAt       string // "HH:MM" or ""
	Place        string
	SurveyFrom   string
	SurveyTo     string // the last day, inclusive
	Intro        string // Markdown, printed above the questions
	Surveyor     string // who runs the survey and signs every sheet; "" leaves a line to write on
	State        string
	Settings     MeetingSettings
	Rev          int
	// TotalArea is the area of all voting premises when the voting started; nil before.
	TotalArea *int64
	// VotingPremises is how many premises voted then; nil before.
	VotingPremises *int64
	CreatedBy      *int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	StartedBy      *int64
	StartedAt      *time.Time
	CancelledBy    *int64
	CancelledAt    *time.Time
	CancelReason   string
	ClosedBy       *int64
	ClosedAt       *time.Time
	// OwnersTotal is how many co-owners there are, as the board entered it; nil: not entered.
	OwnersTotal *int64
	// InvitedAt is when the bot invited the voters, RemindedAt when it last reminded those who had not voted.
	InvitedAt  *time.Time
	RemindedAt *time.Time
	Protocol   MeetingProtocol
	Questions  []MeetingQuestion
}

// MeetingField is a value of an ownership record the sheet prints: the field's name and its value.
type MeetingField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// MeetingVoter is one vote: a confirmed owner's share of one premise.
type MeetingVoter struct {
	OwnershipID int64
	OwnerID     int64
	PremiseID   int64
	OwnerName   string
	House       string
	Number      string
	Type        PremiseType
	SortKey     string
	// Area is the premise's, in hundredths of m² (0: not known).
	Area  int64
	Share Share
	// The representative under a checked power of attorney that acts now ("" when none), and its days.
	RepName string
	RepFrom string
	RepTo   string
	Fields  []MeetingField
}

// Weight is the vote's exact weight: area × share, in hundredths of m².
func (v MeetingVoter) Weight() *big.Rat {
	return new(big.Rat).Mul(new(big.Rat).SetInt64(v.Area), v.Share.Rat())
}

// VotersWeight adds the weights exactly and rounds the sum to hundredths of m².
func VotersWeight(vs []MeetingVoter) int64 {
	sum := new(big.Rat)
	for _, v := range vs {
		sum.Add(sum, v.Weight())
	}
	return roundRat(sum)
}

// roundRat rounds a non-negative number to the nearest integer, halves up.
func roundRat(r *big.Rat) int64 {
	n := new(big.Int).Add(new(big.Int).Mul(r.Num(), big.NewInt(2)), r.Denom())
	return n.Quo(n, new(big.Int).Mul(r.Denom(), big.NewInt(2))).Int64()
}

// MeetingRoll sums up who votes.
type MeetingRoll struct {
	// Premises are the premises that vote; Area is theirs, in hundredths of m².
	Premises int
	Area     int64
	// Votes are the confirmed owners' shares, Owners the owners; Weight is what the votes weigh together.
	Votes  int
	Owners int
	Weight int64
	// Confirmed counts the premises with at least one confirmed owner.
	Confirmed int
	// Pending counts the ownership records that wait for a check.
	Pending int
	// NoArea and Over name (up to rollNames each) the premises with no area, and with shares above the whole.
	NoArea      []string
	NoAreaCount int
	Over        []string
	OverCount   int
}

const rollNames = 5

// MeetingIssue is something that keeps a voting from starting (Blocks) or is worth a look. Question is the number of
// the question it is about, 0 for none; Count and Names say more.
type MeetingIssue struct {
	Code     string   `json:"code"`
	Blocks   bool     `json:"blocks"`
	Question int      `json:"question"`
	Count    int      `json:"count"`
	Names    []string `json:"names"`
}

// Issue codes.
const (
	IssueNoOrganisation = "no_organisation"
	IssueNoDate         = "no_date"
	IssueNoSurvey       = "no_survey"
	IssueNoQuestions    = "no_questions"
	IssueNoTitle        = "question_no_title"
	IssueNoResolution   = "question_no_resolution"
	IssuePlaceholder    = "placeholder" // a template's mark left in a text, such as ${apartments}
	IssueNoPremises     = "no_premises"
	IssueNoArea         = "no_area"
	IssueSharesOver     = "shares_over"
	IssueLongSurvey     = "long_survey"
	IssueNoSurveyor     = "no_surveyor"
	IssueUnconfirmed    = "unconfirmed"
	IssuePending        = "pending"
	IssueNoLabels       = "no_labels"    // a trial or the bot's messages go to labels, but none is chosen
	IssueTrialNobody    = "trial_nobody" // nobody has the trial's labels
	IssueSigningOff     = "signing_off"  // no signing in the cabinet: only paper sheets
	IssuePropertyOff    = "property_off" // no register of owners: only paper sheets
)

// MeetingView is a meeting with who votes and what is left to do before it starts.
type MeetingView struct {
	Meeting
	Roll   MeetingRoll
	Issues []MeetingIssue
	// Tell is how many people the bot will invite when a draft starts.
	Tell int
}

// Ready reports whether the voting can start.
func (v MeetingView) Ready() bool {
	return v.State == MeetingDraft && !slices.ContainsFunc(v.Issues, func(i MeetingIssue) bool { return i.Blocks })
}

// MeetingRepo stores the meetings, their questions and voters.
type MeetingRepo interface {
	Create(ctx context.Context, m *Meeting) error
	// Update saves everything but the questions and bumps Rev; ErrConflict when m.Rev is not the stored one.
	Update(ctx context.Context, m *Meeting) error
	Delete(ctx context.Context, id int64) error
	Get(ctx context.Context, id int64) (Meeting, error)
	// List returns every meeting with its questions, newest first.
	List(ctx context.Context) ([]Meeting, error)
	// SaveQuestions makes the agenda exactly this, in order: known ids are updated, others inserted, the missing ones
	// deleted. It sets the new ids and ties each question's Files (by ID).
	SaveQuestions(ctx context.Context, meetingID int64, qs []MeetingQuestion) error
	AddVoters(ctx context.Context, meetingID int64, vs []MeetingVoter) error
	Voters(ctx context.Context, meetingID int64) ([]MeetingVoter, error)
	AddPremises(ctx context.Context, meetingID int64, ps []MeetingPremise) error
	Premises(ctx context.Context, meetingID int64) ([]MeetingPremise, error)
	// CreateBallot stores a ballot with its shares, answers and Files (by ID) and sets its ID.
	CreateBallot(ctx context.Context, b *MeetingBallot) error
	// Ballots returns every ballot of a meeting in the order they were entered; their Files carry only ids.
	Ballots(ctx context.Context, meetingID int64) ([]MeetingBallot, error)
	// AnnulBallot takes a ballot out of the count; ErrConflict when it already is.
	AnnulBallot(ctx context.Context, id int64, by *int64, at time.Time, reason string) error
	AddBallotFiles(ctx context.Context, id int64, fileIDs []int64) error
	// CreateESheet stores a sheet made in the cabinet and sets its ID.
	CreateESheet(ctx context.Context, e *MeetingESheet) error
	// ESheets returns a meeting's sheets made in the cabinet, oldest first; ESheet the one of a document.
	ESheets(ctx context.Context, meetingID int64) ([]MeetingESheet, error)
	ESheet(ctx context.Context, docID int64) (MeetingESheet, error)
	// SettleESheet says what came of a signed sheet: the ballot it became, or why it does not count.
	SettleESheet(ctx context.Context, id, ballotID int64, refused string) error
	// SetTold records when the bot invited the voters or reminded them (nil leaves the other as it is).
	SetTold(ctx context.Context, id int64, invited, reminded *time.Time) error
	// Sends returns a meeting's rules for sending reports, in order. SaveSends makes them exactly these: known ids are
	// updated, others inserted, the missing ones deleted; MarkSend records what came of a sending.
	Sends(ctx context.Context, meetingID int64) ([]MeetingSend, error)
	SaveSends(ctx context.Context, meetingID int64, xs []MeetingSend) error
	MarkSend(ctx context.Context, x MeetingSend) error
	// Countersigns returns the sheets signed in the cabinet that count, in the order they were signed.
	Countersigns(ctx context.Context, meetingID int64) ([]MeetingCountersign, error)
}

// Audit actions.
const (
	ActMeetingCreate = "meetings.create"
	ActMeetingUpdate = "meetings.update"
	ActMeetingStart  = "meetings.start"
	ActMeetingCancel = "meetings.cancel"
	ActMeetingDelete = "meetings.delete"
	// ActMeetingSheet is opening a sheet filled with an owner's data.
	ActMeetingSheet  = "meetings.sheet"
	ActMeetingClose  = "meetings.close"
	ActMeetingReopen = "meetings.reopen"
	ActMeetingOwners = "meetings.owners_total"
	ActMeetingVote   = "meetings.vote"
	ActMeetingAnnul  = "meetings.vote_annul"
	ActMeetingScan   = "meetings.vote_scan"
	ActMeetingRemind = "meetings.remind"
	ActMeetingSends  = "meetings.sends"
	// ActMeetingCountersign is the surveyor's signature under one voting sheet.
	ActMeetingCountersign = "meetings.countersign"
	ActMeetingProtocol    = "meetings.protocol"
	// ActMeetingVoteList is taking the list of who voted how.
	ActMeetingVoteList = "meetings.vote_list"
)

// MeetingTarget is the audit target of a meeting.
func MeetingTarget(id int64) string { return "meeting:" + strconv.FormatInt(id, 10) }

// ---- the printed sheet ----

// VotingSheet is everything the renderer needs to draw a sheet.
type VotingSheet struct {
	Lang string
	// Draft prints a mark over every page: the voting has not started, or was cancelled.
	Draft bool
	// Trial prints a mark over every page: a rehearsal, no vote in it counts anywhere.
	Trial        bool
	Organisation string
	HeldOn       string
	SurveyFrom   string
	SurveyTo     string
	Intro        []pagemd.Block
	Answers      MeetingAnswers
	Questions    []SheetQuestion
	Surveyor     string
	// Fields are the names of the record's fields the sheet asks for, such as the register number.
	Fields []string
	// Given are the answers given in the cabinet, by question number; the sheet is then signed electronically.
	Given map[int]string
	// Voter fills the sheet in; nil draws lines to write on.
	Voter *SheetVoter
	Made  time.Time
}

// SheetQuestion is a question as the sheet prints it, with its number in the agenda.
type SheetQuestion struct {
	Number     int
	Title      string
	Resolution []pagemd.Block
	Withdrawn  bool
	Files      []string
}

// SheetVoter is the owner a sheet is filled for.
type SheetVoter struct {
	Name     string
	RepName  string
	RepFrom  string
	RepTo    string
	Premises []SheetPremise
	// Weight is what the sheet's vote weighs, in hundredths of m².
	Weight int64
}

// SheetPremise is a premise on a filled sheet.
type SheetPremise struct {
	House  string
	Label  string // "кв. 12"
	Number string
	Area   int64
	Share  Share
	Fields []MeetingField
}

// SheetDrawer draws voting sheets (internal/report).
type SheetDrawer interface {
	SheetPDF(ctx context.Context, s VotingSheet) ([]byte, error)
	// SheetPreview draws the pages as PNG pictures.
	SheetPreview(ctx context.Context, s VotingSheet) ([][]byte, error)
	// ProtocolPDF draws the protocol, or the list of who voted how when the protocol carries one.
	ProtocolPDF(ctx context.Context, p ProtocolDoc) ([]byte, error)
}
