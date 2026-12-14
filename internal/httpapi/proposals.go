package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerProposals adds the panel's routes for agents' proposals.
func registerProposals(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Proposals == nil {
		return
	}
	// Any role reaches them; the service shows and decides only the kinds the person holds the permission of
	// (domain.ProposalPermission).
	routes["GET /api/v1/admin/proposals"] = adminRoute{domain.PermStaff, h.listProposals}
	routes["GET /api/v1/admin/proposals/{id}"] = adminRoute{domain.PermStaff, h.getProposal}
	routes["POST /api/v1/admin/proposals/{id}/apply"] = adminRoute{domain.PermStaff, h.applyProposal}
	routes["POST /api/v1/admin/proposals/{id}/reject"] = adminRoute{domain.PermStaff, h.rejectProposal}
}

type proposalDTO struct {
	ID          int64           `json:"id"`
	Kind        string          `json:"kind"`
	Target      string          `json:"target"`
	Status      string          `json:"status"`
	Summary     string          `json:"summary"`
	Note        string          `json:"note"`
	Agent       string          `json:"agent"`
	User        *userRef        `json:"user"`
	CreatedAt   time.Time       `json:"createdAt"`
	DecidedAt   *time.Time      `json:"decidedAt"`
	DecidedBy   *userRef        `json:"decidedBy"`
	Comment     string          `json:"comment"`
	Preview     json.RawMessage `json:"preview"`
	PreviewHash string          `json:"previewHash"`
	Result      json.RawMessage `json:"result"`
}

func rawOrNull(b json.RawMessage) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("null")
	}
	return b
}

func (n *namer) toProposal(r *http.Request, p domain.Proposal) proposalDTO {
	uid := p.UserID
	return proposalDTO{ID: p.ID, Kind: p.Kind, Target: p.Target, Status: string(p.Status), Summary: p.Summary, Note: p.Note,
		Agent: p.Client, User: n.ref(r.Context(), &uid), CreatedAt: p.Created, DecidedAt: p.Decided,
		DecidedBy: n.ref(r.Context(), p.DecidedBy), Comment: p.Comment, Preview: rawOrNull(p.Preview),
		PreviewHash: domain.PreviewHash(p.Preview), Result: rawOrNull(p.Result)}
}

func (h handlerCtx) listProposals(w http.ResponseWriter, r *http.Request) {
	f := domain.ProposalFilter{Status: domain.ProposalStatus(r.URL.Query().Get("status"))}
	f.Limit, f.Offset = page(r)
	viewer, _ := CurrentUser(r)
	list, total, err := h.api.Proposals.ListFor(r.Context(), f, viewer)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	items := make([]proposalDTO, 0, len(list))
	for _, p := range list {
		items = append(items, n.toProposal(r, p))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// getProposal returns one proposal; a pending one is checked against the
// current state first, so the admin sees what applying would do now.
func (h handlerCtx) getProposal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	viewer, _ := CurrentUser(r)
	p, err := h.api.Proposals.GetFor(r.Context(), id, viewer)
	if err == nil && p.Status == domain.ProposalPending {
		p, err = h.api.Proposals.Recheck(r.Context(), id)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeProposal(w, r, http.StatusOK, "", p)
}

// writeProposal answers with a proposal; a non-empty code makes it an error
// answer that still carries the proposal (changed meanwhile, or failed).
func (h handlerCtx) writeProposal(w http.ResponseWriter, r *http.Request, status int, code string, p domain.Proposal) {
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	body := map[string]any{"proposal": n.toProposal(r, p)}
	if code != "" {
		body["error"] = map[string]any{"code": code}
	}
	WriteJSON(w, status, body)
}

func (h handlerCtx) applyProposal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		PreviewHash string `json:"previewHash"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Proposals.Apply(r.Context(), id, in.PreviewHash, h.actor(r))
	switch {
	case errors.Is(err, domain.ErrProposalChanged):
		h.writeProposal(w, r, http.StatusConflict, "proposal_changed", p)
	case errors.Is(err, domain.ErrConflict) && p.ID != 0:
		h.writeProposal(w, r, http.StatusConflict, "proposal_"+string(p.Status), p)
	case err != nil:
		h.fail(w, err)
	default:
		h.writeProposal(w, r, http.StatusOK, "", p)
	}
}

func (h handlerCtx) rejectProposal(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Comment string `json:"comment"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	p, err := h.api.Proposals.Reject(r.Context(), id, in.Comment, h.actor(r))
	if errors.Is(err, domain.ErrConflict) && p.ID != 0 {
		h.writeProposal(w, r, http.StatusConflict, "proposal_"+string(p.Status), p)
		return
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.writeProposal(w, r, http.StatusOK, "", p)
}
