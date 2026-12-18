package domain

import (
	"context"
	"slices"
)

// The core's own notices to the people who run the community. Each kind has a route an admin chooses in the
// notification settings: off, every active admin privately, or the places and people of some labels. A new kind
// is one more entry in NoticeKinds, its texts and one line in the settings page.
const (
	// NoticeApplications: a new resident's application waits for a decision.
	NoticeApplications = "applications"
	// NoticeConsent: someone withdrew (or let expire) a consent the community can't do without, such as membership.
	NoticeConsent = "consent"
	// NoticeModules: an installed module was paused, or one of its actions keeps failing.
	NoticeModules = "modules"
)

// Where a notice goes.
const (
	NoticeToOff    = "off"
	NoticeToAdmins = "admins" // privately to every active admin
	NoticeToLabels = "labels" // to the places and people of the chosen labels
)

// NoticeRoute is where one kind of notice goes.
type NoticeRoute struct {
	To       string
	LabelIDs []int64 // NoticeToLabels only
}

// NoticeKind is a kind of notice and its route until an admin chooses one.
type NoticeKind struct {
	Code    string
	Default NoticeRoute
}

// NoticeKinds are the notices the settings offer, in the order they are shown. New applications stay off until
// an admin chooses where they go, as they always did; the others reach every admin by default.
var NoticeKinds = []NoticeKind{
	{Code: NoticeApplications, Default: NoticeRoute{To: NoticeToOff}},
	{Code: NoticeConsent, Default: NoticeRoute{To: NoticeToAdmins}},
	{Code: NoticeModules, Default: NoticeRoute{To: NoticeToAdmins}},
	{Code: NoticeErasure, Default: NoticeRoute{To: NoticeToAdmins}},
}

func noticeKind(code string) (NoticeKind, bool) {
	for _, k := range NoticeKinds {
		if k.Code == code {
			return k, true
		}
	}
	return NoticeKind{}, false
}

// NotificationSettings says where the core's own notices go: the routes an admin chose, by kind.
type NotificationSettings struct {
	Routes map[string]NoticeRoute
}

// Route is where notices of a kind go: the saved route, else the kind's default.
func (s NotificationSettings) Route(kind string) NoticeRoute {
	if r, ok := s.Routes[kind]; ok && r.To != "" {
		if r.LabelIDs == nil {
			r.LabelIDs = []int64{}
		}
		return r
	}
	k, _ := noticeKind(kind)
	r := k.Default
	if r.To == "" {
		r.To = NoticeToOff
	}
	r.LabelIDs = []int64{}
	return r
}

// All returns the route of every kind, saved or default.
func (s NotificationSettings) All() map[string]NoticeRoute {
	out := make(map[string]NoticeRoute, len(NoticeKinds))
	for _, k := range NoticeKinds {
		out[k.Code] = s.Route(k.Code)
	}
	return out
}

// UsingLabel returns the kinds whose notices go to the label, in NoticeKinds order.
func (s NotificationSettings) UsingLabel(labelID int64) []string {
	out := []string{}
	for _, k := range NoticeKinds {
		r := s.Route(k.Code)
		if r.To == NoticeToLabels && slices.Contains(r.LabelIDs, labelID) {
			out = append(out, k.Code)
		}
	}
	return out
}

// withoutLabel drops a label from every route; a route left with no label is turned off. It reports whether
// anything changed.
func (s *NotificationSettings) withoutLabel(labelID int64) bool {
	changed := false
	for kind, r := range s.Routes {
		if !slices.Contains(r.LabelIDs, labelID) {
			continue
		}
		r.LabelIDs = slices.DeleteFunc(slices.Clone(r.LabelIDs), func(id int64) bool { return id == labelID })
		if r.To == NoticeToLabels && len(r.LabelIDs) == 0 {
			r.To = NoticeToOff
		}
		s.Routes[kind] = r
		changed = true
	}
	return changed
}

// Notice sends a notice of a kind along the route the settings give it. build writes the message in a locale:
// each admin's own for NoticeToAdmins, the community's for labels. origin names the outbox rows; for an admin's
// private copy it gets their id, for labels 0. A nil Notifier sends nothing.
func (n *Notifier) Notice(ctx context.Context, kind string, build func(locale string) (OutMessage, error), origin func(userID int64) string) error {
	if n == nil || n.R.Notifications == nil {
		return nil
	}
	st, err := n.R.Notifications.Get(ctx)
	if err != nil {
		return err
	}
	def := ""
	if n.DefaultLocale != nil {
		def = n.DefaultLocale(ctx)
	}
	r := st.Route(kind)
	if r.To == NoticeToLabels {
		// A route saved before #426 may name labels kept for roles or statuses: those get nothing, and a route left
		// with none goes to the admins, so the notice is not lost.
		ids, err := ordinaryLabels(ctx, n.R, r.LabelIDs)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			r.To = NoticeToAdmins
		}
		r.LabelIDs = ids
	}
	switch r.To {
	case NoticeToAdmins:
		active := StatusActive
		admins, _, err := n.R.Users.List(ctx, UserFilter{RoleKey: RoleKeyAdmin, Status: &active})
		if err != nil {
			return err
		}
		for _, u := range admins {
			loc := u.Locale
			if loc == "" {
				loc = def
			}
			m, err := build(loc)
			if err != nil {
				return err
			}
			if _, err := n.SendToUser(ctx, u.ID, m, origin(u.ID)); err != nil {
				return err
			}
		}
	case NoticeToLabels:
		m, err := build(def)
		if err != nil {
			return err
		}
		_, err = n.SendToLabels(ctx, r.LabelIDs, m, origin(0))
		return err
	}
	return nil
}

// checkNotificationSettings validates the routes an admin sends and returns them cleaned: known kinds only,
// labels without duplicates, a route to labels with at least one. Field errors are "routes.<kind>".
func checkNotificationSettings(ctx context.Context, r Repos, n NotificationSettings) (NotificationSettings, error) {
	out := NotificationSettings{Routes: map[string]NoticeRoute{}}
	for kind, route := range n.Routes {
		field := "routes." + kind
		if _, ok := noticeKind(kind); !ok {
			return out, &ValidationError{Fields: map[string]string{field: "unknown"}}
		}
		switch route.To {
		case NoticeToOff, NoticeToAdmins:
			route.LabelIDs = []int64{}
		case NoticeToLabels:
			ids, err := checkTargetLabelIDs(ctx, r, field, route.LabelIDs)
			if err != nil {
				return out, err
			}
			if len(ids) == 0 {
				return out, &ValidationError{Fields: map[string]string{field: "required"}}
			}
			route.LabelIDs = ids
		default:
			return out, &ValidationError{Fields: map[string]string{field: "invalid"}}
		}
		out.Routes[kind] = route
	}
	return out, nil
}
