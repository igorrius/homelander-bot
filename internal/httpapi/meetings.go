package httpapi

import (
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// General meetings (#109): the agenda, the voting's settings, the sheet and who votes. Every route needs
// meetings.manage.

func registerMeetingsAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Meetings == nil {
		return
	}
	p := domain.PermMeetingsManage
	routes["GET /api/v1/admin/meetings"] = adminRoute{p, h.meetings}
	routes["POST /api/v1/admin/meetings"] = adminRoute{p, h.createMeeting}
	routes["POST /api/v1/admin/meetings/files"] = adminRoute{p, h.uploadMeetingFile}
	routes["GET /api/v1/admin/meetings/{id}"] = adminRoute{p, h.getMeeting}
	routes["PUT /api/v1/admin/meetings/{id}"] = adminRoute{p, h.saveMeeting}
	routes["DELETE /api/v1/admin/meetings/{id}"] = adminRoute{p, h.deleteMeeting}
	routes["POST /api/v1/admin/meetings/{id}/start"] = adminRoute{p, h.startMeeting}
	routes["POST /api/v1/admin/meetings/{id}/cancel"] = adminRoute{p, h.cancelMeeting}
	routes["GET /api/v1/admin/meetings/{id}/voters"] = adminRoute{p, h.meetingVoters}
	routes["GET /api/v1/admin/meetings/{id}/sheet"] = adminRoute{p, h.meetingSheet}
	routes["GET /api/v1/admin/meetings/{id}/sheet/preview"] = adminRoute{p, h.meetingSheetPreview}
	registerMeetingVotes(h, routes)
}

// maxMeetingBody fits an agenda of the largest size.
const maxMeetingBody = 4 << 20

type meetingFileDTO struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
}

type meetingQuestionDTO struct {
	ID         int64            `json:"id"`
	Title      string           `json:"title"`
	Resolution string           `json:"resolution"`
	Counting   string           `json:"counting"`
	Majority   int              `json:"majority"`
	OnSheet    bool             `json:"onSheet"`
	Withdrawn  bool             `json:"withdrawn"`
	Files      []meetingFileDTO `json:"files"`
}

type meetingRowDTO struct {
	ID           int64      `json:"id"`
	Title        string     `json:"title"`
	State        string     `json:"state"`
	HeldOn       string     `json:"heldOn"`
	SurveyFrom   string     `json:"surveyFrom"`
	SurveyTo     string     `json:"surveyTo"`
	QuestionsNum int        `json:"questionCount"`
	StartedAt    *time.Time `json:"startedAt"`
	CancelledAt  *time.Time `json:"cancelledAt"`
	ClosedAt     *time.Time `json:"closedAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type meetingRollDTO struct {
	Premises  int   `json:"premises"`
	Area      int64 `json:"area"`
	Votes     int   `json:"votes"`
	Owners    int   `json:"owners"`
	Weight    int64 `json:"weight"`
	Confirmed int   `json:"confirmed"`
	Pending   int   `json:"pending"`
}

type meetingDTO struct {
	meetingRowDTO
	Organisation string                 `json:"organisation"`
	HeldAt       string                 `json:"heldAt"`
	Place        string                 `json:"place"`
	Intro        string                 `json:"intro"`
	Surveyor     string                 `json:"surveyor"`
	CancelReason string                 `json:"cancelReason"`
	Settings     domain.MeetingSettings `json:"settings"`
	Rev          int                    `json:"rev"`
	Questions    []meetingQuestionDTO   `json:"questions"`
	Roll         meetingRollDTO         `json:"roll"`
	Issues       []domain.MeetingIssue  `json:"issues"`
	Ready        bool                   `json:"ready"`
}

func toMeetingRow(m domain.Meeting) meetingRowDTO {
	return meetingRowDTO{ID: m.ID, Title: m.Title, State: m.State, HeldOn: m.HeldOn, SurveyFrom: m.SurveyFrom, SurveyTo: m.SurveyTo,
		QuestionsNum: len(m.Questions), StartedAt: m.StartedAt, CancelledAt: m.CancelledAt, ClosedAt: m.ClosedAt, UpdatedAt: m.UpdatedAt}
}

func (h handlerCtx) meetingFile(r *http.Request, f domain.StoredFile) meetingFileDTO {
	viewer := int64(0)
	if u, ok := CurrentUser(r); ok {
		viewer = u.ID
	}
	return meetingFileDTO{ID: f.ID, Name: f.FileName, ContentType: f.ContentType, Size: f.Size, URL: h.api.Meetings.Files.FileURL(f.ID, viewer)}
}

func (h handlerCtx) writeMeeting(w http.ResponseWriter, r *http.Request, status int, v domain.MeetingView) {
	x := v.Roll
	out := meetingDTO{meetingRowDTO: toMeetingRow(v.Meeting), Organisation: v.Organisation, HeldAt: v.HeldAt, Place: v.Place,
		Intro: v.Intro, Surveyor: v.Surveyor, CancelReason: v.CancelReason, Settings: v.Settings, Rev: v.Rev,
		Questions: []meetingQuestionDTO{}, Issues: v.Issues, Ready: v.Ready(),
		Roll: meetingRollDTO{Premises: x.Premises, Area: x.Area, Votes: x.Votes, Owners: x.Owners, Weight: x.Weight,
			Confirmed: x.Confirmed, Pending: x.Pending}}
	s := &out.Settings
	s.HouseIDs, s.FieldIDs, s.Types = noNil(s.HouseIDs), noNil(s.FieldIDs), noNil(s.Types)
	for _, q := range v.Questions {
		d := meetingQuestionDTO{ID: q.ID, Title: q.Title, Resolution: q.Resolution, Counting: q.Counting, Majority: q.Majority,
			OnSheet: q.OnSheet, Withdrawn: q.Withdrawn, Files: []meetingFileDTO{}}
		for _, f := range q.Files {
			d.Files = append(d.Files, h.meetingFile(r, f))
		}
		out.Questions = append(out.Questions, d)
	}
	WriteJSON(w, status, out)
}

// noNil keeps an empty list a list in JSON.
func noNil[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}

func (h handlerCtx) meetings(w http.ResponseWriter, r *http.Request) {
	ms, err := h.api.Meetings.List(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]meetingRowDTO, 0, len(ms))
	for _, m := range ms {
		out = append(out, toMeetingRow(m))
	}
	WriteJSON(w, http.StatusOK, out)
}

// createMeeting makes a draft; "from" copies the texts, questions and settings of an earlier meeting.
func (h handlerCtx) createMeeting(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		From  int64  `json:"from"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Meetings.Create(r.Context(), in.Title, in.From, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusCreated, v)
}

func (h handlerCtx) getMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Meetings.View(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

type saveMeetingDTO struct {
	Rev          int                    `json:"rev"`
	Title        string                 `json:"title"`
	Organisation string                 `json:"organisation"`
	HeldOn       string                 `json:"heldOn"`
	HeldAt       string                 `json:"heldAt"`
	Place        string                 `json:"place"`
	SurveyFrom   string                 `json:"surveyFrom"`
	SurveyTo     string                 `json:"surveyTo"`
	Intro        string                 `json:"intro"`
	Surveyor     string                 `json:"surveyor"`
	Settings     domain.MeetingSettings `json:"settings"`
	Questions    []struct {
		ID         int64   `json:"id"`
		Title      string  `json:"title"`
		Resolution string  `json:"resolution"`
		Counting   string  `json:"counting"`
		Majority   int     `json:"majority"`
		OnSheet    bool    `json:"onSheet"`
		Withdrawn  bool    `json:"withdrawn"`
		FileIDs    []int64 `json:"fileIds"`
	} `json:"questions"`
}

// saveMeeting replaces a draft as a whole; 409 when someone saved it since "rev" or the voting started.
func (h handlerCtx) saveMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in saveMeetingDTO
	if err := decodeLimit(r, &in, maxMeetingBody); err != nil {
		h.fail(w, err)
		return
	}
	m := domain.Meeting{ID: id, Rev: in.Rev, Title: in.Title, Organisation: in.Organisation, HeldOn: in.HeldOn, HeldAt: in.HeldAt,
		Place: in.Place, SurveyFrom: in.SurveyFrom, SurveyTo: in.SurveyTo, Intro: in.Intro, Surveyor: in.Surveyor, Settings: in.Settings}
	for _, q := range in.Questions {
		x := domain.MeetingQuestion{ID: q.ID, Title: q.Title, Resolution: q.Resolution, Counting: q.Counting, Majority: q.Majority,
			OnSheet: q.OnSheet, Withdrawn: q.Withdrawn}
		for _, f := range q.FileIDs {
			x.Files = append(x.Files, domain.StoredFile{ID: f})
		}
		m.Questions = append(m.Questions, x)
	}
	v, err := h.api.Meetings.Save(r.Context(), m, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

func (h handlerCtx) uploadMeetingFile(w http.ResponseWriter, r *http.Request) {
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxDocumentSize)
	if !ok {
		return
	}
	f, err := h.api.Meetings.Upload(r.Context(), domain.UploadFile{Name: name, Data: data}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, h.meetingFile(r, f))
}

func (h handlerCtx) deleteMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Meetings.Delete(r.Context(), id, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) startMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Rev int `json:"rev"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	v, err := h.api.Meetings.Start(r.Context(), id, in.Rev, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

func (h handlerCtx) cancelMeeting(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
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
	v, err := h.api.Meetings.Cancel(r.Context(), id, in.Reason, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

type meetingVoterDTO struct {
	OwnershipID int64                 `json:"ownershipId"`
	OwnerID     int64                 `json:"ownerId"`
	PremiseID   int64                 `json:"premiseId"`
	Owner       string                `json:"owner"`
	House       string                `json:"house"`
	Number      string                `json:"number"`
	Type        domain.PremiseType    `json:"type"`
	Area        int64                 `json:"area"`
	Share       string                `json:"share"`
	Weight      int64                 `json:"weight"`
	Rep         string                `json:"rep"`
	Fields      []domain.MeetingField `json:"fields"`
}

func (h handlerCtx) meetingVoters(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	vs, total, err := h.api.Meetings.Voters(r.Context(), id, q.Get("q"), limit, offset)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]meetingVoterDTO, 0, len(vs))
	for _, v := range vs {
		items = append(items, meetingVoterDTO{OwnershipID: v.OwnershipID, OwnerID: v.OwnerID, PremiseID: v.PremiseID, Owner: v.OwnerName,
			House: v.House, Number: v.Number, Type: v.Type, Area: v.Area, Share: v.Share.String(),
			Weight: domain.VotersWeight([]domain.MeetingVoter{v}), Rep: v.RepName, Fields: noNil(v.Fields)})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// sheetFail answers a drawing that did not happen.
func (h handlerCtx) sheetFail(w http.ResponseWriter, err error) {
	if errors.Is(err, domain.ErrReportBusy) {
		WriteError(w, http.StatusServiceUnavailable, "report_busy")
		return
	}
	h.fail(w, err)
}

// meetingSheet is the sheet as a PDF to print: blank, or filled in for the ownership record in ?ownership.
func (h handlerCtx) meetingSheet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	own := int64(0)
	if s := r.URL.Query().Get("ownership"); s != "" {
		if own, err = strconv.ParseInt(s, 10, 64); err != nil || own <= 0 {
			h.fail(w, errBadRequest)
			return
		}
	}
	b, err := h.api.Meetings.SheetPDF(r.Context(), id, own, r.URL.Query().Get("lang"), h.actor(r))
	if err != nil {
		h.sheetFail(w, err)
		return
	}
	name := fmt.Sprintf("voting-sheet-%d.pdf", id)
	if own != 0 {
		name = fmt.Sprintf("voting-sheet-%d-%d.pdf", id, own)
	}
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

// meetingSheetPreview is the sheet's pages as PNG data URLs; ?sample=1 fills them in for an invented owner.
func (h handlerCtx) meetingSheetPreview(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	pics, err := h.api.Meetings.SheetPreview(r.Context(), id, r.URL.Query().Get("sample") != "", r.URL.Query().Get("lang"))
	if err != nil {
		h.sheetFail(w, err)
		return
	}
	pages := make([]string, 0, len(pics))
	for _, p := range pics {
		pages = append(pages, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(p))
	}
	w.Header().Set("Cache-Control", "private, no-store")
	WriteJSON(w, http.StatusOK, map[string]any{"pages": pages})
}
