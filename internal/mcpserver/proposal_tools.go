package mcpserver

import (
	"context"
	"encoding/json"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// proposalRef is how a change that waits for an admin answers.
type proposalRef struct {
	ID       int64  `json:"id"`
	Status   string `json:"status" jsonschema:"pending until an admin decides"`
	AdminURL string `json:"admin_url" jsonschema:"where an admin applies or rejects it: give it to the admin"`
	Summary  string `json:"summary"`
}

type (
	proposalListIn struct {
		Status string `json:"status,omitempty" jsonschema:"pending, applied, rejected, superseded, expired or failed; omit for all"`
		Offset int    `json:"offset,omitempty"`
		Limit  int    `json:"limit,omitempty" jsonschema:"1..100, default 50"`
	}
	proposalOut struct {
		ID       int64      `json:"id"`
		Kind     string     `json:"kind"`
		Target   string     `json:"target"`
		Status   string     `json:"status" jsonschema:"pending, applied, rejected, superseded (a newer proposal on the same target replaced it), expired (14 days without a decision) or failed (it became impossible; see result)"`
		Summary  string     `json:"summary"`
		Note     string     `json:"note,omitempty"`
		AdminURL string     `json:"admin_url"`
		Created  time.Time  `json:"created_at"`
		Decided  *time.Time `json:"decided_at,omitempty"`
		Comment  string     `json:"comment,omitempty" jsonschema:"the deciding admin's comment"`
		Preview  any        `json:"preview,omitempty" jsonschema:"what applying would do, as last checked"`
		Result   any        `json:"result,omitempty" jsonschema:"what applying did, or why it failed"`
		Payload  any        `json:"payload,omitempty"`
	}
	proposalListOut struct {
		Proposals []proposalOut `json:"proposals"`
		Total     int           `json:"total"`
	}
	proposalGetIn struct {
		ID int64 `json:"id"`
	}
)

func decodeJSON(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	_ = json.Unmarshal(raw, &v)
	return v
}

func (t tools) toProposal(p domain.Proposal, full bool) proposalOut {
	o := proposalOut{ID: p.ID, Kind: p.Kind, Target: p.Target, Status: string(p.Status), Summary: p.Summary, Note: p.Note,
		AdminURL: t.d.Proposals.AdminURL(p.ID), Created: p.Created, Decided: p.Decided, Comment: p.Comment}
	if full {
		o.Preview, o.Result, o.Payload = decodeJSON(p.Preview), decodeJSON(p.Result), decodeJSON(p.Payload)
		// The agent never learns about people (D3): role.assign's preview names the person found for the panel.
		if domain.ProposalHidesPreview(p.Kind) {
			o.Preview, o.Result = nil, nil
			// No MCP tool returns a person's phone: the payload keeps the role id and shows the phone masked.
			if m, ok := o.Payload.(map[string]any); ok {
				if ph, ok := m["phone"].(string); ok {
					m["phone"] = domain.MaskPhone(ph)
				}
			}
		}
	}
	return o
}

// propose records a change for an admin to decide on.
func (t tools) propose(ctx context.Context, kind, target string, payload any, note string, a domain.Actor) (proposalRef, error) {
	if t.d.Proposals == nil {
		return proposalRef{}, plainError("this change needs an admin's approval, and proposals are not available on this server; ask the admin to do it in the panel")
	}
	p, err := t.d.Proposals.Propose(ctx, kind, target, payload, note, a)
	if err != nil {
		return proposalRef{}, err
	}
	return proposalRef{ID: p.ID, Status: string(p.Status), AdminURL: t.d.Proposals.AdminURL(p.ID), Summary: p.Summary}, nil
}

func (t tools) proposeVisibility(ctx context.Context, key string, v domain.Visibility, readers *domain.Permission, note string, a domain.Actor) (proposalRef, error) {
	return t.propose(ctx, domain.ProposalDataVisibility, "data:"+key, domain.DataVisibilityPayload{Key: key, Visibility: v, Readers: readers}, note, a)
}

func (t tools) addProposals(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "proposal_list", Description: "List the changes you proposed (deletes, wider visibility) with their status, newest first. An admin applies or rejects each in the panel."},
		handler(t, func(ctx context.Context, a domain.Actor, in proposalListIn) (proposalListOut, error) {
			if in.Limit < 0 || in.Limit > 100 || in.Offset < 0 {
				return proposalListOut{}, inputError("limit must be 1..100 and offset at least 0")
			}
			f := domain.ProposalFilter{Status: domain.ProposalStatus(in.Status), GrantID: a.GrantID, Limit: in.Limit, Offset: in.Offset}
			if a.GrantID == 0 {
				f.UserID = *a.UserID
			}
			list, total, err := t.d.Proposals.List(ctx, f)
			out := proposalListOut{Proposals: make([]proposalOut, 0, len(list)), Total: total}
			for _, p := range list {
				out.Proposals = append(out.Proposals, t.toProposal(p, false))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "proposal_get", Description: "Read one of your proposals: its status, what it would do (preview), the admin's comment and, once applied or failed, the result."},
		handler(t, func(ctx context.Context, a domain.Actor, in proposalGetIn) (proposalOut, error) {
			p, err := t.d.Proposals.Get(ctx, in.ID)
			if err != nil {
				return proposalOut{}, err
			}
			if p.UserID != *a.UserID || (a.GrantID != 0 && p.GrantID != 0 && p.GrantID != a.GrantID) {
				return proposalOut{}, domain.ErrNotFound
			}
			return t.toProposal(p, true), nil
		}))
}
