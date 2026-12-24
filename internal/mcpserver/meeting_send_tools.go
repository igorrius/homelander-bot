package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The rules that send a meeting's reports to chats, through MCP (#109). Changing them and sending now write to people,
// so both are proposals.

type meetingSendTo struct {
	Section  string  `json:"section" jsonschema:"the section's key from sections of meeting_sends_get"`
	LabelIDs []int64 `json:"label_ids"`
}

type meetingSendIO struct {
	ID       int64           `json:"id,omitempty" jsonschema:"keep it when changing a rule; leave it out for a new one"`
	Report   string          `json:"report" jsonschema:"all (the whole voting), section (each section's own report) or public (turnout and decisions alone, for people outside)"`
	At       string          `json:"at,omitempty" jsonschema:"HH:MM, every day of the survey; empty: no daily report"`
	OnClose  bool            `json:"on_close,omitempty" jsonschema:"send the final results once the voting is closed"`
	Off      bool            `json:"off,omitempty" jsonschema:"the rule is kept but sends nothing"`
	LabelIDs []int64         `json:"label_ids,omitempty" jsonschema:"for all and public: the labels (label_list) whose chats and people get it"`
	Sections []meetingSendTo `json:"sections,omitempty" jsonschema:"for section: which section's report goes to which labels"`
	LastAt   string          `json:"last_at,omitempty" jsonschema:"in answers only: when it was last sent"`
	LastTo   int             `json:"last_to,omitempty" jsonschema:"in answers only: to how many chats and people"`
	Error    string          `json:"error,omitempty" jsonschema:"in answers only: why the last sending reached nobody: no_chats, no_sections or failed"`
}

type meetingSendsOut struct {
	Rules    []meetingSendIO         `json:"rules"`
	Sections []domain.MeetingSection `json:"sections" jsonschema:"the entrances and houses whose premises vote; none in a trial voting"`
}

type meetingSendsIn struct {
	ID    int64           `json:"id"`
	Rules []meetingSendIO `json:"rules" jsonschema:"all the rules, in order: one left out is deleted"`
	Note  string          `json:"note,omitempty" jsonschema:"why, for the admin"`
}

type meetingSendNowIn struct {
	ID     int64  `json:"id"`
	RuleID int64  `json:"rule_id" jsonschema:"from meeting_sends_get"`
	Note   string `json:"note,omitempty" jsonschema:"why, for the admin"`
}

func (t tools) addMeetingSends(s *mcp.Server) {
	d := t.d.Meetings
	ask := func(ctx context.Context, kind string, p domain.MeetingProposal, note string, a domain.Actor) (proposalRef, error) {
		if t.d.Proposals == nil {
			return proposalRef{}, domain.ErrForbidden
		}
		return t.propose(ctx, kind, domain.MeetingTarget(p.ID), p, note, a)
	}
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_sends_get", Description: "Get the rules that send a voting's reports to chats, how the " +
		"last sending went, and the sections (entrances, houses) a report can be about."},
		handler(t, func(ctx context.Context, _ domain.Actor, in meetingIDIn) (meetingSendsOut, error) {
			xs, err := d.Sends(ctx, in.ID)
			if err != nil {
				return meetingSendsOut{}, err
			}
			out := meetingSendsOut{Rules: []meetingSendIO{}}
			for _, x := range xs {
				o := meetingSendIO{ID: x.ID, Report: x.Report, At: x.At, OnClose: x.OnClose, Off: !x.Active, LabelIDs: x.LabelIDs,
					LastAt: timeText(x.LastAt), LastTo: x.LastPlaces, Error: x.LastError}
				for _, t := range x.Sections {
					o.Sections = append(o.Sections, meetingSendTo(t))
				}
				out.Rules = append(out.Rules, o)
			}
			if out.Sections, err = d.Sections(ctx, in.ID); err != nil {
				return meetingSendsOut{}, err
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_sends_save", Description: "Ask an admin to change the rules that send a voting's reports " +
		"to chats: a proposal. They can change at any time, also while people vote. Chats get totals only, never premise numbers."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingSendsIn) (proposalRef, error) {
			p := domain.MeetingProposal{ID: in.ID, Sends: []domain.MeetingSend{}}
			for _, r := range in.Rules {
				x := domain.MeetingSend{ID: r.ID, Report: r.Report, At: r.At, OnClose: r.OnClose, Active: !r.Off, LabelIDs: r.LabelIDs}
				for _, t := range r.Sections {
					x.Sections = append(x.Sections, domain.MeetingSendTo(t))
				}
				p.Sends = append(p.Sends, x)
			}
			return ask(ctx, domain.ProposalMeetingSends, p, in.Note, a)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "meeting_send_now", Description: "Ask an admin to send one rule's reports to its chats now: a proposal."},
		handler(t, func(ctx context.Context, a domain.Actor, in meetingSendNowIn) (proposalRef, error) {
			return ask(ctx, domain.ProposalMeetingSend, domain.MeetingProposal{ID: in.ID, SendID: in.RuleID}, in.Note, a)
		}))
}
