package domain

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Voting in the cabinet (#109): a person answers every question, gets the voting sheet with their answers as a PDF and
// signs it with a qualified e-signature. The vote counts once the signature is checked.

// SignSourceMeeting marks the voting sheets among the documents for signature.
const SignSourceMeeting = "meeting"

// maxESheets caps the sheets one person makes in one voting: each is a stored PDF.
const maxESheets = 50

// States of a sheet made in the cabinet.
const (
	ESheetUnsigned = "unsigned" // to sign; also after a signature was refused
	ESheetChecking = "checking"
	ESheetConfirm  = "confirm" // an admin confirms the person's first certificate
	ESheetCounted  = "counted"
	ESheetRefused  = "refused" // signed, but could not be counted any more
	ESheetDropped  = "dropped" // a newer sheet took its place before it was signed
)

// MeetingESheet is a voting sheet made from the answers a person gave in the cabinet.
type MeetingESheet struct {
	ID         int64
	MeetingID  int64
	DocumentID int64
	UserID     *int64
	Signer     string // the representative; "" for the owner
	Ownerships []int64
	Answers    map[int64]string
	CreatedAt  time.Time
	BallotID   int64  // 0 until it counts
	Refused    string // why the signed sheet does not count
	// DocState and SigStatus are the document's state and its last signature's (read only).
	DocState  string
	SigStatus string
}

// State is where the sheet stands.
func (e MeetingESheet) State() string {
	switch {
	case e.Refused != "":
		return ESheetRefused
	case e.BallotID != 0:
		return ESheetCounted
	case e.DocState == SignDocCancelled:
		return ESheetDropped
	case e.SigStatus == SigChecking:
		return ESheetChecking
	case e.SigStatus == SigConfirm:
		return ESheetConfirm
	}
	return ESheetUnsigned
}

func (e MeetingESheet) checking() bool {
	st := e.State()
	return st == ESheetChecking || st == ESheetConfirm
}

// Why a person can't vote now, or a signed sheet was not counted.
const (
	VoteClosed     = "closed"
	VoteCancelled  = "cancelled"
	VoteEarly      = "early" // the survey has not begun
	VoteLate       = "late"  // the survey is over
	VoteSigningOff = "signing_off"
	VoteChecking   = "checking" // a signed sheet waits for its check
	VoteNoRight    = "no_right"
)

// MyVote is one sheet a person votes with: their own parts of the premises, or those of an owner they represent.
type MyVote struct {
	// Key is the first of its ownership records; it names the vote.
	Key    int64
	Owner  string
	Rep    bool
	voters []MeetingVoter
	Shares []BallotShare
	Weight int64
	// Ballot is the vote that counts now, nil for none. HideAnswers: the owner's own vote, which a representative
	// does not see.
	Ballot      *MeetingBallot
	HideAnswers bool
	// Sheet is the last sheet made here that is not dropped, nil for none.
	Sheet *MeetingESheet
	// No says why a new sheet can't be signed now; "" when it can.
	No string
}

// MyMeeting is a voting as a resident sees it.
type MyMeeting struct {
	Meeting
	Votes []MyVote
	// Results are nil while the voting keeps them for the staff; SeeTurnout says the same about the premises.
	Results    *MeetingResults
	SeeTurnout bool
}

// shown reports whether residents see what is kept for seen: the staff's becomes everyone's once the voting is closed.
func (m Meeting) shown(seen string) bool { return seen == SeenByResidents || m.State == MeetingClosed }

func (s *MeetingService) signingOn(ctx context.Context) (bool, error) {
	if s.Signatures == nil {
		return false, nil
	}
	return s.Modules.Enabled(ctx, SignaturesCode)
}

// rights is what a person may vote with: their own owner cards, and the powers of attorney they act under today.
type rights struct {
	user   int64
	owners map[int64]bool
	poas   []PowerOfAttorney
}

func (s *MeetingService) rights(ctx context.Context, m Meeting, userID int64) (rights, error) {
	out := rights{user: userID, owners: map[int64]bool{}}
	if m.Settings.Trial {
		out.owners[userID] = true
		return out, nil
	}
	on, err := propertyOn(ctx, s.R)
	if err != nil || !on {
		return out, err
	}
	cards, err := s.R.Property.OwnersByUser(ctx, userID)
	if err != nil {
		return out, err
	}
	for _, o := range cards {
		out.owners[o.ID] = true
	}
	poas, err := s.R.Property.POAsByRep(ctx, userID)
	if err != nil {
		return out, err
	}
	out.poas = actingPOAs(poas, s.today())
	return out, nil
}

func actingPOAs(poas []PowerOfAttorney, day string) []PowerOfAttorney {
	return slices.DeleteFunc(slices.Clone(poas), func(p PowerOfAttorney) bool { return p.State != StateVerified || !p.HeldOn(day) })
}

// votes groups the shares a person may vote with into sheets and says where each stands.
func (x voting) votes(r rights, es []MeetingESheet, today string, signing bool) []MyVote {
	type key struct {
		premise, owner, ballot int64
		rep, from, to          string
	}
	asked := map[int64]string{}
	for _, q := range x.m.Questions {
		if q.Voted() {
			asked[q.ID] = AnswerFor
		}
	}
	counted := func(sh BallotShare) *MeetingBallot {
		for i, b := range x.ballots {
			if b.Counts() && slices.ContainsFunc(b.Shares, sh.sameAs) {
				for q := range b.Answers {
					if asked[q] != "" {
						return &x.ballots[i]
					}
				}
			}
		}
		return nil
	}
	var out []MyVote
	at := map[key]int{}
	for _, v := range x.voters {
		k := key{owner: v.OwnerID}
		v.RepName, v.RepFrom, v.RepTo = "", "", ""
		if !r.owners[v.OwnerID] {
			i := slices.IndexFunc(r.poas, func(p PowerOfAttorney) bool { return p.OwnerID == v.OwnerID && p.PremiseID == v.PremiseID })
			if i < 0 {
				continue
			}
			v.RepName, v.RepFrom = r.poas[i].RepName, r.poas[i].ValidFrom
			if r.poas[i].ValidTo != nil {
				v.RepTo = *r.poas[i].ValidTo
			}
			k.rep, k.from, k.to = v.RepName, v.RepFrom, v.RepTo
		}
		sh := rollShare(v)
		b := counted(sh)
		if x.m.Settings.Sheet == SheetEach {
			k.premise = v.PremiseID
		} else if b != nil && !x.m.Settings.Revote { // what has voted already stands apart from what still may
			k.ballot = b.ID
		}
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, MyVote{Key: v.OwnershipID, Owner: v.OwnerName, Rep: k.rep != ""})
		}
		g := &out[i]
		g.voters, g.Shares = append(g.voters, v), append(g.Shares, sh)
		if b != nil {
			g.Ballot = b
		}
	}
	for i := range out {
		g := &out[i]
		g.Weight = VotersWeight(g.voters)
		waits := false
		for j, e := range es {
			mine := slices.ContainsFunc(g.Shares, func(sh BallotShare) bool { return slices.Contains(e.Ownerships, sh.OwnershipID) })
			if !mine {
				continue
			}
			waits = waits || e.checking()
			if e.State() != ESheetDropped && e.UserID != nil && *e.UserID == r.user {
				g.Sheet = &es[j]
			}
		}
		g.HideAnswers = g.Rep && g.Ballot != nil && !slices.ContainsFunc(es, func(e MeetingESheet) bool {
			return e.BallotID == g.Ballot.ID && e.UserID != nil && *e.UserID == r.user
		})
		switch {
		case x.m.State == MeetingCancelled:
			g.No = VoteCancelled
		case x.m.State != MeetingOpen:
			g.No = VoteClosed
		case today < x.m.SurveyFrom:
			g.No = VoteEarly
		case today > x.m.SurveyTo:
			g.No = VoteLate
		case waits:
			g.No = VoteChecking
		default:
			_, err := x.against(MeetingBallot{Way: BallotSheet, SignedOn: today, Shares: g.Shares, Answers: asked}, true)
			if g.No = firstCode(err); g.No == "" && !signing {
				g.No = VoteSigningOff
			}
		}
	}
	return out
}

// firstCode is the code of a refusal, "" for none.
func firstCode(err error) string {
	var v *ValidationError
	if !errors.As(err, &v) {
		return ""
	}
	for _, f := range slices.Sorted(maps.Keys(v.Fields)) {
		return v.Fields[f]
	}
	return ""
}

// myVoting loads a started voting with the person's votes in it.
func (s *MeetingService) myVoting(ctx context.Context, userID, id int64) (voting, []MyVote, []MeetingESheet, error) {
	x, err := s.voting(ctx, id)
	if errors.Is(err, ErrConflict) { // a draft is the board's business
		err = ErrNotFound
	}
	if err != nil {
		return x, nil, nil, err
	}
	r, err := s.rights(ctx, x.m, userID)
	if err != nil {
		return x, nil, nil, err
	}
	es, err := s.R.Meetings.ESheets(ctx, id)
	if err != nil {
		return x, nil, nil, err
	}
	on, err := s.signingOn(ctx)
	if err != nil {
		return x, nil, nil, err
	}
	return x, x.votes(r, es, s.today(), on), es, nil
}

// MyMeetings returns the votings that started, newest first, with the person's votes in each.
func (s *MeetingService) MyMeetings(ctx context.Context, u User) ([]MyMeeting, error) {
	ms, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []MyMeeting{}
	for _, m := range ms {
		if m.StartedAt == nil {
			continue
		}
		_, votes, _, err := s.myVoting(ctx, u.ID, m.ID)
		if err != nil {
			return nil, err
		}
		if m.Settings.Trial && len(votes) == 0 {
			continue
		}
		out = append(out, MyMeeting{Meeting: m, Votes: votes})
	}
	return out, nil
}

// MyMeeting returns a voting with the person's votes and what its settings let residents see.
func (s *MeetingService) MyMeeting(ctx context.Context, u User, id int64) (MyMeeting, error) {
	x, votes, _, err := s.myVoting(ctx, u.ID, id)
	if err != nil {
		return MyMeeting{}, err
	}
	if x.m.Settings.Trial && len(votes) == 0 { // nobody else hears of it
		return MyMeeting{}, ErrNotFound
	}
	out := MyMeeting{Meeting: x.m, Votes: votes}
	if x.m.State != MeetingCancelled {
		out.SeeTurnout = x.m.shown(x.m.Settings.Turnout)
		if x.m.shown(x.m.Settings.Results) {
			r := x.results()
			out.Results = &r
		}
	}
	return out, nil
}

// ResidentTurnout is Turnout for a resident, where the voting's settings let them see it.
func (s *MeetingService) ResidentTurnout(ctx context.Context, u User, id int64, q, state string, limit, offset int) ([]PremiseTurnout, int, error) {
	m, err := s.MyMeeting(ctx, u, id)
	if err != nil {
		return nil, 0, err
	}
	if m.State == MeetingCancelled {
		return nil, 0, ErrNotFound
	}
	if !m.SeeTurnout {
		return nil, 0, ErrForbidden
	}
	return s.Turnout(ctx, id, q, state, limit, offset)
}

func findVote(votes []MyVote, key int64) (MyVote, error) {
	i := slices.IndexFunc(votes, func(v MyVote) bool { return v.Key == key })
	if i < 0 {
		return MyVote{}, ErrNotFound
	}
	return votes[i], nil
}

// MySheetPDF draws a person's own sheet with their data, to print, answer by hand and sign.
func (s *MeetingService) MySheetPDF(ctx context.Context, u User, id, key int64) ([]byte, error) {
	x, votes, _, err := s.myVoting(ctx, u.ID, id)
	if err != nil {
		return nil, err
	}
	v, err := findVote(votes, key)
	if err != nil {
		return nil, err
	}
	_, sh, err := s.sheet(ctx, id, 0, "")
	if err != nil {
		return nil, err
	}
	sh.Voter = s.sheetVoter(sh.Lang, x.voters, v.voters)
	return s.Draw.SheetPDF(ctx, sh)
}

// PrepareSheet makes the sheet with a person's answers, for them to look through and sign. Until it is signed they may
// make another, which takes its place.
func (s *MeetingService) PrepareSheet(ctx context.Context, u User, id, key int64, answers map[int64]string) (MeetingESheet, error) {
	if on, err := s.signingOn(ctx); err != nil {
		return MeetingESheet{}, err
	} else if !on {
		return MeetingESheet{}, ErrModuleOff
	}
	x, votes, es, err := s.myVoting(ctx, u.ID, id)
	if err != nil {
		return MeetingESheet{}, err
	}
	v, err := findVote(votes, key)
	if err != nil {
		return MeetingESheet{}, err
	}
	if v.No != "" {
		return MeetingESheet{}, &ValidationError{Fields: map[string]string{"vote": v.No}}
	}
	in := v.input(s.today(), answers)
	if err := in.clean(x.m, s.today()); err != nil {
		return MeetingESheet{}, err
	}
	if e := v.Sheet; e != nil && e.State() == ESheetUnsigned && e.DocState == SignDocOpen && sameVote(*e, v, in.Answers) {
		return *e, nil // nothing changed since
	}
	made := 0
	for _, e := range es {
		if e.UserID != nil && *e.UserID == u.ID {
			made++
		}
	}
	if made >= maxESheets {
		return MeetingESheet{}, &ValidationError{Fields: map[string]string{"vote": "too_many"}}
	}
	_, sh, err := s.sheet(ctx, id, 0, "")
	if err != nil {
		return MeetingESheet{}, err
	}
	sh.Voter = s.sheetVoter(sh.Lang, x.voters, v.voters)
	sh.Given = map[int]string{}
	for i, q := range x.m.Questions {
		if a := in.Answers[q.ID]; a != "" {
			sh.Given[i+1] = x.m.Settings.Answers.Word(a)
		}
	}
	pdf, err := s.Draw.SheetPDF(ctx, sh)
	if err != nil {
		return MeetingESheet{}, err
	}
	labels := []string{}
	for _, p := range sh.Voter.Premises {
		labels = append(labels, p.Label)
	}
	title := s.shownTitle(x.m, sh.Lang)
	if s.I18n != nil {
		title = s.I18n.T(sh.Lang, "meeting.signTitle", map[string]any{"Title": title, "Premises": strings.Join(labels, ", ")}, nil)
	}
	e := MeetingESheet{MeetingID: id, UserID: &u.ID, Signer: v.voters[0].RepName, Answers: in.Answers, CreatedAt: s.Now(), DocState: SignDocOpen}
	for _, sh := range v.Shares {
		e.Ownerships = append(e.Ownerships, sh.OwnershipID)
	}
	_, err = s.Signatures.CreateFor(ctx, SignSourceMeeting, title, u, fmt.Sprintf("voting-sheet-%d-%d.pdf", id, key), pdf,
		func(ctx context.Context, docID int64) error {
			// Again, inside the transaction: drawing took a while.
			_, votes, es, err := s.myVoting(ctx, u.ID, id)
			if err != nil {
				return err
			}
			if v, err := findVote(votes, key); err != nil {
				return err
			} else if v.No != "" {
				return &ValidationError{Fields: map[string]string{"vote": v.No}}
			}
			for _, old := range es {
				if old.State() == ESheetUnsigned && old.UserID != nil && *old.UserID == u.ID &&
					slices.ContainsFunc(old.Ownerships, func(o int64) bool { return slices.Contains(e.Ownerships, o) }) {
					if err := s.Signatures.DropUnsigned(ctx, old.DocumentID); err != nil {
						return err
					}
				}
			}
			e.DocumentID = docID
			return s.R.Meetings.CreateESheet(ctx, &e)
		})
	return e, err
}

func (v MyVote) input(day string, answers map[int64]string) BallotInput {
	in := BallotInput{Way: BallotSheet, SignedOn: day, Signer: v.voters[0].RepName, Answers: maps.Clone(answers), Replace: true}
	for _, sh := range v.Shares {
		in.Shares = append(in.Shares, BallotShare{OwnershipID: sh.OwnershipID})
	}
	return in
}

func sameVote(e MeetingESheet, v MyVote, answers map[int64]string) bool {
	return maps.Equal(e.Answers, answers) && e.Signer == v.voters[0].RepName &&
		slices.EqualFunc(e.Ownerships, v.Shares, func(o int64, sh BallotShare) bool { return o == sh.OwnershipID })
}

// ---- the signature ----

// meetingSigning is the voting sheets' side of the documents for signature.
type meetingSigning struct{ s *MeetingService }

// SignSource connects the sheets to the signatures module.
func (s *MeetingService) SignSource() SignSource { return meetingSigning{s} }

// Ready refuses a signature under a sheet that can't be counted any more.
func (x meetingSigning) Ready(ctx context.Context, docID int64) error {
	e, err := x.s.R.Meetings.ESheet(ctx, docID)
	if err != nil {
		return err
	}
	if e.UserID == nil {
		return ErrNotFound
	}
	_, votes, _, err := x.s.myVoting(ctx, *e.UserID, e.MeetingID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(votes, func(v MyVote) bool { return sameVote(e, v, e.Answers) })
	no := VoteNoRight
	if i >= 0 {
		no = votes[i].No
	}
	if no != "" {
		return &ValidationError{Fields: map[string]string{"file": "vote_" + no}}
	}
	return nil
}

// Signed counts the sheet, or keeps why it can't be counted: the signature itself stands either way.
func (x meetingSigning) Signed(ctx context.Context, docID int64, at time.Time) error {
	e, err := x.s.R.Meetings.ESheet(ctx, docID)
	if err != nil {
		return err
	}
	return x.s.countESheet(ctx, e, at)
}

func (s *MeetingService) countESheet(ctx context.Context, e MeetingESheet, at time.Time) error {
	x, err := s.loadVoting(ctx, e.MeetingID)
	if err != nil {
		return err
	}
	switch x.m.State {
	case MeetingOpen:
	case MeetingCancelled:
		return s.R.Meetings.SettleESheet(ctx, e.ID, 0, VoteCancelled)
	default:
		return s.R.Meetings.SettleESheet(ctx, e.ID, 0, VoteClosed)
	}
	in := BallotInput{Way: BallotSheet, SignedOn: Day(s.local(at)), Signer: e.Signer, Answers: e.Answers, Replace: true}
	for _, o := range e.Ownerships {
		in.Shares = append(in.Shares, BallotShare{OwnershipID: o})
	}
	b := MeetingBallot{MeetingID: e.MeetingID, Way: in.Way, SignedOn: in.SignedOn, Signer: in.Signer, CreatedBy: e.UserID, CreatedAt: s.Now()}
	var gone []int64
	err = in.clean(x.m, s.today())
	if err == nil {
		b.Answers = in.Answers
		b.Shares, err = x.shares(in)
	}
	if err == nil {
		gone, err = x.against(b, true)
	}
	if err != nil {
		if code := firstCode(err); code != "" {
			return s.R.Meetings.SettleESheet(ctx, e.ID, 0, code)
		}
		return err
	}
	if err := s.enter(ctx, x.m, &b, gone, Actor{UserID: e.UserID}, map[string]any{"document": e.DocumentID}); err != nil {
		return err
	}
	return s.R.Meetings.SettleESheet(ctx, e.ID, b.ID, "")
}

// countLate counts the sheets whose signatures were checked while a reopened voting was closed.
func (s *MeetingService) countLate(ctx context.Context, id int64) error {
	es, err := s.R.Meetings.ESheets(ctx, id)
	if err != nil {
		return err
	}
	for _, e := range es {
		if e.Refused != VoteClosed {
			continue
		}
		sigs, err := s.R.Signatures.Signatures(ctx, e.DocumentID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(sigs, func(g SignSignature) bool { return g.Status == SigValid })
		if i < 0 {
			continue
		}
		if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error { return s.countESheet(ctx, e, sigs[i].UploadedAt) }); err != nil {
			return err
		}
		meetingSigning{s}.Tell(ctx, e.DocumentID)
	}
	return nil
}

// CountersignPath is the voting's page in the panel.
func (x meetingSigning) CountersignPath(ctx context.Context, docID int64) string {
	e, err := x.s.R.Meetings.ESheet(ctx, docID)
	if err != nil {
		return ""
	}
	return "/admin/meetings/" + strconv.FormatInt(e.MeetingID, 10)
}

// Path is the voting's page in the cabinet.
func (x meetingSigning) Path(ctx context.Context, docID int64) string {
	e, err := x.s.R.Meetings.ESheet(ctx, docID)
	if err != nil {
		return ""
	}
	return meetingPath(e.MeetingID)
}
