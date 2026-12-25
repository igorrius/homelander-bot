package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Votes of a general meeting (#109). The totals and which premises took part need meetings.manage; how a person voted,
// and entering votes, meetings.votes.

func registerMeetingVotes(h handlerCtx, routes map[string]adminRoute) {
	manage, votes := domain.PermMeetingsManage, domain.PermMeetingsVotes
	routes["GET /api/v1/admin/meetings/{id}/results"] = adminRoute{manage, h.meetingResults}
	routes["GET /api/v1/admin/meetings/{id}/turnout"] = adminRoute{manage, h.meetingTurnout}
	routes["PUT /api/v1/admin/meetings/{id}/owners"] = adminRoute{manage, h.meetingOwners}
	routes["POST /api/v1/admin/meetings/{id}/close"] = adminRoute{manage, h.closeMeeting}
	routes["POST /api/v1/admin/meetings/{id}/reopen"] = adminRoute{manage, h.reopenMeeting}
	routes["GET /api/v1/admin/meetings/{id}/find-voters"] = adminRoute{votes, h.findMeetingVoters}
	routes["GET /api/v1/admin/meetings/{id}/ballots"] = adminRoute{votes, h.meetingBallots}
	routes["POST /api/v1/admin/meetings/{id}/ballots"] = adminRoute{votes, h.addMeetingBallot}
	routes["POST /api/v1/admin/meetings/{id}/ballots/{ballot}/annul"] = adminRoute{votes, h.annulMeetingBallot}
	routes["POST /api/v1/admin/meetings/{id}/ballots/{ballot}/scans"] = adminRoute{votes, h.addMeetingScans}
	routes["GET /api/v1/admin/meetings/{id}/ballots/{ballot}/copy"] = adminRoute{votes, h.meetingBallotSigned(false)}
	routes["GET /api/v1/admin/meetings/{id}/ballots/{ballot}/bundle"] = adminRoute{votes, h.meetingBallotSigned(true)}
	routes["POST /api/v1/admin/meetings/{id}/remind"] = adminRoute{manage, h.remindMeeting}
	registerMeetingReports(h, routes)
	registerMeetingProtocol(h, routes)
	routes["POST /api/v1/admin/meetings/scans"] = adminRoute{votes, h.uploadMeetingScan}
}

func (h handlerCtx) meetingResults(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	x, err := h.api.Meetings.Results(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	rem, err := h.api.Meetings.Reminders(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"reminders": map[string]any{"people": rem.People, "invitedAt": rem.InvitedAt, "remindedAt": rem.RemindedAt},
		"questions": noNil(x.Questions), "turnout": x.Turnout, "ownersTotal": x.OwnersTotal,
		"ownersKnown": x.OwnersKnown, "needOwners": x.NeedOwners})
}

type meetingPremiseDTO struct {
	PremiseID int64              `json:"premiseId"`
	House     string             `json:"house"`
	Number    string             `json:"number"`
	Type      domain.PremiseType `json:"type"`
	Area      int64              `json:"area"`
}

func toMeetingPremise(p domain.MeetingPremise) meetingPremiseDTO {
	return meetingPremiseDTO{PremiseID: p.ID, House: p.House, Number: p.Number, Type: p.Type, Area: p.Area}
}

// meetingTurnout lists the premises: ?state=full|part|none, ?q the start of a number.
func (h handlerCtx) meetingTurnout(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeTurnout(w, r, id, h.api.Meetings.Turnout)
}

type turnoutList func(ctx context.Context, id int64, q, state string, limit, offset int) ([]domain.PremiseTurnout, int, error)

func (h handlerCtx) writeTurnout(w http.ResponseWriter, r *http.Request, id int64, list turnoutList) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	ps, total, err := list(r.Context(), id, q.Get("q"), q.Get("state"), limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	type row struct {
		meetingPremiseDTO
		State string `json:"state"`
		Voted int64  `json:"voted"`
	}
	items := make([]row, 0, len(ps))
	for _, p := range ps {
		items = append(items, row{toMeetingPremise(p.MeetingPremise), p.State, p.Voted})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h handlerCtx) meetingOwners(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Owners int64 `json:"owners"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Meetings.SetOwnersTotal(r.Context(), id, in.Owners, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

func (h handlerCtx) closeMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Meetings.Close(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

func (h handlerCtx) reopenMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Meetings.Reopen(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

type voterStatusDTO struct {
	OwnershipID int64  `json:"ownershipId"`
	OwnerID     int64  `json:"ownerId"`
	Name        string `json:"name"`
	Rep         string `json:"rep"`
	Share       string `json:"share"`
	Weight      int64  `json:"weight"`
	Voted       string `json:"voted"`
	BallotID    int64  `json:"ballotId"`
	SheetDone   bool   `json:"sheetDone"`
}

// findMeetingVoters finds the premises and people to enter a vote for: ?q is the start of a number or a part of a name.
func (h handlerCtx) findMeetingVoters(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	ps, err := h.api.Meetings.FindVoters(r.Context(), id, r.URL.Query().Get("q"))
	if err != nil {
		h.fail(w, err)
		return
	}
	type row struct {
		meetingPremiseDTO
		Voters []voterStatusDTO `json:"voters"`
		Free   string           `json:"free"`
	}
	items := make([]row, 0, len(ps))
	for _, p := range ps {
		x := row{meetingPremiseDTO: toMeetingPremise(p.MeetingPremise), Voters: []voterStatusDTO{}, Free: p.Free}
		for _, v := range p.Voters {
			x.Voters = append(x.Voters, voterStatusDTO{OwnershipID: v.OwnershipID, OwnerID: v.OwnerID, Name: v.Name, Rep: v.RepName,
				Share: v.Share.String(), Weight: v.Weight, Voted: v.Voted, BallotID: v.BallotID, SheetDone: v.SheetDone})
		}
		items = append(items, x)
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

type ballotShareDTO struct {
	meetingPremiseDTO
	OwnershipID int64  `json:"ownershipId"`
	Owner       string `json:"owner"`
	Share       string `json:"share"`
	Weight      int64  `json:"weight"`
}

type ballotAnswerDTO struct {
	QuestionID int64  `json:"questionId"`
	Answer     string `json:"answer"`
}

type ballotDTO struct {
	ID          int64             `json:"id"`
	Way         string            `json:"way"`
	Electronic  bool              `json:"electronic"`
	SignedOn    string            `json:"signedOn"`
	Signer      string            `json:"signer"`
	Document    string            `json:"document"`
	Shares      []ballotShareDTO  `json:"shares"`
	Weight      int64             `json:"weight"`
	Answers     []ballotAnswerDTO `json:"answers"`
	Invalid     string            `json:"invalid"`
	Note        string            `json:"note"`
	Files       []meetingFileDTO  `json:"files"`
	CreatedAt   time.Time         `json:"createdAt"`
	AnnulledAt  *time.Time        `json:"annulledAt"`
	AnnulReason string            `json:"annulReason"`
	// Countersign is the status of the surveyor's signature under an electronic sheet, "" for none.
	Countersign string `json:"countersign"`
}

func toBallotShare(s domain.BallotShare) ballotShareDTO {
	return ballotShareDTO{meetingPremiseDTO: meetingPremiseDTO{PremiseID: s.PremiseID, House: s.House, Number: s.Number, Type: s.Type,
		Area: s.Area}, OwnershipID: s.OwnershipID, Owner: s.OwnerName, Share: s.Share.String(), Weight: s.Weight()}
}

func (h handlerCtx) toBallot(r *http.Request, b domain.MeetingBallot) ballotDTO {
	out := ballotDTO{ID: b.ID, Way: b.Way, Electronic: b.SignDocID != 0, SignedOn: b.SignedOn, Signer: b.Signer, Document: b.Document, Shares: []ballotShareDTO{},
		Weight: b.Weight(), Answers: []ballotAnswerDTO{}, Invalid: b.Invalid, Note: b.Note, Files: []meetingFileDTO{}, CreatedAt: b.CreatedAt,
		AnnulledAt: b.AnnulledAt, AnnulReason: b.AnnulReason, Countersign: b.Countersign}
	for _, s := range b.Shares {
		out.Shares = append(out.Shares, toBallotShare(s))
	}
	for q, a := range b.Answers {
		out.Answers = append(out.Answers, ballotAnswerDTO{q, a})
	}
	for _, f := range b.Files {
		out.Files = append(out.Files, h.meetingFile(r, f))
	}
	return out
}

// meetingBallots lists who voted how, the last entered first: ?q, ?state=counted|no_scan|electronic|invalid|annulled.
func (h handlerCtx) meetingBallots(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	bs, total, err := h.api.Meetings.Ballots(r.Context(), id, domain.BallotFilter{Q: q.Get("q"), State: q.Get("state"), Limit: limit, Offset: offset})
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]ballotDTO, 0, len(bs))
	for _, b := range bs {
		items = append(items, h.toBallot(r, b))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

type addBallotDTO struct {
	Way      string `json:"way"`
	SignedOn string `json:"signedOn"`
	Signer   string `json:"signer"`
	Document string `json:"document"`
	Shares   []struct {
		OwnershipID int64  `json:"ownershipId"`
		PremiseID   int64  `json:"premiseId"`
		OwnerName   string `json:"ownerName"`
		Share       string `json:"share"`
	} `json:"shares"`
	Answers []ballotAnswerDTO `json:"answers"`
	Invalid string            `json:"invalid"`
	Note    string            `json:"note"`
	FileIDs []int64           `json:"fileIds"`
	Replace bool              `json:"replace"`
}

func storedFiles(ids []int64) []domain.StoredFile {
	out := make([]domain.StoredFile, 0, len(ids))
	for _, id := range ids {
		out = append(out, domain.StoredFile{ID: id})
	}
	return out
}

func (h handlerCtx) addMeetingBallot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in addBallotDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	x := domain.BallotInput{Way: in.Way, SignedOn: in.SignedOn, Signer: in.Signer, Document: in.Document, Answers: map[int64]string{},
		Invalid: in.Invalid, Note: in.Note, Files: storedFiles(in.FileIDs), Replace: in.Replace}
	for _, s := range in.Shares {
		sh, _ := domain.ParseShare(s.Share) // an unreadable one is refused below as an invalid share
		x.Shares = append(x.Shares, domain.BallotShare{OwnershipID: s.OwnershipID, PremiseID: s.PremiseID, OwnerName: s.OwnerName, Share: sh})
	}
	for _, a := range in.Answers {
		x.Answers[a.QuestionID] = a.Answer
	}
	b, err := h.api.Meetings.AddBallot(r.Context(), id, x, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, h.toBallot(r, b))
}

func (h handlerCtx) annulMeetingBallot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	ballot, err := pathID(r, "ballot")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Meetings.AnnulBallot(r.Context(), id, ballot, in.Reason, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) addMeetingScans(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	ballot, err := pathID(r, "ballot")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		FileIDs []int64 `json:"fileIds"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Meetings.AddScans(r.Context(), id, ballot, storedFiles(in.FileIDs), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) uploadMeetingScan(w http.ResponseWriter, r *http.Request) {
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	f, err := h.api.Meetings.UploadScan(r.Context(), domain.UploadFile{Name: name, Data: data}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, h.meetingFile(r, f))
}

// meetingBallotSigned gives a vote signed in the cabinet: the sheet with stamps, or a ZIP with the sheet, the signature
// and the record of its check.
func (h handlerCtx) meetingBallotSigned(bundle bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathID(r, "id")
		if err != nil {
			h.fail(w, err)
			return
		}
		ballot, err := pathID(r, "ballot")
		if err != nil {
			h.fail(w, err)
			return
		}
		doc, err := h.api.Meetings.BallotDocument(r.Context(), id, ballot)
		switch {
		case err != nil:
			h.fail(w, err)
		case bundle:
			h.writeSignBundle(w, r, doc)
		default:
			h.writeSignCopy(w, r, doc)
		}
	}
}

func (h handlerCtx) remindMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := h.api.Meetings.Remind(r.Context(), id, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"people": n})
}
