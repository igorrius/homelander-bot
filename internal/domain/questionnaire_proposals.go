package domain

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposal kinds of questionnaires: an agent writes a draft, an admin publishes, closes or cancels it (#290).
const (
	ProposalQuestionnairePublish = "questionnaire.publish"
	ProposalQuestionnaireClose   = "questionnaire.close"
	ProposalQuestionnaireCancel  = "questionnaire.cancel"
)

// QuestionnaireProposalPayload names the questionnaire; Reason is a cancel's.
type QuestionnaireProposalPayload struct {
	ID     int64  `json:"id"`
	Reason string `json:"reason,omitempty"`
}

// QuestionnaireProposalPreview is the questionnaire as it is now, and how many it reaches.
type QuestionnaireProposalPreview struct {
	ID       int64     `json:"id"`
	Title    string    `json:"title"`
	State    QState    `json:"state"`
	Audience QAudience `json:"audience"`
	// Units is how many premises or people fill it in now; Submitted how many answered.
	Units     int    `json:"units"`
	Submitted int    `json:"submitted"`
	Questions int    `json:"questions"`
	Labels    int    `json:"labels"`
	Reason    string `json:"reason,omitempty"`
}

// QuestionnaireProposalKinds are the proposals of questionnaires.
func QuestionnaireProposalKinds(s *QuestionnaireService, tr *i18n.Bundle) map[string]ProposalKind {
	kind := func(name string, from QState, do func(ctx context.Context, in QuestionnaireProposalPayload, a Actor) error) ProposalKind {
		read := func(raw json.RawMessage) (QuestionnaireProposalPayload, error) {
			var in QuestionnaireProposalPayload
			err := json.Unmarshal(raw, &in)
			in.Reason = strings.TrimSpace(in.Reason)
			return in, err
		}
		return ProposalKind{
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				in, err := read(raw)
				if err != nil {
					return nil, "", err
				}
				q, err := s.Get(ctx, in.ID)
				if err != nil {
					return nil, "", err
				}
				if q.State != from {
					return nil, "", ErrConflict
				}
				switch name {
				case ProposalQuestionnairePublish:
					if err := s.check(ctx, &q, true); err != nil {
						return nil, "", err
					}
				case ProposalQuestionnaireCancel:
					if n := utf8.RuneCountInString(in.Reason); n == 0 || n > maxQReason {
						return nil, "", &ValidationError{Fields: map[string]string{"reason": map[bool]string{true: "required", false: "too_long"}[n == 0]}}
					}
				}
				p := QuestionnaireProposalPreview{ID: q.ID, Title: q.Title, State: q.State, Audience: q.Audience, Labels: len(q.LabelIDs),
					Reason: in.Reason}
				for _, pg := range q.Schema.Pages {
					for _, x := range pg.Questions {
						if x.Type.answered() {
							p.Questions++
						}
					}
				}
				st, err := s.Stats(ctx, q)
				if err != nil {
					return nil, "", err
				}
				p.Units, p.Submitted = st.Audience, st.Submitted
				summary := name
				if tr != nil {
					summary = tr.T(lang, "proposal.summary."+strings.ReplaceAll(name, ".", "_"), map[string]any{"title": q.Title,
						"units": strconv.Itoa(p.Units)}, nil)
				}
				return p, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				in, err := read(raw)
				if err != nil {
					return nil, err
				}
				if err := do(ctx, in, a); err != nil {
					return nil, err
				}
				q, err := s.Get(ctx, in.ID)
				return map[string]any{"id": in.ID, "state": string(q.State)}, err
			},
		}
	}
	return map[string]ProposalKind{
		ProposalQuestionnairePublish: kind(ProposalQuestionnairePublish, QDraft, func(ctx context.Context, in QuestionnaireProposalPayload, a Actor) error {
			return s.Publish(ctx, in.ID, a)
		}),
		ProposalQuestionnaireClose: kind(ProposalQuestionnaireClose, QOpen, func(ctx context.Context, in QuestionnaireProposalPayload, a Actor) error {
			return s.Close(ctx, in.ID, a)
		}),
		ProposalQuestionnaireCancel: kind(ProposalQuestionnaireCancel, QOpen, func(ctx context.Context, in QuestionnaireProposalPayload, a Actor) error {
			return s.Cancel(ctx, in.ID, in.Reason, a)
		}),
	}
}
