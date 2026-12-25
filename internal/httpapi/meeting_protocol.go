package httpapi

import (
	"fmt"
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The end of a general meeting (#109): the surveyor's signature under the electronic sheets and the protocol. A sheet
// and the list of names show how people voted, so they need meetings.votes.

func registerMeetingProtocol(h handlerCtx, routes map[string]adminRoute) {
	manage, votes := domain.PermMeetingsManage, domain.PermMeetingsVotes
	routes["GET /api/v1/admin/meetings/{id}/countersign"] = adminRoute{votes, h.meetingCountersigns}
	routes["GET /api/v1/admin/meetings/{id}/countersign/{ballot}/document"] = adminRoute{votes, h.meetingCountersignPDF}
	routes["POST /api/v1/admin/meetings/{id}/countersign/{ballot}"] = adminRoute{votes, h.countersignMeeting}
	routes["PUT /api/v1/admin/meetings/{id}/protocol"] = adminRoute{manage, h.saveMeetingProtocol}
	routes["GET /api/v1/admin/meetings/{id}/protocol"] = adminRoute{manage, h.meetingProtocolPDF}
	routes["GET /api/v1/admin/meetings/{id}/protocol/votes"] = adminRoute{votes, h.meetingVoteList}
	routes["POST /api/v1/admin/meetings/{id}/protocol/send"] = adminRoute{manage, h.sendMeetingProtocol}
}

func (h handlerCtx) meetingCountersigns(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	x, err := h.api.Meetings.Countersigns(r.Context(), u, id)
	if err != nil {
		h.fail(w, err)
		return
	}
	type sheet struct {
		BallotID int64  `json:"ballotId"`
		Reason   string `json:"reason"`
	}
	left := make([]sheet, 0, len(x.Left))
	for _, c := range x.Left {
		left = append(left, sheet{c.BallotID, c.Reason})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"sheets": x.Sheets, "signed": x.Signed, "waiting": x.Waiting, "confirmDoc": x.ConfirmDoc,
		"left": left, "surveyor": x.Surveyor, "certName": x.CertName})
}

func ballotPath(r *http.Request) (id, ballot int64, err error) {
	if id, err = pathID(r, "id"); err != nil {
		return 0, 0, err
	}
	ballot, err = pathID(r, "ballot")
	return id, ballot, err
}

func (h handlerCtx) meetingCountersignPDF(w http.ResponseWriter, r *http.Request) {
	id, ballot, err := ballotPath(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	f, body, err := h.api.Meetings.CountersignPDF(r.Context(), id, ballot)
	if err != nil {
		h.fail(w, err)
		return
	}
	serveSignFile(w, r, f, body)
}

func (h handlerCtx) countersignMeeting(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	id, ballot, err := ballotPath(r)
	if err != nil {
		h.fail(w, err)
		return
	}
	data, name, ok := h.readUploadLimit(w, r, "file", domain.MaxSignatureSize)
	if !ok {
		return
	}
	g, err := h.api.Meetings.Countersign(r.Context(), u, id, ballot, domain.UploadFile{Name: name, Data: data}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toSignature(g))
}

func (h handlerCtx) saveMeetingProtocol(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in domain.MeetingProtocol
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Meetings.SaveProtocol(r.Context(), id, in, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeetingNow(w, r, id)
}

func (h handlerCtx) writeMeetingNow(w http.ResponseWriter, r *http.Request, id int64) {
	v, err := h.api.Meetings.View(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeMeeting(w, r, http.StatusOK, v)
}

func (h handlerCtx) meetingProtocolPDF(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	b, err := h.api.Meetings.ProtocolPDF(r.Context(), id, r.URL.Query().Get("lang"))
	if err != nil {
		h.sheetFail(w, err)
		return
	}
	writeSheet(w, r, fmt.Sprintf("protocol-%d.pdf", id), b)
}

func (h handlerCtx) meetingVoteList(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	b, err := h.api.Meetings.VoteListPDF(r.Context(), id, r.URL.Query().Get("lang"), h.actor(r))
	if err != nil {
		h.sheetFail(w, err)
		return
	}
	writeSheet(w, r, fmt.Sprintf("protocol-%d-votes.pdf", id), b)
}

// sendMeetingProtocol makes the protocol a document for signature, so it also needs signatures.manage.
func (h handlerCtx) sendMeetingProtocol(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if u, _ := CurrentUser(r); !u.Can(domain.PermSignaturesManage) {
		h.fail(w, domain.ErrForbidden)
		return
	}
	var in struct {
		UserIDs []int64 `json:"userIds"`
		Lang    string  `json:"lang"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Meetings.SendProtocol(r.Context(), id, in.UserIDs, in.Lang, h.actor(r)); err != nil {
		h.sheetFail(w, err)
		return
	}
	h.writeMeetingNow(w, r, id)
}
