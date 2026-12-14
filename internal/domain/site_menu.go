package domain

import (
	"context"
	"regexp"
	"slices"
)

// MobileMenu is how the cabinet's bottom bar on phones is laid out for this
// community: what sits on the raised button in the middle and the order of the
// rest. Items are named by id: "cabinet" (the cabinet's home), "site" (the
// site), a module's code for its cabinet section ("feed", "polls", …), "page:<module>:<page>" for a cabinet page of a
// module a model built, and, in
// the middle only, "action:<module>:<action>" for a module's resident action.
// An item that does not exist (a module turned off, an action the resident may
// not use) is skipped where the bar is shown, so nothing here breaks it.
type MobileMenu struct {
	// Center is the item on the middle button; "" means the cabinet.
	Center string
	// Order is the order of the other items; items not listed follow in the
	// system's order (the cabinet, the modules' sections, the site).
	Order []string
}

// The item ids of the bottom bar that are always there.
const (
	MenuItemCabinet = "cabinet"
	MenuItemSite    = "site"
)

const maxMenuOrder = 30

var (
	menuItemRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{1,30}$`)
	menuActionRe = regexp.MustCompile(`^action:[a-z][a-z0-9_]{1,30}:[a-z][a-z0-9_]{0,23}$`)
	// menuPageRe names a cabinet page of a module a model built: "page:<module>:<page>" (module pages).
	menuPageRe = regexp.MustCompile(`^page:[a-z][a-z0-9_]{1,30}:[a-z][a-z0-9_]{0,23}$`)
)

func menuItemOK(id string) bool { return menuItemRe.MatchString(id) || menuPageRe.MatchString(id) }

// SiteMenu returns the phone bottom bar's layout.
func (s *CatalogService) SiteMenu(ctx context.Context) (MobileMenu, error) {
	m, err := s.R.Site.Menu(ctx)
	if m.Order == nil {
		m.Order = []string{}
	}
	return m, err
}

// SaveSiteMenu replaces the phone bottom bar's layout. Problems are reported
// on the "center" and "order" fields.
func (s *CatalogService) SaveSiteMenu(ctx context.Context, in MobileMenu, actor Actor) (MobileMenu, error) {
	v := validation{}
	if in.Center != "" && !menuItemOK(in.Center) && !menuActionRe.MatchString(in.Center) {
		v.add("center", "invalid")
	}
	order := slices.Clone(in.Order)
	if order == nil {
		order = []string{}
	}
	switch {
	case len(order) > maxMenuOrder:
		v.add("order", "too_many")
	case slices.ContainsFunc(order, func(id string) bool { return !menuItemOK(id) }):
		v.add("order", "invalid")
	case len(slices.Compact(slices.Sorted(slices.Values(order)))) != len(order):
		v.add("order", "duplicate")
	}
	if err := v.err(); err != nil {
		return MobileMenu{}, err
	}
	if in.Center == MenuItemCabinet {
		in.Center = ""
	}
	out := MobileMenu{Center: in.Center, Order: order}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Site.SaveMenu(ctx, out); err != nil {
			return err
		}
		center := out.Center
		if center == "" {
			center = MenuItemCabinet
		}
		return s.audit(ctx, actor, ActSiteMenuUpdated, SiteTarget, map[string]any{"center": center, "order": out.Order})
	})
	return out, err
}
