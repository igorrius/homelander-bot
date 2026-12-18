package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxLabelName = 40
	maxLabelDesc = 200
)

// NotificationsTarget is the audit target of the notification settings.
const NotificationsTarget = "notifications"

// LabelAuditTarget is the audit target of a label.
func LabelAuditTarget(id int64) string { return "label:" + strconv.FormatInt(id, 10) }

func (t LabelTarget) auditTarget() string {
	switch t.Type {
	case TargetTopic:
		return TopicTarget(t.ID)
	case TargetUser:
		return UserTarget(t.ID)
	}
	return ChatTarget(t.ID)
}

// LabelService manages labels, where they hang, and the notification settings
// that point at them.
type LabelService struct {
	R   Repos
	Now Clock
}

// LabelView is a label with its targets.
type LabelView struct {
	Label
	Targets []LabelTarget
	Users   []LabelUser // one per user target, in Targets order
	// UsedByNotices are the kinds of the core's notices that go to the label (NoticeKinds codes).
	UsedByNotices []string
}

// LabelUser is a user a label hangs on; Reachable when messages sent to the
// label would reach them now (active, with a linked messenger account).
type LabelUser struct {
	ID        int64
	Reachable bool
}

func (s *LabelService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action, Target: target,
		Details: a.AuditDetails(details), IP: a.IP})
}

func checkLabel(name, description string) (string, string, error) {
	name, description = strings.TrimSpace(name), strings.TrimSpace(description)
	v := validation{}
	switch {
	case name == "":
		v.add("name", "required")
	case utf8.RuneCountInString(name) > maxLabelName:
		v.add("name", "too_long")
	}
	if utf8.RuneCountInString(description) > maxLabelDesc {
		v.add("description", "too_long")
	}
	return name, description, v.err()
}

func taken(err error) error {
	if errors.Is(err, ErrConflict) {
		return &ValidationError{Fields: map[string]string{"name": "taken"}}
	}
	return err
}

// List returns every label with where it hangs.
func (s *LabelService) List(ctx context.Context) ([]LabelView, error) {
	labels, err := s.R.Labels.List(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.R.Notifications.Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]LabelView, 0, len(labels))
	for _, l := range labels {
		v := LabelView{Label: l, UsedByNotices: n.UsingLabel(l.ID)}
		if v.Targets, err = s.R.Labels.Targets(ctx, l.ID); err != nil {
			return nil, err
		}
		if v.Targets == nil {
			v.Targets = []LabelTarget{}
		}
		v.Users = []LabelUser{}
		for _, t := range v.Targets {
			if t.Type != TargetUser {
				continue
			}
			_, ok, err := userChannel(ctx, s.R, t.ID)
			if err != nil {
				return nil, err
			}
			v.Users = append(v.Users, LabelUser{ID: t.ID, Reachable: ok})
		}
		out = append(out, v)
	}
	return out, nil
}

// Create adds a label.
func (s *LabelService) Create(ctx context.Context, name, description string, a Actor) (Label, error) {
	name, description, err := checkLabel(name, description)
	if err != nil {
		return Label{}, err
	}
	now := s.Now()
	l := Label{Name: name, Description: description, CreatedAt: now, UpdatedAt: now}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Labels.Create(ctx, &l); err != nil {
			return taken(err)
		}
		return s.audit(ctx, a, ActLabelCreated, LabelAuditTarget(l.ID), map[string]any{"name": name})
	})
	return l, err
}

// Update renames or re-describes a label.
func (s *LabelService) Update(ctx context.Context, id int64, name, description string, a Actor) (Label, error) {
	name, description, err := checkLabel(name, description)
	if err != nil {
		return Label{}, err
	}
	var l Label
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if l, err = s.R.Labels.Get(ctx, id); err != nil {
			return err
		}
		if l.Managed() && name != l.Name {
			return &ValidationError{Fields: map[string]string{"name": "managed"}}
		}
		l.Name, l.Description, l.UpdatedAt = name, description, s.Now()
		if err := s.R.Labels.Update(ctx, &l); err != nil {
			return taken(err)
		}
		return s.audit(ctx, a, ActLabelUpdated, LabelAuditTarget(id), map[string]any{"name": name})
	})
	return l, err
}

// ErrManagedLabel refuses to delete a label the system keeps for a residency
// status: turn the status's automatic label off first.
var ErrManagedLabel = &ValidationError{Fields: map[string]string{"label": "managed"}}

// Delete removes a label everywhere and clears settings that used it. Rows
// already queued for it keep their destinations.
func (s *LabelService) Delete(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		l, err := s.R.Labels.Get(ctx, id)
		if err != nil {
			return err
		}
		if l.Managed() {
			return ErrManagedLabel
		}
		return removeLabel(ctx, s.R, s.Now, l, a)
	})
}

// removeLabel deletes l (checked by the caller) and takes it out of the notice routes that name it, with their
// audit entries. Run it in a transaction.
func removeLabel(ctx context.Context, r Repos, now Clock, l Label, a Actor) error {
	audit := func(action, target string, d map[string]any) error {
		return r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
			Target: target, Details: a.AuditDetails(d), IP: a.IP})
	}
	n, err := r.Notifications.Get(ctx)
	if err != nil {
		return err
	}
	if n.withoutLabel(l.ID) {
		if err := r.Notifications.Save(ctx, n); err != nil {
			return err
		}
		if err := audit(ActNotificationsSaved, NotificationsTarget, map[string]any{"routes": n.All()}); err != nil {
			return err
		}
	}
	if err := r.Labels.Delete(ctx, l.ID); err != nil {
		return err
	}
	return audit(ActLabelDeleted, LabelAuditTarget(l.ID), map[string]any{"name": l.Name})
}

func (s *LabelService) targetExists(ctx context.Context, t LabelTarget) error {
	var err error
	switch t.Type {
	case TargetChat:
		_, err = s.R.Chats.Get(ctx, t.ID)
	case TargetTopic:
		_, err = s.R.Topics.Get(ctx, t.ID)
	case TargetUser:
		_, err = s.R.Users.Get(ctx, t.ID)
	default:
		err = ErrNotFound
	}
	return err
}

// SetLabels replaces the labels on a chat, topic or user. On a user, the
// labels the system keeps by residency status stay as they are, whatever
// labelIDs says: they follow the user's residencies.
func (s *LabelService) SetLabels(ctx context.Context, t LabelTarget, labelIDs []int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.targetExists(ctx, t); err != nil {
			return err
		}
		had, err := s.R.Labels.LabelsOf(ctx, t)
		if err != nil {
			return err
		}
		want := make([]int64, 0, len(labelIDs))
		for _, id := range labelIDs {
			l, err := s.R.Labels.Get(ctx, id)
			if errors.Is(err, ErrNotFound) {
				return &ValidationError{Fields: map[string]string{"labels": "invalid"}}
			} else if err != nil {
				return err
			}
			if t.Type == TargetUser && l.Managed() {
				continue
			}
			want = append(want, id)
		}
		if t.Type == TargetUser {
			for _, id := range had {
				l, err := s.R.Labels.Get(ctx, id)
				if err != nil {
					return err
				}
				if l.Managed() {
					want = append(want, id)
				}
			}
		}
		slices.Sort(want)
		want = slices.Compact(want)
		if err := s.mayLabel(ctx, a, t, had, want); err != nil {
			return err
		}
		if err := s.R.Labels.SetLabelsOf(ctx, t, want); err != nil {
			return err
		}
		for _, id := range want {
			if !slices.Contains(had, id) {
				if err := s.audit(ctx, a, ActLabelBound, t.auditTarget(), map[string]any{"labelId": id}); err != nil {
					return err
				}
			}
		}
		for _, id := range had {
			if !slices.Contains(want, id) {
				if err := s.audit(ctx, a, ActLabelUnbound, t.auditTarget(), map[string]any{"labelId": id}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// mayLabel refuses an actor who would use labels to get round the permissions (D3). On a chat, a forum topic or a
// person: giving or taking the label backups go to needs backups.manage, and a label a notice route uses
// notifications.manage. On a person only: nobody but an Administrator changes their own labels, and a person with
// rights the actor lacks is not labelled at all (coversTarget). had and want are the target's labels before and
// after. The system itself (no user) may.
func (s *LabelService) mayLabel(ctx context.Context, a Actor, t LabelTarget, had, want []int64) error {
	if a.UserID == nil {
		return nil
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return err
	}
	if t.Type == TargetUser {
		if *a.UserID == t.ID && !by.IsAdministrator() {
			return ErrForbidden
		}
		target, err := s.R.Users.Get(ctx, t.ID)
		if err != nil {
			return err
		}
		if err := coversTarget(by, target); err != nil {
			return err
		}
	}
	var changed []int64
	for _, id := range want {
		if !slices.Contains(had, id) {
			changed = append(changed, id)
		}
	}
	for _, id := range had {
		if !slices.Contains(want, id) {
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		return nil
	}
	backups, err := s.R.Backups.Settings(ctx)
	if err != nil {
		return err
	}
	notices, err := s.R.Notifications.Get(ctx)
	if err != nil {
		return err
	}
	for _, id := range changed {
		if id == backups.TelegramLabelID && !by.Can(PermBackupsManage) {
			return ErrForbidden
		}
		if len(notices.UsingLabel(id)) > 0 && !by.Can(PermNotificationsManage) {
			return ErrForbidden
		}
	}
	return nil
}

// Notifications returns where the core's own notices go.
func (s *LabelService) Notifications(ctx context.Context) (NotificationSettings, error) {
	return s.R.Notifications.Get(ctx)
}

// SaveNotifications changes where the core's own notices go. Kinds left out of n keep their route.
func (s *LabelService) SaveNotifications(ctx context.Context, n NotificationSettings, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		in, err := checkNotificationSettings(ctx, s.R, n)
		if err != nil {
			return err
		}
		cur, err := s.R.Notifications.Get(ctx)
		if err != nil {
			return err
		}
		if cur.Routes == nil {
			cur.Routes = map[string]NoticeRoute{}
		}
		for kind, r := range in.Routes {
			cur.Routes[kind] = r
		}
		if err := s.R.Notifications.Save(ctx, cur); err != nil {
			return err
		}
		return s.audit(ctx, a, ActNotificationsSaved, NotificationsTarget, map[string]any{"routes": cur.All()})
	})
}

// checkLabelIDs returns the labels without duplicates, or a validation error
// on field when one does not exist.
func checkLabelIDs(ctx context.Context, r Repos, field string, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if slices.Contains(out, id) {
			continue
		}
		if _, err := r.Labels.Get(ctx, id); errors.Is(err, ErrNotFound) {
			return nil, &ValidationError{Fields: map[string]string{field: "invalid"}}
		} else if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// checkTargetLabelIDs is checkLabelIDs for where backups and the core's notices go: a label the system keeps for a
// role or a residency status is refused ("kept_label"). Whoever may give a role or change a residency changes its
// people, and the label guard (mayLabel) never sees that, so such a label would let them route backups or notices
// to anyone (#426).
func checkTargetLabelIDs(ctx context.Context, r Repos, field string, ids []int64) ([]int64, error) {
	out, err := checkLabelIDs(ctx, r, field, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range out {
		l, err := r.Labels.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if l.Managed() {
			return nil, &ValidationError{Fields: map[string]string{field: "kept_label"}}
		}
	}
	return out, nil
}

// ordinaryLabels drops the labels the system keeps for roles and statuses, and gone ones, from ids: settings saved
// before #426 may still name them, and nothing is sent there.
func ordinaryLabels(ctx context.Context, r Repos, ids []int64) ([]int64, error) {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		l, err := r.Labels.Get(ctx, id)
		if errors.Is(err, ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		if !l.Managed() {
			out = append(out, id)
		}
	}
	return out, nil
}
