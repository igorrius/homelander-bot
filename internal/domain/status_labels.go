package domain

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Labels by residency status. Every status with AutoLabel on has one label
// the system keeps: it hangs on exactly the people with a residency of that
// status, and its name follows the status's name in the community's default
// language. A person gets it when they register or an admin gives them such a
// residency, and loses it when the residency goes or changes status. Messages
// sent to it reach those people the way any label does (active, with a linked
// messenger account), plus whatever chats and topics an admin hangs it on.
//
// Admins cannot rename or delete such a label, nor give it to or take it from
// a person by hand: they turn AutoLabel off on the status instead, and the
// label stays as an ordinary label with the people it had.

// statusLabelName is the name a status's label gets.
func statusLabelName(st ResidencyStatus, locale string) string {
	name := strings.TrimSpace(st.Names[locale])
	if name == "" {
		keys := make([]string, 0, len(st.Names))
		for k := range st.Names {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			if name = strings.TrimSpace(st.Names[k]); name != "" {
				break
			}
		}
	}
	if name == "" {
		name = st.Code
	}
	if utf8.RuneCountInString(name) > maxLabelName-5 {
		name = string([]rune(name)[:maxLabelName-5])
	}
	return name
}

// freeLabelName returns base, or base with " (2)", " (3)"… when another
// label already has that name (case-folded).
func freeLabelName(base string, taken map[string]int64, self int64) string {
	name := base
	for n := 2; ; n++ {
		if id, ok := taken[strings.ToLower(name)]; !ok || id == self {
			return name
		}
		name = fmt.Sprintf("%s (%d)", base, n)
	}
}

func siteLocale(ctx context.Context, r Repos, fallback string) (string, error) {
	st, err := r.Site.Get(ctx)
	if err != nil || st.DefaultLocale == "" {
		return fallback, err
	}
	return st.DefaultLocale, nil
}

// SyncStatusLabels makes the labels by residency status match the statuses
// and everyone's residencies: it creates, renames and detaches the labels and
// gives them to or takes them from people. Run it in a transaction after any
// change to statuses, residencies or powers of attorney, at start and every
// hour (a power of attorney starts and ends by date). Labels are named in the
// site's default language, or in locale while the site has none saved.
func SyncStatusLabels(ctx context.Context, r Repos, now Clock, locale string, a Actor) error {
	audit := func(action, target string, d map[string]any) error {
		d["auto"] = true
		return r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
			Target: target, Details: a.AuditDetails(d), IP: a.IP})
	}
	statuses, err := r.Statuses.List(ctx, true)
	if err != nil {
		return err
	}
	labels, err := r.Labels.List(ctx)
	if err != nil {
		return err
	}
	locale, err = siteLocale(ctx, r, locale)
	if err != nil {
		return err
	}
	taken := map[string]int64{}
	managed := map[int64]Label{}
	for _, l := range labels {
		taken[strings.ToLower(l.Name)] = l.ID
		if l.StatusID != nil {
			managed[*l.StatusID] = l
		}
	}
	for _, st := range statuses {
		l, has := managed[st.ID]
		switch {
		case st.AutoLabel && !has:
			id := st.ID
			l = Label{Name: freeLabelName(statusLabelName(st, locale), taken, 0), CreatedAt: now(), UpdatedAt: now(), StatusID: &id}
			if err := r.Labels.Create(ctx, &l); err != nil {
				return err
			}
			taken[strings.ToLower(l.Name)] = l.ID
			managed[st.ID] = l
			if err := audit(ActLabelCreated, LabelAuditTarget(l.ID), map[string]any{"name": l.Name, "statusId": st.ID}); err != nil {
				return err
			}
		case st.AutoLabel:
			name := freeLabelName(statusLabelName(st, locale), taken, l.ID)
			if name == l.Name {
				continue
			}
			delete(taken, strings.ToLower(l.Name))
			l.Name, l.UpdatedAt = name, now()
			if err := r.Labels.Update(ctx, &l); err != nil {
				return err
			}
			taken[strings.ToLower(l.Name)] = l.ID
			managed[st.ID] = l
			if err := audit(ActLabelUpdated, LabelAuditTarget(l.ID), map[string]any{"name": l.Name}); err != nil {
				return err
			}
		case has: // turned off: the label stays, as an ordinary one
			l.StatusID, l.UpdatedAt = nil, now()
			if err := r.Labels.Update(ctx, &l); err != nil {
				return err
			}
			delete(managed, st.ID)
			if err := audit(ActLabelUpdated, LabelAuditTarget(l.ID), map[string]any{"statusId": nil}); err != nil {
				return err
			}
		}
	}
	if len(managed) == 0 {
		return nil
	}
	residencies, err := r.Residencies.List(ctx)
	if err != nil {
		return err
	}
	if residencies, err = WithProxyRights(ctx, r, now(), residencies); err != nil {
		return err
	}
	want := map[int64][]int64{} // status → users
	for _, res := range residencies {
		for _, st := range []int64{res.StatusID, res.ProxyStatusID} {
			if st != 0 && !slices.Contains(want[st], res.UserID) {
				want[st] = append(want[st], res.UserID)
			}
		}
	}
	for statusID, l := range managed {
		targets, err := r.Labels.Targets(ctx, l.ID)
		if err != nil {
			return err
		}
		var have []int64
		for _, t := range targets {
			if t.Type == TargetUser {
				have = append(have, t.ID)
			}
		}
		for _, u := range want[statusID] {
			if slices.Contains(have, u) {
				continue
			}
			t := LabelTarget{TargetUser, u}
			if err := r.Labels.Bind(ctx, l.ID, t); err != nil {
				return err
			}
			if err := audit(ActLabelBound, t.auditTarget(), map[string]any{"labelId": l.ID}); err != nil {
				return err
			}
		}
		for _, u := range have {
			if slices.Contains(want[statusID], u) {
				continue
			}
			t := LabelTarget{TargetUser, u}
			if err := r.Labels.Unbind(ctx, l.ID, t); err != nil {
				return err
			}
			if err := audit(ActLabelUnbound, t.auditTarget(), map[string]any{"labelId": l.ID}); err != nil {
				return err
			}
		}
	}
	return nil
}
