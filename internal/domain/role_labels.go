package domain

import (
	"context"
	"slices"
	"strings"
	"unicode/utf8"
)

// Labels by role (roles and access, spec §3.1). Every role has one label the system keeps: it is named as the role
// and hangs on exactly the role's active holders, so messages and notices can go to "all managers" the way they go
// to any label. Residents, the automatic role, has none: its holders are the residents, whom the residency
// statuses' labels already reach. The direction is one way, role → label: a label never grants a right, and admins can neither rename
// or delete it nor give it to or take it from a person by hand (Label.Managed).

// systemRoleLabelNames names the system role's label in each shipped language. The system role can't be renamed,
// so its stored name (English) would otherwise name the label in every community.
var systemRoleLabelNames = map[string]string{
	"uk": "Адміністратор",
	"en": "Administrator",
}

// roleLabelName is the name a role's label gets: a custom role's stored name, or for the system role (Administrator)
// its name in locale, English when locale has none.
func roleLabelName(r Role, locale string) string {
	name := strings.TrimSpace(r.Name)
	if r.Key == RoleKeyAdmin {
		if n, ok := systemRoleLabelNames[locale]; ok {
			name = n
		} else {
			name = systemRoleLabelNames["en"]
		}
	}
	if name == "" {
		name = r.Key
	}
	if utf8.RuneCountInString(name) > maxLabelName-5 {
		name = string([]rune(name)[:maxLabelName-5])
	}
	return name
}

// SyncRoleLabels makes the labels by role match the roles and who holds them: it creates and renames the labels
// and gives them to or takes them from people. Run it in a transaction after any change to roles or their holders,
// and at start. Custom roles' labels carry the role's stored name; the system role's label is named in the site's
// default language, or in locale while the site has none saved (as SyncStatusLabels does).
func SyncRoleLabels(ctx context.Context, r Repos, now Clock, locale string, a Actor) error {
	audit := func(action, target string, d map[string]any) error {
		d["auto"] = true
		return r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
			Target: target, Details: a.AuditDetails(d), IP: a.IP})
	}
	roles, err := r.Roles.List(ctx)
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
		if l.RoleID != nil {
			managed[*l.RoleID] = l
		}
	}
	active := StatusActive
	for _, role := range roles {
		// Residents has no label: each residency status has its own (SyncStatusLabels).
		if role.Automatic() {
			continue
		}
		l, has := managed[role.ID]
		switch name := freeLabelName(roleLabelName(role, locale), taken, l.ID); {
		case !has:
			id := role.ID
			l = Label{Name: name, CreatedAt: now(), UpdatedAt: now(), RoleID: &id}
			if err := r.Labels.Create(ctx, &l); err != nil {
				return err
			}
			taken[strings.ToLower(l.Name)] = l.ID
			if err := audit(ActLabelCreated, LabelAuditTarget(l.ID), map[string]any{"name": l.Name, "roleId": role.ID}); err != nil {
				return err
			}
		case name != l.Name:
			delete(taken, strings.ToLower(l.Name))
			l.Name, l.UpdatedAt = name, now()
			if err := r.Labels.Update(ctx, &l); err != nil {
				return err
			}
			taken[strings.ToLower(l.Name)] = l.ID
			if err := audit(ActLabelUpdated, LabelAuditTarget(l.ID), map[string]any{"name": l.Name}); err != nil {
				return err
			}
		}
		holders, _, err := r.Users.List(ctx, UserFilter{RoleKey: role.Key, Status: &active})
		if err != nil {
			return err
		}
		want := make([]int64, 0, len(holders))
		for _, u := range holders {
			want = append(want, u.ID)
		}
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
		for _, u := range want {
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
			if slices.Contains(want, u) {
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
