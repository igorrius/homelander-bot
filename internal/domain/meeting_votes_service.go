package domain

import (
	"context"
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

// meetingVoteFilesQuota caps the scans of all sheets together.
var meetingVoteFilesQuota = FileUsage{Files: 30000, Bytes: 16 << 30}

// ReplacedReason is why a sheet was annulled when its voter signed a new one.
const ReplacedReason = "replaced"

// meetingPremises returns the premises that vote under set, as today's register has them.
func (s *MeetingService) meetingPremises(ctx context.Context, set MeetingSettings) ([]MeetingPremise, error) {
	ps, houses, err := s.votingPremises(ctx, set)
	if err != nil {
		return nil, err
	}
	out := make([]MeetingPremise, 0, len(ps))
	for _, p := range ps {
		x := MeetingPremise{ID: p.ID, House: houses[p.HouseID], Number: p.Number, Type: p.Type, SortKey: p.SortKey}
		if p.AreaTotal != nil {
			x.Area = *p.AreaTotal
		}
		out = append(out, x)
	}
	return out, nil
}

// voting is a started voting with everything the count needs.
type voting struct {
	m        Meeting
	voters   []MeetingVoter
	premises []MeetingPremise
	ballots  []MeetingBallot
}

func (s *MeetingService) voting(ctx context.Context, id int64) (voting, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return voting{}, err
	}
	return s.loadVoting(ctx, id)
}

func (s *MeetingService) loadVoting(ctx context.Context, id int64) (voting, error) {
	var (
		x   voting
		err error
	)
	if x.m, err = s.R.Meetings.Get(ctx, id); err != nil {
		return x, err
	}
	if x.m.StartedAt == nil {
		return x, ErrConflict
	}
	if x.voters, err = s.R.Meetings.Voters(ctx, id); err != nil {
		return x, err
	}
	if x.premises, err = s.R.Meetings.Premises(ctx, id); err != nil {
		return x, err
	}
	if len(x.premises) == 0 { // started before the premises were kept
		if x.premises, err = s.meetingPremises(ctx, x.m.Settings); err != nil {
			return x, err
		}
	}
	x.ballots, err = s.R.Meetings.Ballots(ctx, id)
	return x, err
}

// owners returns how many co-owners there are and whether the register alone says it: every premise's shares are all
// confirmed.
func (x voting) owners() (total int64, known bool) {
	held, owners := map[int64][]BallotShare{}, map[int64]bool{}
	for _, v := range x.voters {
		held[v.PremiseID] = append(held[v.PremiseID], BallotShare{Share: v.Share})
		owners[v.OwnerID] = true
	}
	one := big.NewRat(1, 1)
	known = len(x.premises) > 0 && !slices.ContainsFunc(x.premises, func(p MeetingPremise) bool { return sumShares(held[p.ID]).Cmp(one) < 0 })
	switch {
	case x.m.OwnersTotal != nil:
		return *x.m.OwnersTotal, known
	case known:
		return int64(len(owners)), true
	}
	return 0, false
}

// Results counts a voting: running, closed or cancelled.
func (s *MeetingService) Results(ctx context.Context, id int64) (MeetingResults, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return MeetingResults{}, err
	}
	out := x.results()
	es, err := s.R.Meetings.ESheets(ctx, id)
	for _, e := range es {
		if e.checking() {
			out.Turnout.Checking++
		}
	}
	if err != nil {
		return out, err
	}
	cs, err := s.R.Meetings.Countersigns(ctx, id)
	for _, c := range cs {
		if c.left() {
			out.Turnout.Unsigned++
		}
	}
	return out, err
}

func (x voting) results() MeetingResults {
	area := int64(0)
	if x.m.TotalArea != nil {
		area = *x.m.TotalArea
	}
	out := MeetingResults{Turnout: meetingTurnout(x.premises, area, x.ballots)}
	out.OwnersTotal, out.OwnersKnown = x.owners()
	for i, q := range x.m.Questions {
		total := area
		if questionBase(q) == BaseOwners {
			total = out.OwnersTotal
			out.NeedOwners = out.NeedOwners || !q.Withdrawn
		}
		out.Questions = append(out.Questions, countQuestion(q, i+1, x.ballots, total, x.m.State == MeetingClosed))
	}
	return out
}

func page[T any](xs []T, limit, offset int) []T {
	n := len(xs)
	offset = min(max(offset, 0), n)
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	return xs[offset:min(offset+limit, n)]
}

// Turnout returns which premises took part, never how they voted. state is a Turnout… value or ""; q the start of a
// number.
func (s *MeetingService) Turnout(ctx context.Context, id int64, q, state string, limit, offset int) ([]PremiseTurnout, int, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	q = strings.ToLower(cleanText(q))
	ps := slices.DeleteFunc(premiseTurnout(x.premises, x.ballots), func(p PremiseTurnout) bool {
		return (state != "" && p.State != state) || !strings.HasPrefix(strings.ToLower(p.Number), q)
	})
	return page(ps, limit, offset), len(ps), nil
}

// BallotFilter narrows a list of ballots. State is "" (all), "counted", "no_scan", "electronic", "invalid" or "annulled"; Q is the
// start of a premise number or a part of a name.
type BallotFilter struct {
	Q      string
	State  string
	Limit  int
	Offset int
}

func (f BallotFilter) has(b MeetingBallot) bool {
	switch f.State {
	case "counted":
		if !b.Counts() {
			return false
		}
	case "no_scan":
		if !b.Counts() || b.Way != BallotSheet || b.SignDocID != 0 || len(b.Files) > 0 {
			return false
		}
	case "electronic":
		if !b.Counts() || b.SignDocID == 0 {
			return false
		}
	case "invalid":
		if b.Invalid == "" || b.AnnulledAt != nil {
			return false
		}
	case "annulled":
		if b.AnnulledAt == nil {
			return false
		}
	}
	return f.Q == "" || strings.Contains(strings.ToLower(b.Signer), f.Q) || slices.ContainsFunc(b.Shares, func(s BallotShare) bool {
		return strings.HasPrefix(strings.ToLower(s.Number), f.Q) || strings.Contains(strings.ToLower(s.OwnerName), f.Q)
	})
}

// Ballots returns who voted how, the last entered first, and how many there are.
func (s *MeetingService) Ballots(ctx context.Context, id int64, f BallotFilter) ([]MeetingBallot, int, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	f.Q = strings.ToLower(cleanText(f.Q))
	bs := slices.DeleteFunc(x.ballots, func(b MeetingBallot) bool { return !f.has(b) })
	slices.Reverse(bs)
	out := page(bs, f.Limit, f.Offset)
	cs, err := s.R.Meetings.Countersigns(ctx, id)
	if err != nil {
		return nil, 0, err
	}
	for i := range out {
		if j := slices.IndexFunc(cs, func(c MeetingCountersign) bool { return c.BallotID == out[i].ID }); j >= 0 {
			out[i].Countersign = cs[j].Status
		}
		if err := s.ballotFiles(ctx, &out[i]); err != nil {
			return nil, 0, err
		}
	}
	return out, len(bs), nil
}

// BallotDocument returns the signed document of a vote given in the cabinet.
func (s *MeetingService) BallotDocument(ctx context.Context, id, ballot int64) (int64, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return 0, err
	}
	i := slices.IndexFunc(x.ballots, func(b MeetingBallot) bool { return b.ID == ballot && b.SignDocID != 0 })
	if i < 0 {
		return 0, ErrNotFound
	}
	return x.ballots[i].SignDocID, nil
}

// ballotFiles fills in the files a stored ballot names by id.
func (s *MeetingService) ballotFiles(ctx context.Context, b *MeetingBallot) error {
	for i, f := range b.Files {
		sf, err := s.R.Files.File(ctx, f.ID)
		if err != nil {
			return err
		}
		b.Files[i] = sf
	}
	return nil
}

// VoterStatus is a person who may vote with a part of a premise. Voted is the way of the ballot that counts ("" for
// none), BallotID that ballot; SheetDone says the questions of the sheet are answered.
type VoterStatus struct {
	OwnershipID int64
	OwnerID     int64
	Name        string
	RepName     string
	Share       Share
	Weight      int64
	Voted       string
	BallotID    int64
	SheetDone   bool
}

// PremiseVoters is a premise with the people who vote for it: the voters of the list and those entered by hand.
type PremiseVoters struct {
	MeetingPremise
	Voters []VoterStatus
	// Free is the part of the premise nobody voted with yet, "0/1" for none.
	Free string
}

const maxFoundPremises = 20

// FindVoters returns the premises whose number starts with q, or with a voter whose name has it, to enter a vote: at
// most maxFoundPremises, the exact number first.
func (s *MeetingService) FindVoters(ctx context.Context, id int64, q string) ([]PremiseVoters, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []PremiseVoters{}
	if q = strings.ToLower(cleanText(q)); q == "" {
		return out, nil
	}
	by := map[int64][]MeetingVoter{}
	for _, v := range x.voters {
		by[v.PremiseID] = append(by[v.PremiseID], v)
	}
	onSheet := map[int64]bool{}
	for _, q := range x.m.Questions {
		onSheet[q.ID] = q.Voted()
	}
	voted := votedShares(x.ballots)
	named := func(p MeetingPremise) bool {
		return slices.ContainsFunc(by[p.ID], func(v MeetingVoter) bool {
			return strings.Contains(strings.ToLower(v.OwnerName), q) || strings.Contains(strings.ToLower(v.RepName), q)
		})
	}
	var exact, rest []MeetingPremise
	for _, p := range x.premises {
		switch n := strings.ToLower(p.Number); {
		case n == q:
			exact = append(exact, p)
		case strings.HasPrefix(n, q) || named(p):
			rest = append(rest, p)
		}
	}
	for _, p := range page(append(exact, rest...), maxFoundPremises, 0) {
		row := PremiseVoters{MeetingPremise: p, Voters: []VoterStatus{}}
		add := func(sh BallotShare, rep string) {
			v := VoterStatus{OwnershipID: sh.OwnershipID, OwnerID: sh.OwnerID, Name: sh.OwnerName, RepName: rep, Share: sh.Share, Weight: sh.Weight()}
			for _, b := range x.ballots {
				if !b.Counts() || !slices.ContainsFunc(b.Shares, sh.sameAs) {
					continue
				}
				v.Voted, v.BallotID = b.Way, b.ID
				for id := range b.Answers {
					v.SheetDone = v.SheetDone || onSheet[id]
				}
			}
			row.Voters = append(row.Voters, v)
		}
		for _, v := range by[p.ID] {
			add(rollShare(v), v.RepName)
		}
		for _, sh := range voted[p.ID] {
			if sh.OwnershipID == 0 {
				add(sh, "")
			}
		}
		free := new(big.Rat).Sub(big.NewRat(1, 1), sumShares(voted[p.ID]))
		if free.Sign() < 0 {
			free = new(big.Rat)
		}
		row.Free = free.Num().String() + "/" + free.Denom().String()
		out = append(out, row)
	}
	return out, nil
}

func rollShare(v MeetingVoter) BallotShare {
	return BallotShare{OwnershipID: v.OwnershipID, OwnerID: v.OwnerID, PremiseID: v.PremiseID, OwnerName: v.OwnerName, House: v.House,
		Number: v.Number, Type: v.Type, Area: v.Area, Share: v.Share}
}

// BallotInput is a vote to enter. Its Shares carry an OwnershipID from the list of voters, or a PremiseID with OwnerName
// and Share for an owner who is not in it; Files carry only ids.
type BallotInput struct {
	Way      string
	SignedOn string
	Signer   string
	Document string
	Shares   []BallotShare
	Answers  map[int64]string
	Invalid  string
	Note     string
	Files    []StoredFile
	// Replace annuls the voter's earlier sheet, where the voting lets people change their vote.
	Replace bool
}

// clean checks what the input says by itself, without the other ballots.
func (in *BallotInput) clean(m Meeting, today string) error {
	v := validation{}
	if in.Way != BallotSheet && in.Way != BallotMeeting {
		v.add("way", "invalid")
	}
	in.Signer = checkLine(v, "signer", in.Signer, maxBallotName, false)
	in.Document = checkLine(v, "document", in.Document, maxBallotText, false)
	in.Note = checkLine(v, "note", in.Note, maxBallotText, in.Invalid == InvalidOther)
	in.SignedOn = checkMeetingDay(v, "signedOn", in.SignedOn)
	if in.Way == BallotMeeting {
		in.SignedOn = m.HeldOn
	}
	if in.SignedOn > today {
		v.add("signedOn", "future")
	}
	if len(in.Files) > MaxBallotFiles {
		v.add("files", "too_many_files")
	}
	if in.Invalid != "" {
		if in.Way != BallotSheet || !slices.Contains(InvalidReasons, in.Invalid) {
			v.add("invalid", "invalid")
		}
		in.Answers = nil
		return v.err()
	}
	if in.Way == BallotSheet {
		switch {
		case in.SignedOn == "":
			v.add("signedOn", "required")
		case in.SignedOn < m.SurveyFrom || in.SignedOn > m.SurveyTo:
			v.add("signedOn", "outside_survey")
		}
	}
	left := len(in.Answers)
	for i, q := range m.Questions {
		a := in.Answers[q.ID]
		at := "answers." + strconv.Itoa(i+1)
		asked := q.Voted() || (in.Way == BallotMeeting && !q.Withdrawn)
		if a != "" {
			left--
		}
		switch {
		case a == "" && in.Way == BallotSheet && asked:
			v.add(at, "required")
		case a == "":
		case !asked || !slices.Contains([]string{AnswerFor, AnswerAgainst, AnswerAbstain}, a) ||
			(a == AnswerAbstain && m.Settings.Answers.Abstain == ""):
			v.add(at, "invalid")
		}
	}
	for id, a := range in.Answers {
		if a == "" {
			delete(in.Answers, id)
			left--
		}
	}
	if left > 0 { // an answer to a question of another meeting
		v.add("answers", "invalid")
	}
	if len(in.Answers) == 0 {
		v.add("answers", "required")
	}
	return v.err()
}

// shares resolves who votes with what: one person, their parts of the premises.
func (x voting) shares(in BallotInput) ([]BallotShare, error) {
	v := validation{}
	if len(in.Shares) == 0 || len(in.Shares) > MaxBallotShares {
		v.add("shares", "required")
		return nil, v.err()
	}
	if in.Way == BallotSheet && x.m.Settings.Sheet == SheetEach && len(in.Shares) > 1 {
		v.add("shares", "one_premise")
	}
	var out []BallotShare
	for i, sh := range in.Shares {
		at := "shares." + strconv.Itoa(i) + "."
		if sh.OwnershipID != 0 {
			j := slices.IndexFunc(x.voters, func(o MeetingVoter) bool { return o.OwnershipID == sh.OwnershipID })
			if j < 0 {
				v.add(at+"ownershipId", "invalid")
				continue
			}
			sh = rollShare(x.voters[j])
		} else {
			j := slices.IndexFunc(x.premises, func(p MeetingPremise) bool { return p.ID == sh.PremiseID })
			if j < 0 {
				v.add(at+"premiseId", "invalid")
				continue
			}
			p := x.premises[j]
			sh = BallotShare{PremiseID: p.ID, House: p.House, Number: p.Number, Type: p.Type, Area: p.Area, Share: sh.Share,
				OwnerName: checkLine(v, at+"ownerName", sh.OwnerName, maxBallotName, true)}
			if !sh.Share.Valid() {
				v.add(at+"share", "invalid")
				continue
			}
			ids := map[int64]bool{}
			for _, o := range x.voters {
				if foldName(o.OwnerName) != foldName(sh.OwnerName) {
					continue
				}
				if o.PremiseID == p.ID {
					v.add(at+"ownerName", "in_list")
				}
				ids[o.OwnerID] = true
			}
			if len(ids) == 1 { // the same person, known by another premise: still one owner
				for id := range ids {
					sh.OwnerID = id
				}
			}
			if in.Invalid == "" && in.Document == "" {
				v.add("document", "required")
			}
		}
		if slices.ContainsFunc(out, sh.sameAs) {
			v.add("shares", "repeated")
		}
		if len(out) > 0 && out[0].owner() != sh.owner() {
			v.add("shares", "one_owner")
		}
		out = append(out, sh)
	}
	return out, v.err()
}

// against checks a ballot against those already entered: one part of a premise answers a question once, and the parts
// that answer it never add up to more than the premise. It returns the sheets the new one replaces.
func (x voting) against(b MeetingBallot, replace bool) ([]int64, error) {
	v := validation{}
	var gone []int64
	answersSame := func(o MeetingBallot) bool {
		for q := range b.Answers {
			if o.Answers[q] != "" {
				return true
			}
		}
		return false
	}
	// A new sheet takes the place of an old one only when it covers everything the old one did.
	covers := func(o MeetingBallot) bool {
		return !slices.ContainsFunc(o.Shares, func(s BallotShare) bool { return !slices.ContainsFunc(b.Shares, s.sameAs) })
	}
	for _, o := range x.ballots {
		same := slices.ContainsFunc(o.Shares, func(s BallotShare) bool { return slices.ContainsFunc(b.Shares, s.sameAs) })
		if !o.Counts() || !same || !answersSame(o) {
			continue
		}
		if !replace || !x.m.Settings.Revote || o.Way != BallotSheet || b.Way != BallotSheet || !covers(o) {
			v.add("shares", "already_voted")
			return nil, v.err()
		}
		if b.SignedOn < o.SignedOn {
			v.add("signedOn", "before_last")
		}
		gone = append(gone, o.ID)
	}
	one := big.NewRat(1, 1)
	for q := range b.Answers {
		for _, sh := range b.Shares {
			sum := sh.Share.Rat()
			for _, o := range x.ballots {
				if !o.Counts() || o.Answers[q] == "" || slices.Contains(gone, o.ID) {
					continue
				}
				for _, s := range o.Shares {
					if s.PremiseID == sh.PremiseID {
						sum.Add(sum, s.Share.Rat())
					}
				}
			}
			if sum.Cmp(one) > 0 {
				v.add("shares", "shares_over")
			}
		}
	}
	return gone, v.err()
}

// takeScans checks new uploads for a ballot: this person's own, that nothing took yet.
func (s *MeetingService) takeScans(ctx context.Context, fs []StoredFile, a Actor) ([]int64, error) {
	v := validation{}
	ids := []int64{}
	for _, f := range fs {
		sf, err := s.Files.Live(ctx, FileOwnerMeetingVote, f.ID)
		if errors.Is(err, ErrNotFound) || (err == nil && (sf.AttachedAt != nil || !samePerson(sf.UploadedBy, a.UserID) || slices.Contains(ids, f.ID))) {
			v.add("files", "invalid")
			continue
		}
		if err != nil {
			return nil, err
		}
		ids = append(ids, f.ID)
	}
	return ids, v.err()
}

// UploadScan stores a scan of a sheet, before the ballot that takes it is saved.
func (s *MeetingService) UploadScan(ctx context.Context, in UploadFile, a Actor) (StoredFile, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return StoredFile{}, err
	}
	if a.UserID == nil {
		return StoredFile{}, ErrForbidden
	}
	return s.Files.Upload(ctx, FileOwnerMeetingVote, *a.UserID, in, nil, meetingVoteFilesQuota)
}

// AddBallot enters a vote while the voting is open.
func (s *MeetingService) AddBallot(ctx context.Context, id int64, in BallotInput, a Actor) (MeetingBallot, error) {
	var b MeetingBallot
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		x, err := s.voting(ctx, id)
		if err != nil {
			return err
		}
		if x.m.State != MeetingOpen {
			return ErrConflict
		}
		if err := in.clean(x.m, s.today()); err != nil {
			return err
		}
		shares, err := x.shares(in)
		if err != nil {
			return err
		}
		files, err := s.takeScans(ctx, in.Files, a)
		if err != nil {
			return err
		}
		b = MeetingBallot{MeetingID: id, Way: in.Way, SignedOn: in.SignedOn, Signer: in.Signer, Document: in.Document, Shares: shares,
			Answers: in.Answers, Invalid: in.Invalid, Note: in.Note, Files: in.Files, CreatedBy: a.UserID, CreatedAt: s.Now()}
		var gone []int64
		if b.Invalid == "" {
			if gone, err = x.against(b, in.Replace); err != nil {
				return err
			}
		}
		if err := s.enter(ctx, x.m, &b, gone, a, map[string]any{}); err != nil {
			return err
		}
		return s.Files.Attach(ctx, files)
	})
	if err != nil {
		return MeetingBallot{}, err
	}
	return b, s.ballotFiles(ctx, &b)
}

// enter stores a checked ballot in the place of those it replaces.
func (s *MeetingService) enter(ctx context.Context, m Meeting, b *MeetingBallot, gone []int64, a Actor, details map[string]any) error {
	for _, o := range gone {
		if err := s.R.Meetings.AnnulBallot(ctx, o, a.UserID, s.Now(), ReplacedReason); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActMeetingAnnul, m.ID, map[string]any{"title": m.Title, "ballot": o, "reason": ReplacedReason}); err != nil {
			return err
		}
	}
	if err := s.R.Meetings.CreateBallot(ctx, b); err != nil {
		return err
	}
	details["title"], details["ballot"], details["way"], details["invalid"] = m.Title, b.ID, b.Way, b.Invalid
	return s.audit(ctx, a, ActMeetingVote, m.ID, details)
}

// onBallot runs f on a ballot of an open voting, in a transaction.
func (s *MeetingService) onBallot(ctx context.Context, id, ballot int64, f func(ctx context.Context, m Meeting, b MeetingBallot) error) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		x, err := s.voting(ctx, id)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(x.ballots, func(b MeetingBallot) bool { return b.ID == ballot })
		if i < 0 {
			return ErrNotFound
		}
		if x.m.State != MeetingOpen {
			return ErrConflict
		}
		return f(ctx, x.m, x.ballots[i])
	})
}

// AnnulBallot takes a vote out of the count, for a mistake in entering it; it stays in the list with the reason.
func (s *MeetingService) AnnulBallot(ctx context.Context, id, ballot int64, reason string, a Actor) error {
	v := validation{}
	reason = checkLine(v, "reason", reason, maxMeetingReason, true)
	if err := v.err(); err != nil {
		return err
	}
	return s.onBallot(ctx, id, ballot, func(ctx context.Context, m Meeting, b MeetingBallot) error {
		if err := s.R.Meetings.AnnulBallot(ctx, b.ID, a.UserID, s.Now(), reason); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingAnnul, id, map[string]any{"title": m.Title, "ballot": b.ID, "reason": reason})
	})
}

// AddScans adds scans to a vote entered without them.
func (s *MeetingService) AddScans(ctx context.Context, id, ballot int64, files []StoredFile, a Actor) error {
	return s.onBallot(ctx, id, ballot, func(ctx context.Context, m Meeting, b MeetingBallot) error {
		if len(files) == 0 || len(files)+len(b.Files) > MaxBallotFiles {
			return &ValidationError{Fields: map[string]string{"files": "too_many_files"}}
		}
		ids, err := s.takeScans(ctx, files, a)
		if err != nil {
			return err
		}
		if err := s.R.Meetings.AddBallotFiles(ctx, b.ID, ids); err != nil {
			return err
		}
		if err := s.Files.Attach(ctx, ids); err != nil {
			return err
		}
		return s.audit(ctx, a, ActMeetingScan, id, map[string]any{"title": m.Title, "ballot": b.ID, "files": len(ids)})
	})
}

// change saves a started voting whose state is from, after f changed it.
func (s *MeetingService) change(ctx context.Context, id int64, from, action string, a Actor, f func(m *Meeting) map[string]any) (MeetingView, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return MeetingView{}, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.R.Meetings.Get(ctx, id)
		if err != nil {
			return err
		}
		if m.State != from {
			return ErrConflict
		}
		details := f(&m)
		details["title"] = m.Title
		m.UpdatedAt = s.Now()
		if err := s.R.Meetings.Update(ctx, &m); err != nil {
			return err
		}
		return s.audit(ctx, a, action, id, details)
	})
	if err != nil {
		return MeetingView{}, err
	}
	return s.View(ctx, id)
}

// SetOwnersTotal says how many co-owners there are; 0 clears it.
func (s *MeetingService) SetOwnersTotal(ctx context.Context, id, n int64, a Actor) (MeetingView, error) {
	if n < 0 || n > maxOwnersTotal {
		return MeetingView{}, &ValidationError{Fields: map[string]string{"owners": "out_of_range"}}
	}
	return s.change(ctx, id, MeetingOpen, ActMeetingOwners, a, func(m *Meeting) map[string]any {
		m.OwnersTotal = nil
		if n > 0 {
			m.OwnersTotal = &n
		}
		return map[string]any{"owners": n}
	})
}

// Close ends the voting: no vote is entered or annulled any more and the count is final.
func (s *MeetingService) Close(ctx context.Context, id int64, a Actor) (MeetingView, error) {
	return s.change(ctx, id, MeetingOpen, ActMeetingClose, a, func(m *Meeting) map[string]any {
		now := s.Now()
		m.State, m.ClosedAt, m.ClosedBy = MeetingClosed, &now, a.UserID
		return map[string]any{}
	})
}

// Reopen takes a closed voting back to entering votes, when one was forgotten.
func (s *MeetingService) Reopen(ctx context.Context, id int64, a Actor) (MeetingView, error) {
	if _, err := s.change(ctx, id, MeetingClosed, ActMeetingReopen, a, func(m *Meeting) map[string]any {
		m.State, m.ClosedAt, m.ClosedBy = MeetingOpen, nil, nil
		m.Protocol.DocumentID = 0 // a protocol sent for signature says what the count was then
		return map[string]any{}
	}); err != nil {
		return MeetingView{}, err
	}
	if err := s.countLate(ctx, id); err != nil {
		return MeetingView{}, err
	}
	return s.View(ctx, id)
}
