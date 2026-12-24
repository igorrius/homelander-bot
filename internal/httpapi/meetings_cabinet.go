package httpapi

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// General meetings in the cabinet (#109): a resident reads the questions and, with a confirmed share, votes. The sheet
// is signed through /me/signatures/{documentId}.

func registerMeetingsCabinet(h handlerCtx) {
	if h.api.Meetings == nil {
		return
	}
	m := h.s.API()
	m.Handle("GET /api/v1/me/meetings", RequireUser(http.HandlerFunc(h.myMeetings)))
	m.Handle("GET /api/v1/me/meetings/{id}", RequireUser(http.HandlerFunc(h.myMeeting)))
	m.Handle("GET /api/v1/me/meetings/{id}/turnout", RequireUser(http.HandlerFunc(h.myMeetingTurnout)))
	m.Handle("GET /api/v1/me/meetings/{id}/report", RequireUser(http.HandlerFunc(h.myMeetingReport)))
	m.Handle("GET /api/v1/me/meetings/{id}/votes/{vote}/sheet", RequireUser(http.HandlerFunc(h.myMeetingSheet)))
	m.Handle("POST /api/v1/me/meetings/{id}/votes/{vote}/sheet", RequireUser(http.HandlerFunc(h.prepareMeetingSheet)))
}

type myESheetDTO struct {
	DocumentID int64             `json:"documentId"`
	State      string            `json:"state"`
	Refused    string            `json:"refused"`
	Answers    []ballotAnswerDTO `json:"answers"`
	CreatedAt  time.Time         `json:"createdAt"`
}

func toMyESheet(m domain.Meeting, e domain.MeetingESheet) myESheetDTO {
	return myESheetDTO{DocumentID: e.DocumentID, State: e.State(), Refused: e.Refused, Answers: answersInOrder(m, e.Answers), CreatedAt: e.CreatedAt}
}

func answersInOrder(m domain.Meeting, as map[int64]string) []ballotAnswerDTO {
	out := []ballotAnswerDTO{}
	for _, q := range m.Questions {
		if a := as[q.ID]; a != "" {
			out = append(out, ballotAnswerDTO{q.ID, a})
		}
	}
	return out
}

// myBallotDTO is the vote that counts; answers is null when a representative looks at the owner's own vote.
type myBallotDTO struct {
	Way        string            `json:"way"`
	Electronic bool              `json:"electronic"`
	DocumentID int64             `json:"documentId"`
	SignedOn   string            `json:"signedOn"`
	Answers    []ballotAnswerDTO `json:"answers"`
}

type myVoteDTO struct {
	ID     int64            `json:"id"`
	Owner  string           `json:"owner"`
	Rep    bool             `json:"rep"`
	Shares []ballotShareDTO `json:"shares"`
	Weight int64            `json:"weight"`
	Ballot *myBallotDTO     `json:"ballot"`
	Sheet  *myESheetDTO     `json:"sheet"`
	No     string           `json:"no"`
}

type myMeetingRowDTO struct {
	meetingRowDTO
	Votes []myVoteDTO `json:"votes"`
}

func toMyVotes(m domain.Meeting, vs []domain.MyVote) []myVoteDTO {
	out := []myVoteDTO{}
	for _, v := range vs {
		d := myVoteDTO{ID: v.Key, Owner: v.Owner, Rep: v.Rep, Shares: []ballotShareDTO{}, Weight: v.Weight, No: v.No}
		for _, s := range v.Shares {
			d.Shares = append(d.Shares, toBallotShare(s))
		}
		if b := v.Ballot; b != nil {
			d.Ballot = &myBallotDTO{Way: b.Way, Electronic: b.SignDocID != 0, SignedOn: b.SignedOn}
			if !v.HideAnswers {
				d.Ballot.Answers, d.Ballot.DocumentID = answersInOrder(m, b.Answers), b.SignDocID
			}
		}
		if v.Sheet != nil {
			e := toMyESheet(m, *v.Sheet)
			d.Sheet = &e
		}
		out = append(out, d)
	}
	return out
}

func (h handlerCtx) myMeetings(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	ms, err := h.api.Meetings.MyMeetings(r.Context(), u)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]myMeetingRowDTO, 0, len(ms))
	for _, m := range ms {
		out = append(out, myMeetingRowDTO{toMeetingRow(m.Meeting), toMyVotes(m.Meeting, m.Votes)})
	}
	w.Header().Set("Cache-Control", "private, no-store")
	WriteJSON(w, http.StatusOK, out)
}

// myTurnoutDTO is the turnout residents see: nothing about how the board keeps the sheets.
type myTurnoutDTO struct {
	Premises int   `json:"premises"`
	Full     int   `json:"full"`
	Part     int   `json:"part"`
	Area     int64 `json:"area"`
	Voted    int64 `json:"voted"`
}

// myQuestionDTO is a question to read: its draft decision comes drawn, as residents never edit it.
type myQuestionDTO struct {
	meetingQuestionDTO
	HTML string `json:"html"`
}

type myMeetingDTO struct {
	myMeetingRowDTO
	Organisation string                  `json:"organisation"`
	HeldAt       string                  `json:"heldAt"`
	Place        string                  `json:"place"`
	IntroHTML    string                  `json:"introHtml"`
	Surveyor     string                  `json:"surveyor"`
	CancelReason string                  `json:"cancelReason"`
	Answers      domain.MeetingAnswers   `json:"answers"`
	Revote       bool                    `json:"revote"`
	Questions    []myQuestionDTO         `json:"questions"`
	Results      []domain.QuestionResult `json:"results"` // null: not shown yet
	Turnout      *myTurnoutDTO           `json:"turnout"`
	SeeTurnout   bool                    `json:"seeTurnout"`
}

func (h handlerCtx) myMeeting(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	m, err := h.api.Meetings.MyMeeting(r.Context(), u, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := myMeetingDTO{myMeetingRowDTO: myMeetingRowDTO{toMeetingRow(m.Meeting), toMyVotes(m.Meeting, m.Votes)}, Organisation: m.Organisation,
		HeldAt: m.HeldAt, Place: m.Place, IntroHTML: pagemd.Render(m.Intro).HTML, Surveyor: m.Surveyor, CancelReason: m.CancelReason, Answers: m.Settings.Answers,
		Revote: m.Settings.Revote, Questions: []myQuestionDTO{}, SeeTurnout: m.SeeTurnout}
	for _, q := range h.meetingQuestions(r, m.Questions) {
		out.Questions = append(out.Questions, myQuestionDTO{q, pagemd.Render(q.Resolution).HTML})
	}
	if x := m.Results; x != nil {
		out.Results = x.Questions
		out.Turnout = &myTurnoutDTO{x.Turnout.Premises, x.Turnout.Full, x.Turnout.Part, x.Turnout.Area, x.Turnout.Voted}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) myMeetingTurnout(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	u, _ := CurrentUser(r)
	h.writeTurnout(w, r, id, func(ctx context.Context, id int64, q, state string, limit, offset int) ([]domain.PremiseTurnout, int, error) {
		return h.api.Meetings.ResidentTurnout(ctx, u, id, q, state, limit, offset)
	})
}

func meetingVote(r *http.Request) (id, vote int64, err error) {
	if id, err = pathID(r, "id"); err != nil {
		return
	}
	vote, err = pathID(r, "vote")
	return
}

// myMeetingSheet is the person's own sheet to print and fill in by hand.
func (h handlerCtx) myMeetingSheet(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, vote, err := meetingVote(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	b, err := h.api.Meetings.MySheetPDF(r.Context(), u, id, vote)
	if err != nil {
		h.sheetFail(w, err)
		return
	}
	writeSheet(w, r, fmt.Sprintf("voting-sheet-%d-%d.pdf", id, vote), b)
}

// prepareMeetingSheet makes the sheet with the person's answers, to look through and sign.
func (h handlerCtx) prepareMeetingSheet(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, vote, err := meetingVote(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Answers []ballotAnswerDTO `json:"answers"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	as := map[int64]string{}
	for _, a := range in.Answers {
		as[a.QuestionID] = a.Answer
	}
	e, err := h.api.Meetings.PrepareSheet(r.Context(), u, id, vote, as)
	if err != nil {
		h.sheetFail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toMyESheet(domain.Meeting{}, e))
}

// writeSheet sends a sheet this server drew.
func writeSheet(w http.ResponseWriter, r *http.Request, name string, b []byte) {
	disposition := "inline"
	if r.URL.Query().Get("download") != "" {
		disposition = "attachment"
	}
	hd := w.Header()
	hd.Set("Content-Type", "application/pdf")
	hd.Set("Content-Length", strconv.Itoa(len(b)))
	hd.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Content-Security-Policy", documentCSP)
	hd.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b) //nolint:gosec // G705: a PDF this server drew, sent as application/pdf with nosniff
}
