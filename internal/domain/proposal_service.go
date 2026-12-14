package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// ErrProposalChanged means what a proposal would do changed since the admin
// looked: the stored preview is updated and the admin decides again.
var ErrProposalChanged = errors.New("proposal_changed")

// ProposalService keeps the changes agents propose until an admin applies or
// rejects them (MCP design §5). Kinds are plugged in by the services that own
// the data (DataService for data.*, the stock for stock.*).
type ProposalService struct {
	R             Repos
	Now           Clock
	Kinds         map[string]ProposalKind
	Notifier      *Notifier
	I18n          *i18n.Bundle
	DefaultLocale func(context.Context) string
	PublicURL     string
}

func (s *ProposalService) lang(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

// AdminURL is where an admin decides on proposal id.
func (s *ProposalService) AdminURL(id int64) string {
	return strings.TrimRight(s.PublicURL, "/") + "/admin/proposals/" + strconv.FormatInt(id, 10)
}

func (s *ProposalService) audit(ctx context.Context, a Actor, action string, p Proposal, details map[string]any) error {
	d := map[string]any{"kind": p.Kind, "target": p.Target, "summary": p.Summary}
	if p.Client != "" {
		d["agent"] = p.Client
	}
	for k, v := range details {
		d[k] = v
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: action,
		Target: "proposal:" + strconv.FormatInt(p.ID, 10), Details: a.AuditDetails(d), IP: a.IP})
}

func mustJSON(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("null")
	}
	return b
}

// PreviewHash identifies a preview, so the panel can say which one the admin saw.
func PreviewHash(preview json.RawMessage) string {
	sum := sha256.Sum256(preview)
	return hex.EncodeToString(sum[:8])
}

// Propose records a change an agent asks for. A pending proposal of the same
// kind and target is superseded. The admin behind the agent gets a message in
// the bot with a link to it. a must be an MCP actor.
func (s *ProposalService) Propose(ctx context.Context, kind, target string, payload any, note string, a Actor) (Proposal, error) {
	k, ok := s.Kinds[kind]
	if !ok || a.UserID == nil {
		return Proposal{}, ErrInvalidRequest
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxProposalNote {
		return Proposal{}, &ValidationError{Fields: map[string]string{"note": "too_long"}}
	}
	raw := mustJSON(payload)
	preview, summary, err := k.Check(ctx, raw, s.lang(ctx))
	if err != nil {
		return Proposal{}, err
	}
	p := Proposal{Kind: kind, Target: target, Payload: raw, Preview: mustJSON(preview), Summary: summary, Note: note,
		Status: ProposalPending, UserID: *a.UserID, GrantID: a.GrantID, Client: a.Client, Created: s.Now()}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.R.Proposals.PendingFor(ctx, kind, target)
		if err != nil {
			return err
		}
		for _, o := range old {
			o.Status = ProposalSuperseded
			if err := s.R.Proposals.Update(ctx, o); err != nil {
				return err
			}
		}
		if err := s.R.Proposals.Create(ctx, &p); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActProposalCreated, p, map[string]any{"note": note}); err != nil {
			return err
		}
		if err := s.tell(ctx, p); err != nil {
			return err
		}
		if k.Proposed != nil {
			return k.Proposed(ctx, p, a)
		}
		return nil
	})
	return p, err
}

// tell queues a bot message about a new proposal to the admin behind the agent.
func (s *ProposalService) tell(ctx context.Context, p Proposal) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	u, err := s.R.Users.Get(ctx, p.UserID)
	if err != nil {
		return err
	}
	loc := s.I18n.Pick(u.Locale, s.lang(ctx))
	text := s.I18n.T(loc, "proposal.notice", map[string]any{"agent": html.EscapeString(p.Client), "summary": html.EscapeString(p.Summary)}, nil)
	m := linkMessage(text, s.I18n.T(loc, "proposal.open", nil, nil), s.AdminURL(p.ID))
	m.HTML = true // the notice is Telegram HTML (<b>), its values escaped
	_, err = s.Notifier.SendToUser(ctx, u.ID, m, "proposal:"+strconv.FormatInt(p.ID, 10))
	return err
}

// expire marks pending proposals older than ProposalTTL as expired.
func (s *ProposalService) expire(ctx context.Context) error {
	_, err := s.R.Proposals.ExpirePending(ctx, s.Now().Add(-ProposalTTL))
	return err
}

// Get returns one proposal.
func (s *ProposalService) Get(ctx context.Context, id int64) (Proposal, error) {
	if err := s.expire(ctx); err != nil {
		return Proposal{}, err
	}
	return s.R.Proposals.Get(ctx, id)
}

// GetFor returns one proposal to viewer in the panel: a proposal of a kind viewer may not decide is ErrNotFound.
func (s *ProposalService) GetFor(ctx context.Context, id int64, viewer User) (Proposal, error) {
	p, err := s.Get(ctx, id)
	if err != nil {
		return Proposal{}, err
	}
	if !MayDecideProposal(viewer, p.Kind) {
		return Proposal{}, ErrNotFound
	}
	return p, nil
}

// List returns proposals, newest first, and how many match.
func (s *ProposalService) List(ctx context.Context, f ProposalFilter) ([]Proposal, int, error) {
	if err := s.expire(ctx); err != nil {
		return nil, 0, err
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 50
	}
	return s.R.Proposals.List(ctx, f)
}

// ListFor is List for viewer in the panel: only the kinds viewer may decide.
func (s *ProposalService) ListFor(ctx context.Context, f ProposalFilter, viewer User) ([]Proposal, int, error) {
	f.Kinds = proposalKindsFor(viewer)
	return s.List(ctx, f)
}

// PendingCount is how many proposals wait for a decision, of every kind.
func (s *ProposalService) PendingCount(ctx context.Context) (int, error) {
	return s.R.Proposals.CountPending(ctx, s.Now().Add(-ProposalTTL))
}

// PendingCountFor is how many proposals wait for viewer: only the kinds viewer may decide, as ListFor lists them.
func (s *ProposalService) PendingCountFor(ctx context.Context, viewer User) (int, error) {
	kinds := proposalKindsFor(viewer)
	switch {
	case kinds == nil: // the Administrator: every kind
		return s.PendingCount(ctx)
	case len(kinds) == 0:
		return 0, nil
	}
	_, n, err := s.List(ctx, ProposalFilter{Status: ProposalPending, Kinds: kinds, Limit: 1})
	return n, err
}

// Recheck computes what proposal id would do now and stores it. A proposal
// that became impossible is marked failed with the reason.
func (s *ProposalService) Recheck(ctx context.Context, id int64) (Proposal, error) {
	var p Proposal
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.pending(ctx, id, nil); err != nil {
			return err
		}
		return s.refresh(ctx, &p)
	})
	return p, err
}

// pending loads proposal id and refuses one that is no longer pending. With a decider, it first refuses one the
// decider may not decide (ErrNotFound, as GetFor answers: its existence is not told), before anything about the
// proposal is told.
func (s *ProposalService) pending(ctx context.Context, id int64, decider *Actor) (Proposal, error) {
	if err := s.expire(ctx); err != nil {
		return Proposal{}, err
	}
	p, err := s.R.Proposals.Get(ctx, id)
	if err != nil {
		return p, err
	}
	if decider != nil {
		if err := s.mayDecide(ctx, *decider, p.Kind); err != nil {
			return Proposal{}, err
		}
	}
	if p.Status != ProposalPending {
		return p, ErrConflict
	}
	return p, nil
}

// mayDecide refuses an actor who may not decide a proposal of kind: one without a user (ErrForbidden), or whose user
// lacks the kind's permission (ProposalPermission; ErrNotFound, so a proposal of another area stays unseen).
func (s *ProposalService) mayDecide(ctx context.Context, a Actor, kind string) error {
	if a.UserID == nil {
		return ErrForbidden
	}
	u, err := actingUser(ctx, s.R, a)
	if err != nil {
		return err
	}
	if !MayDecideProposal(u, kind) {
		return ErrNotFound
	}
	return nil
}

// refresh re-checks p against the current state and stores the result.
func (s *ProposalService) refresh(ctx context.Context, p *Proposal) error {
	k, ok := s.Kinds[p.Kind]
	if !ok {
		return ErrNotFound
	}
	preview, summary, err := k.Check(ctx, p.Payload, s.lang(ctx))
	if err != nil {
		var ve *ValidationError
		if !errors.As(err, &ve) && !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrOwned) && !errors.Is(err, ErrConflict) {
			return err
		}
		now := s.Now()
		p.Status, p.Decided, p.Result = ProposalFailed, &now, mustJSON(map[string]string{"error": failReason(err)})
		return s.R.Proposals.Update(ctx, *p)
	}
	p.Preview, p.Summary = mustJSON(preview), summary
	return s.R.Proposals.Update(ctx, *p)
}

func failReason(err error) string {
	var ve *ValidationError
	if errors.As(err, &ve) {
		parts := make([]string, 0, len(ve.Fields))
		for f, r := range ve.Fields {
			parts = append(parts, f+": "+r)
		}
		return strings.Join(parts, ", ")
	}
	switch {
	case errors.Is(err, ErrNotFound):
		return "not_found"
	case errors.Is(err, ErrOwned):
		return "owned"
	}
	return "conflict"
}

// Apply does what proposal id asks, as a, who must hold the permission of the proposal's kind
// (ProposalPermission; ErrNotFound otherwise, as for a proposal that does not exist). seen is the PreviewHash of the
// preview the admin looked at: when the change would now do something else,
// the new preview is stored and ErrProposalChanged returned, so the admin
// decides on what will really happen. A proposal that became impossible is
// marked failed and ErrConflict returned.
func (s *ProposalService) Apply(ctx context.Context, id int64, seen string, a Actor) (Proposal, error) {
	var p Proposal
	var outcome error
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.pending(ctx, id, &a); err != nil {
			return err
		}
		before := PreviewHash(p.Preview)
		if err := s.refresh(ctx, &p); err != nil {
			return err
		}
		if p.Status == ProposalFailed {
			outcome = ErrConflict
			return nil
		}
		if PreviewHash(p.Preview) != before || seen != before {
			outcome = ErrProposalChanged
			return nil
		}
		result, err := s.Kinds[p.Kind].Apply(ctx, p.Payload, a)
		if err != nil {
			return err
		}
		now := s.Now()
		p.Status, p.Decided, p.DecidedBy, p.Result = ProposalApplied, &now, a.UserID, mustJSON(result)
		if err := s.R.Proposals.Update(ctx, p); err != nil {
			return err
		}
		return s.audit(ctx, a, ActProposalApplied, p, nil)
	})
	if err == nil {
		err = outcome
	}
	return p, err
}

// Reject turns proposal id down with an optional comment the agent reads. a must hold the permission of the
// proposal's kind (ErrNotFound otherwise).
func (s *ProposalService) Reject(ctx context.Context, id int64, comment string, a Actor) (Proposal, error) {
	comment = strings.TrimSpace(comment)
	if utf8.RuneCountInString(comment) > maxProposalComment {
		return Proposal{}, &ValidationError{Fields: map[string]string{"comment": "too_long"}}
	}
	var p Proposal
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if p, err = s.pending(ctx, id, &a); err != nil {
			return err
		}
		now := s.Now()
		p.Status, p.Decided, p.DecidedBy, p.Comment = ProposalRejected, &now, a.UserID, comment
		if err := s.R.Proposals.Update(ctx, p); err != nil {
			return err
		}
		return s.audit(ctx, a, ActProposalRejected, p, map[string]any{"comment": comment})
	})
	return p, err
}
