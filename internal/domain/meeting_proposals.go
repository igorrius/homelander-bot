package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposal kinds of the meetings module: what an agent can only ask for.
const (
	ProposalMeetingStart  = "meetings.start"
	ProposalMeetingCancel = "meetings.cancel"
	ProposalMeetingDelete = "meetings.delete"
	ProposalMeetingClose  = "meetings.close"
	// ProposalMeetingSends replaces the rules that send reports; ProposalMeetingSend sends one's reports now.
	ProposalMeetingSends = "meetings.sends"
	ProposalMeetingSend  = "meetings.send"
)

// MeetingProposal is the payload of every meetings proposal. Rev is the revision the agent saw (start), Reason why the
// voting is cancelled.
type MeetingProposal struct {
	ID     int64  `json:"id"`
	Rev    int    `json:"rev,omitempty"`
	Reason string `json:"reason,omitempty"`
	// Sends are the new rules, SendID the rule to send now.
	Sends  []MeetingSend `json:"sends,omitempty"`
	SendID int64         `json:"sendId,omitempty"`
}

// MeetingProposalPreview is what the admin sees before applying.
type MeetingProposalPreview struct {
	ID        int64          `json:"id"`
	Title     string         `json:"title"`
	State     string         `json:"state"`
	HeldOn    string         `json:"heldOn"`
	Questions int            `json:"questions"`
	Premises  int            `json:"premises"`
	Votes     int            `json:"votes"`
	Reason    string         `json:"reason"`
	Issues    []MeetingIssue `json:"issues"`
	Sends     []SendPreview  `json:"sends"`
}

// SendPreview is a rule for sending reports in words.
type SendPreview struct {
	Report  string   `json:"report"`
	At      string   `json:"at"`
	OnClose bool     `json:"onClose"`
	Active  bool     `json:"active"`
	To      []string `json:"to"` // labels, after a section's name for the sections' reports
}

// sendsPreview checks the rules of a proposal and names where they send.
func (s *MeetingService) sendsPreview(ctx context.Context, name string, v MeetingView, in MeetingProposal) ([]SendPreview, error) {
	out := []SendPreview{}
	xs := in.Sends
	switch name {
	case ProposalMeetingSends:
		if err := s.cleanSends(ctx, v.Meeting, xs); err != nil {
			return nil, err
		}
	case ProposalMeetingSend:
		x, err := s.send(ctx, in.ID, in.SendID)
		if err != nil {
			return nil, err
		}
		xs = []MeetingSend{x}
	default:
		return out, nil
	}
	secs, err := s.Sections(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	for _, x := range xs {
		p := SendPreview{Report: x.Report, At: x.At, OnClose: x.OnClose, Active: x.Active, To: []string{}}
		to := x.Sections
		if x.Report != MeetingReportSection {
			to = []MeetingSendTo{{LabelIDs: x.LabelIDs}}
		}
		for _, t := range to {
			names := []string{}
			for _, id := range t.LabelIDs {
				if l, err := s.R.Labels.Get(ctx, id); err == nil {
					names = append(names, l.Name)
				} else if !errors.Is(err, ErrNotFound) {
					return nil, err
				}
			}
			line := strings.Join(names, ", ")
			if i := slices.IndexFunc(secs, func(g MeetingSection) bool { return g.Key == t.Section }); i >= 0 {
				line = secs[i].Name + ": " + line
			}
			if line != "" {
				p.To = append(p.To, line)
			}
		}
		out = append(out, p)
	}
	return out, nil
}

// MeetingProposalKinds are the proposals about meetings.
func MeetingProposalKinds(s *MeetingService, tr *i18n.Bundle) map[string]ProposalKind {
	kind := func(name, text, state string, apply func(ctx context.Context, in MeetingProposal, a Actor) error) ProposalKind {
		return ProposalKind{
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in MeetingProposal
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				v, err := s.View(ctx, in.ID)
				if err != nil {
					return nil, "", err
				}
				if (v.State != state && state != "") || (state == "" && v.State == MeetingCancelled) ||
					(name == ProposalMeetingSend && v.State == MeetingDraft) || (name == ProposalMeetingStart && v.Rev != in.Rev) {
					return nil, "", ErrConflict
				}
				if name == ProposalMeetingStart && !v.Ready() {
					for _, i := range v.Issues {
						if i.Blocks {
							return nil, "", &ValidationError{Fields: map[string]string{"issues": i.Code}}
						}
					}
				}
				sends, err := s.sendsPreview(ctx, name, v, in)
				if err != nil {
					return nil, "", err
				}
				summary := name + " " + v.Title
				if tr != nil {
					summary = tr.T(lang, "proposal.summary."+text, map[string]any{"title": s.shownTitle(v.Meeting, lang), "tell": v.Tell}, nil)
				}
				return MeetingProposalPreview{ID: v.ID, Title: v.Title, State: v.State, HeldOn: v.HeldOn, Questions: len(v.Questions),
					Premises: v.Roll.Premises, Votes: v.Roll.Votes, Reason: in.Reason, Issues: v.Issues, Sends: sends}, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in MeetingProposal
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				if err := apply(ctx, in, a); err != nil {
					return nil, err
				}
				return map[string]any{"id": in.ID}, nil
			},
		}
	}
	return map[string]ProposalKind{
		ProposalMeetingStart: kind(ProposalMeetingStart, "meeting_start", MeetingDraft, func(ctx context.Context, in MeetingProposal, a Actor) error {
			_, err := s.Start(ctx, in.ID, in.Rev, a)
			return err
		}),
		ProposalMeetingCancel: kind(ProposalMeetingCancel, "meeting_cancel", MeetingOpen, func(ctx context.Context, in MeetingProposal, a Actor) error {
			_, err := s.Cancel(ctx, in.ID, in.Reason, a)
			return err
		}),
		ProposalMeetingClose: kind(ProposalMeetingClose, "meeting_close", MeetingOpen, func(ctx context.Context, in MeetingProposal, a Actor) error {
			_, err := s.Close(ctx, in.ID, a)
			return err
		}),
		ProposalMeetingSends: kind(ProposalMeetingSends, "meeting_sends", "", func(ctx context.Context, in MeetingProposal, a Actor) error {
			_, err := s.SaveSends(ctx, in.ID, in.Sends, a)
			return err
		}),
		ProposalMeetingSend: kind(ProposalMeetingSend, "meeting_send", "", func(ctx context.Context, in MeetingProposal, a Actor) error {
			_, err := s.SendNow(ctx, in.ID, in.SendID, a)
			return err
		}),
		ProposalMeetingDelete: kind(ProposalMeetingDelete, "meeting_delete", MeetingDraft, func(ctx context.Context, in MeetingProposal, a Actor) error {
			return s.Delete(ctx, in.ID, a)
		}),
	}
}
