package domain

import (
	"context"
	"errors"
	"slices"
)

// PenaltyView is a penalty with its chat rows and, when the account is
// linked, the user it belongs to.
type PenaltyView struct {
	Penalty
	Rows   []PenaltyChat
	UserID *int64
}

// State is the penalty's overall state: pending or active while any row is,
// else the state of its last row.
func (v PenaltyView) State() PenaltyState {
	var last PenaltyState
	for _, r := range v.Rows {
		if r.State == PenaltyActive {
			return PenaltyActive
		}
		if r.State == PenaltyPending {
			last = PenaltyPending
		} else if last != PenaltyPending {
			last = r.State
		}
	}
	return last
}

// PenaltyDetail is everything about one penalty.
type PenaltyDetail struct {
	PenaltyView
	// RowErrors is the last error of a failed action per row id.
	RowErrors map[int64]string
	// Notice is how the notice to the person stands: pending, sent, failed, or "" when none is sent.
	Notice OutboxState
	// NoticeOff: no notice was queued because notices were off when it was given.
	NoticeOff bool
	Audit     []AuditEntry
	// Appeal is the person's appeal; nil when none (or the bot still waits for its text).
	Appeal *PenaltyAppeal
	// AppealDelivery is how the decision reached the person: pending, sent, failed, or "".
	AppealDelivery OutboxState
}

// PenaltyPerson is a messenger account as the penalties module knows it.
type PenaltyPerson struct {
	Messenger, ExternalUserID string
	Name, Username            string
	UserID                    *int64
	Seen                      []SeenMember
}

func (s *PenaltyService) view(ctx context.Context, p Penalty) (PenaltyView, error) {
	rows, err := s.R.Penalties.Chats(ctx, p.ID)
	if err != nil {
		return PenaltyView{}, err
	}
	v := PenaltyView{Penalty: p, Rows: rows}
	ch, err := s.R.Channels.GetByExternal(ctx, p.Messenger, p.ExternalUserID)
	switch {
	case err == nil:
		v.UserID = &ch.UserID
	case !errors.Is(err, ErrNotFound):
		return PenaltyView{}, err
	}
	return v, nil
}

func (s *PenaltyService) views(ctx context.Context, ps []Penalty) ([]PenaltyView, error) {
	out := make([]PenaltyView, 0, len(ps))
	for _, p := range ps {
		v, err := s.view(ctx, p)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// List returns penalties newest first with the total count.
func (s *PenaltyService) List(ctx context.Context, f PenaltyFilter) ([]PenaltyView, int, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return nil, 0, err
	}
	ps, total, err := s.R.Penalties.List(ctx, f)
	if err != nil {
		return nil, 0, err
	}
	vs, err := s.views(ctx, ps)
	return vs, total, err
}

// Detail returns one penalty with its delivery and audit.
func (s *PenaltyService) Detail(ctx context.Context, id int64) (PenaltyDetail, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return PenaltyDetail{}, err
	}
	p, err := s.R.Penalties.Get(ctx, id)
	if err != nil {
		return PenaltyDetail{}, err
	}
	v, err := s.view(ctx, p)
	if err != nil {
		return PenaltyDetail{}, err
	}
	d := PenaltyDetail{PenaltyView: v, RowErrors: map[int64]string{}}
	for _, r := range v.Rows {
		as, err := s.R.Penalties.Actions(ctx, r.ID)
		if err != nil {
			return PenaltyDetail{}, err
		}
		for _, a := range as {
			if a.State == OutboxFailed {
				d.RowErrors[r.ID] = a.LastError
			}
			if a.Op == OpNotify && d.Notice == "" {
				d.Notice = OutboxPending
			}
		}
	}
	d.NoticeOff = d.Notice == "" && p.ConfirmBy == nil && !slices.ContainsFunc(v.Rows, func(r PenaltyChat) bool {
		return r.State == PenaltyPending || r.State == PenaltyFailed || r.State == PenaltyCancelled
	})
	items, err := s.R.Outbox.ListByOrigin(ctx, PenaltyNoticeOrigin(p.ID))
	if err != nil {
		return PenaltyDetail{}, err
	}
	if len(items) > 0 {
		d.Notice = items[len(items)-1].State
	}
	if d.Appeal, d.AppealDelivery, err = s.appealOf(ctx, p.ID); err != nil {
		return PenaltyDetail{}, err
	}
	d.Audit, _, err = s.R.Audit.List(ctx, AuditFilter{Target: PenaltyTarget(p.ID)})
	return d, err
}

// Person returns what is known about an account and one page of its
// penalties (limit 0 = all) with their total.
func (s *PenaltyService) Person(ctx context.Context, messenger, externalUserID string, limit, offset int) (PenaltyPerson, []PenaltyView, int, error) {
	vs, total, err := s.List(ctx, PenaltyFilter{Messenger: messenger, ExternalUserID: externalUserID, Limit: limit, Offset: offset})
	if err != nil {
		return PenaltyPerson{}, nil, 0, err
	}
	seen, err := s.R.Penalties.SeenMembers(ctx, messenger, externalUserID)
	if err != nil {
		return PenaltyPerson{}, nil, 0, err
	}
	who := PenaltyPerson{Messenger: messenger, ExternalUserID: externalUserID, Seen: seen}
	if len(seen) > 0 {
		who.Name, who.Username = seen[0].Name, seen[0].Username
	} else if len(vs) > 0 {
		who.Name, who.Username = vs[0].NameSnapshot, vs[0].UsernameSnapshot
	}
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalUserID)
	switch {
	case err == nil:
		who.UserID = &ch.UserID
	case !errors.Is(err, ErrNotFound):
		return PenaltyPerson{}, nil, 0, err
	}
	return who, vs, total, nil
}

// ForUser returns one page of the penalties of a user's linked accounts,
// newest first (limit 0 = all), with their total.
func (s *PenaltyService) ForUser(ctx context.Context, userID int64, limit, offset int) ([]PenaltyView, int, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return nil, 0, err
	}
	chans, err := s.R.Channels.ListByUser(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	var out []PenaltyView
	for _, c := range chans {
		vs, _, err := s.List(ctx, PenaltyFilter{Messenger: c.Type, ExternalUserID: c.ExternalID})
		if err != nil {
			return nil, 0, err
		}
		out = append(out, vs...)
	}
	slices.SortStableFunc(out, func(a, b PenaltyView) int { return b.CreatedAt.Compare(a.CreatedAt) })
	total := len(out)
	out = out[min(offset, total):]
	if limit > 0 {
		out = out[:min(limit, len(out))]
	}
	return out, total, nil
}
