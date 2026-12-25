package domain

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// The protocol of a general meeting (#109): the count, written down for the chair and the secretary to sign, and the
// list of who voted how that goes with it. The board writes only what the system can't know: the number, who chaired
// and what was said.

// MeetingProtocol is what the board writes in the protocol.
type MeetingProtocol struct {
	Number    string `json:"number"`
	Date      string `json:"date"` // "YYYY-MM-DD"; "" leaves a line to write on
	Chair     string `json:"chair"`
	Secretary string `json:"secretary"`
	Course    string `json:"course"` // Markdown: how the meeting went
	// DocumentID is the protocol sent for signature, 0 for none.
	DocumentID int64 `json:"documentId"`
}

const (
	maxProtocolNumber = 30
	maxProtocolCourse = 20000
)

// ProtocolDoc is everything the renderer needs to draw a protocol, or with Votes the list that goes with it.
type ProtocolDoc struct {
	Lang  string
	Draft bool // the voting still runs
	Trial bool
	MeetingProtocol
	Organisation string
	Title        string
	HeldOn       string
	HeldAt       string
	Place        string
	SurveyFrom   string
	SurveyTo     string
	Surveyor     string
	CourseText   []pagemd.Block
	Answers      MeetingAnswers
	Facts        []ProtocolFact
	Questions    []ProtocolQuestion
	Attached     []string
	// Votes make it the list of who voted how.
	Votes []ProtocolVote
	Made  time.Time
}

// ProtocolFact is a line "Name: value".
type ProtocolFact struct{ Name, Value string }

// ProtocolQuestion is a question with its count, already in words.
type ProtocolQuestion struct {
	Number     int
	Title      string
	Resolution []pagemd.Block
	Withdrawn  bool
	// Rows are the votes: one for each way of voting and their sum; the cells follow the answers' words.
	Rows    []ProtocolRow
	Rule    string
	Verdict string
}

// ProtocolRow is a row of a question's count.
type ProtocolRow struct {
	Name  string
	Cells []string
	Total bool
}

// ProtocolVote is one part of a premise in the list of who voted how. Answers are by question number.
type ProtocolVote struct {
	Premise string
	Area    string
	Voter   string
	How     string
	Answers map[int]string
}

func (s *MeetingService) protocolText(loc, key string, data map[string]any) string {
	if s.I18n == nil {
		return key
	}
	return s.I18n.T(loc, "meeting.protocol."+key, data, nil)
}

// SaveProtocol stores what the board writes in the protocol, while people vote or after.
func (s *MeetingService) SaveProtocol(ctx context.Context, id int64, p MeetingProtocol, a Actor) (MeetingProtocol, error) {
	if err := s.Modules.Require(ctx, MeetingsCode); err != nil {
		return p, err
	}
	v := validation{}
	p.Number = checkLine(v, "number", p.Number, maxProtocolNumber, false)
	p.Date = checkMeetingDay(v, "date", p.Date)
	p.Chair = checkLine(v, "chair", p.Chair, MaxMeetingTitle, false)
	p.Secretary = checkLine(v, "secretary", p.Secretary, MaxMeetingTitle, false)
	p.Course = checkMeetingText(v, "course", p.Course, maxProtocolCourse)
	if err := v.err(); err != nil {
		return p, err
	}
	return p, s.setProtocol(ctx, id, a, map[string]any{}, func(m *Meeting) error {
		p.DocumentID = m.Protocol.DocumentID
		m.Protocol = p
		return nil
	})
}

// setProtocol changes the protocol of a running or closed voting; nothing else of it.
func (s *MeetingService) setProtocol(ctx context.Context, id int64, a Actor, details map[string]any, f func(m *Meeting) error) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := s.R.Meetings.Get(ctx, id)
		if err != nil {
			return err
		}
		if m.State != MeetingOpen && m.State != MeetingClosed {
			return ErrConflict
		}
		if err := f(&m); err != nil {
			return err
		}
		if err := s.R.Meetings.Update(ctx, &m); err != nil {
			return err
		}
		details["title"] = m.Title
		return s.audit(ctx, a, ActMeetingProtocol, id, details)
	})
}

func byWay(bs []MeetingBallot, way string) []MeetingBallot {
	return slices.DeleteFunc(slices.Clone(bs), func(b MeetingBallot) bool { return b.Way != way })
}

// protocol builds the protocol of a voting that started.
func (s *MeetingService) protocol(ctx context.Context, id int64, lang string) (voting, ProtocolDoc, error) {
	x, err := s.voting(ctx, id)
	if err != nil {
		return x, ProtocolDoc{}, err
	}
	m := x.m
	if m.State == MeetingCancelled {
		return x, ProtocolDoc{}, ErrConflict
	}
	if s.Draw == nil {
		return x, ProtocolDoc{}, ErrTryLater
	}
	loc := s.lang(ctx, lang)
	t := func(key string, data map[string]any) string { return s.protocolText(loc, key, data) }
	area := func(v int64) string {
		return t("area", map[string]any{"N": FormatAmount(loc, "", Amount{V: v, Unit: UnitArea})})
	}
	out := ProtocolDoc{Lang: loc, Draft: m.State != MeetingClosed, Trial: m.Settings.Trial, MeetingProtocol: m.Protocol,
		Organisation: m.Organisation, Title: m.Title, HeldOn: m.HeldOn, HeldAt: m.HeldAt, Place: m.Place, SurveyFrom: m.SurveyFrom,
		SurveyTo: m.SurveyTo, Surveyor: m.Surveyor, CourseText: pagemd.Blocks(m.Protocol.Course), Answers: m.Settings.Answers, Made: s.local(s.Now())}
	res := x.results()
	took := func(bs []MeetingBallot) string {
		p := meetingTurnout(x.premises, res.Turnout.Area, bs)
		return t("took", map[string]any{"Owners": p.Owners, "Area": area(p.Voted), "Percent": cutPercent(loc, p.Voted, p.Area)})
	}
	fact := func(key, value string) { out.Facts = append(out.Facts, ProtocolFact{t("fact."+key, nil), value}) }
	fact("premises", t("premises", map[string]any{"N": res.Turnout.Premises, "Area": area(res.Turnout.Area)}))
	if res.OwnersTotal > 0 {
		fact("owners", FormatAmount(loc, "", Amount{V: res.OwnersTotal, Unit: UnitCount}))
	}
	fact("atMeeting", took(byWay(x.ballots, BallotMeeting)))
	fact("bySurvey", took(byWay(x.ballots, BallotSheet)))
	fact("together", took(x.ballots))
	for i, q := range m.Questions {
		r := res.Questions[i]
		pq := ProtocolQuestion{Number: i + 1, Title: q.Title, Resolution: pagemd.Blocks(q.Resolution), Withdrawn: q.Withdrawn}
		if q.Withdrawn {
			pq.Verdict = t("verdict.withdrawn", nil)
			out.Questions = append(out.Questions, pq)
			continue
		}
		cell := func(v int64) string {
			n := FormatAmount(loc, "", Amount{V: v, Unit: UnitCount})
			if r.Base == BaseArea {
				n = area(v)
			}
			return n + " (" + cutPercent(loc, v, r.Total) + ")"
		}
		row := func(name string, c QuestionResult, total bool) {
			x := ProtocolRow{Name: name, Cells: []string{cell(c.For), cell(c.Against)}, Total: total}
			if m.Settings.Answers.Abstain != "" {
				x.Cells = append(x.Cells, cell(c.Abstain))
			}
			pq.Rows = append(pq.Rows, x)
		}
		// Owners are counted once however they voted, so only areas add up by the way of voting.
		if at := countQuestion(q, i+1, byWay(x.ballots, BallotMeeting), r.Total, true); r.Base == BaseArea && at.For+at.Against+at.Abstain > 0 && q.OnSheet {
			row(t("row.atMeeting", nil), at, false)
			row(t("row.bySurvey", nil), countQuestion(q, i+1, byWay(x.ballots, BallotSheet), r.Total, true), false)
		}
		row(t("row.together", nil), r, true)
		pq.Rule = t("rule."+r.Base, map[string]any{"Percent": q.Majority, "Total": area(r.Total), "Owners": r.Total})
		pq.Verdict = t("verdict."+r.Verdict, nil)
		out.Questions = append(out.Questions, pq)
	}
	n := res.Turnout
	if n.Sheets > 0 {
		out.Attached = append(out.Attached, t("attached.sheets", map[string]any{"N": n.Sheets, "Electronic": n.Electronic, "Paper": n.Sheets - n.Electronic}))
	}
	if n.Invalid > 0 {
		out.Attached = append(out.Attached, t("attached.invalid", map[string]any{"N": n.Invalid}))
	}
	if n.Sheets+n.AtMeeting > 0 {
		out.Attached = append(out.Attached, t("attached.votes", nil))
	}
	return x, out, nil
}

// ProtocolPDF draws the protocol. It names nobody but those who sign it.
func (s *MeetingService) ProtocolPDF(ctx context.Context, id int64, lang string) ([]byte, error) {
	_, p, err := s.protocol(ctx, id, lang)
	if err != nil {
		return nil, err
	}
	return s.Draw.ProtocolPDF(ctx, p)
}

// VoteListPDF draws the list of who voted how; taking it goes to the audit log.
func (s *MeetingService) VoteListPDF(ctx context.Context, id int64, lang string, a Actor) ([]byte, error) {
	x, p, err := s.protocol(ctx, id, lang)
	if err != nil {
		return nil, err
	}
	p.Votes = s.voteList(p.Lang, x)
	b, err := s.Draw.ProtocolPDF(ctx, p)
	if err != nil {
		return nil, err
	}
	return b, s.audit(ctx, a, ActMeetingVoteList, id, map[string]any{"title": x.m.Title})
}

func (s *MeetingService) voteList(loc string, x voting) []ProtocolVote {
	numbers := map[int64]int{}
	for i, q := range x.m.Questions {
		numbers[q.ID] = i + 1
	}
	order, houses := map[int64]int{}, map[string]bool{}
	for i, p := range x.premises {
		order[p.ID] = i
		houses[p.House] = true
	}
	type line struct {
		at int
		ProtocolVote
	}
	var ls []line
	for _, b := range x.ballots {
		if !b.Counts() {
			continue
		}
		way := b.Way
		if b.SignDocID != 0 {
			way = "electronic"
		}
		for _, sh := range b.Shares {
			v := ProtocolVote{Premise: PremiseLabel(s.I18n, loc, sh.Type, sh.Number), Voter: sh.OwnerName,
				Area: FormatAmount(loc, "", Amount{V: sh.Weight(), Unit: UnitArea}), How: s.protocolText(loc, "way."+way, nil), Answers: map[int]string{}}
			if len(houses) > 1 && sh.House != "" {
				v.Premise = sh.House + ", " + v.Premise
			}
			if sh.Share.Num != sh.Share.Den {
				v.Area += " (" + sh.Share.String() + ")"
			}
			if b.Signer != "" {
				v.Voter = s.protocolText(loc, "rep", map[string]any{"Owner": sh.OwnerName, "Name": b.Signer})
			}
			if b.Document != "" {
				v.Voter += ", " + b.Document
			}
			if b.SignedOn != "" {
				v.How += ", " + localDay(b.SignedOn, loc)
			}
			for q, a := range b.Answers {
				v.Answers[numbers[q]] = a
			}
			ls = append(ls, line{order[sh.PremiseID], v})
		}
	}
	slices.SortStableFunc(ls, func(a, b line) int { return a.at - b.at })
	out := make([]ProtocolVote, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.ProtocolVote)
	}
	return out
}

// SendProtocol makes the closed voting's protocol a document for signature of these people. The text of a document
// never changes, so it is sent once the count is final.
func (s *MeetingService) SendProtocol(ctx context.Context, id int64, userIDs []int64, lang string, a Actor) (int64, error) {
	if on, err := s.signingOn(ctx); err != nil {
		return 0, err
	} else if !on {
		return 0, ErrModuleOff
	}
	x, p, err := s.protocol(ctx, id, lang)
	if err != nil {
		return 0, err
	}
	if x.m.State != MeetingClosed {
		return 0, ErrConflict
	}
	b, err := s.Draw.ProtocolPDF(ctx, p)
	if err != nil {
		return 0, err
	}
	title := strings.TrimSpace(s.protocolText(p.Lang, "docTitle", map[string]any{"Title": s.shownTitle(x.m, p.Lang), "Number": p.Number}))
	if r := []rune(title); len(r) > MaxSignTitleLen {
		title = string(r[:MaxSignTitleLen])
	}
	d, err := s.Signatures.Create(ctx, SignDocInput{Title: title, UserIDs: userIDs,
		File: UploadFile{Name: fmt.Sprintf("protocol-%d.pdf", id), Data: b}}, a)
	if err != nil {
		return 0, err
	}
	return d.ID, s.setProtocol(ctx, id, a, map[string]any{"document": d.ID}, func(m *Meeting) error {
		if m.State != MeetingClosed {
			return ErrConflict
		}
		m.Protocol.DocumentID = d.ID
		return nil
	})
}
