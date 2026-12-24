package domain

import (
	"context"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposal kinds of the meetings module: what an agent can only ask for.
const (
	ProposalMeetingStart  = "meetings.start"
	ProposalMeetingCancel = "meetings.cancel"
	ProposalMeetingDelete = "meetings.delete"
	ProposalMeetingClose  = "meetings.close"
)

// MeetingProposal is the payload of every meetings proposal. Rev is the revision the agent saw (start), Reason why the
// voting is cancelled.
type MeetingProposal struct {
	ID     int64  `json:"id"`
	Rev    int    `json:"rev,omitempty"`
	Reason string `json:"reason,omitempty"`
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
				if v.State != state || (name == ProposalMeetingStart && v.Rev != in.Rev) {
					return nil, "", ErrConflict
				}
				if name == ProposalMeetingStart && !v.Ready() {
					for _, i := range v.Issues {
						if i.Blocks {
							return nil, "", &ValidationError{Fields: map[string]string{"issues": i.Code}}
						}
					}
				}
				summary := name + " " + v.Title
				if tr != nil {
					summary = tr.T(lang, "proposal.summary."+text, map[string]any{"title": s.shownTitle(v.Meeting, lang), "tell": v.Tell}, nil)
				}
				return MeetingProposalPreview{ID: v.ID, Title: v.Title, State: v.State, HeldOn: v.HeldOn, Questions: len(v.Questions),
					Premises: v.Roll.Premises, Votes: v.Roll.Votes, Reason: in.Reason, Issues: v.Issues}, summary, nil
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
		ProposalMeetingDelete: kind(ProposalMeetingDelete, "meeting_delete", MeetingDraft, func(ctx context.Context, in MeetingProposal, a Actor) error {
			return s.Delete(ctx, in.ID, a)
		}),
	}
}
