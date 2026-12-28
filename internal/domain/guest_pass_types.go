package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Types of guest passes. An administrator with roles.manage makes them, as roles: a type gives rights. The rules:
//   - a type gives only installed modules' ordinary permissions, each held by whoever adds it (no escalation);
//   - turning a type off or taking its issuers away ends the passes that depended on it (GuestPassService.Sweep);
//   - deleting a type ends its passes at once.

// Limits of a pass type.
const (
	GuestPassDefaultActive = 3
	GuestPassDefaultHours  = 24
	guestPassMaxActive     = 100
	guestPassMaxHours      = 30 * 24
)

// GuestPassIssuers are who may issue a type besides the holders of people.manage.
type GuestPassIssuers struct {
	Residents bool    `json:"residents"`
	StatusIDs []int64 `json:"statusIds"`
	RoleIDs   []int64 `json:"roleIds"`
}

// GuestPassType is a type of guest pass.
type GuestPassType struct {
	ID          int64            `json:"id"`
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Enabled     bool             `json:"enabled"`
	Permissions []Permission     `json:"permissions"`
	Issuers     GuestPassIssuers `json:"issuers"`
	// MaxActive is how many live passes of the type one issuer may have; MaxHours how long one may last.
	MaxActive int       `json:"maxActive"`
	MaxHours  int       `json:"maxHours"`
	CreatedAt time.Time `json:"-"`
	UpdatedAt time.Time `json:"-"`
}

// GuestPassTypeView is a type with how many of its passes live now.
type GuestPassTypeView struct {
	GuestPassType
	Active int
}

// TypeViews lists every type, by name.
func (s *GuestPassService) TypeViews(ctx context.Context) ([]GuestPassTypeView, error) {
	if err := s.require(ctx); err != nil {
		return nil, err
	}
	types, err := s.R.GuestPasses.Types(ctx)
	if err != nil {
		return nil, err
	}
	live, err := s.R.GuestPasses.Live(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]GuestPassTypeView, 0, len(types))
	for _, t := range types {
		v := GuestPassTypeView{GuestPassType: t}
		for _, g := range live {
			if g.TypeID == t.ID && g.LiveAt(s.Now()) {
				v.Active++
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// cleanType checks what an administrator or an agent sent for a type: old is the stored one (zero for a new one). A
// permission of a module that is gone stays only if the type had it.
func (s *GuestPassService) cleanType(ctx context.Context, in, old GuestPassType) (GuestPassType, error) {
	v := validation{}
	out := in
	out.ID, out.CreatedAt = old.ID, old.CreatedAt
	out.Name, out.Description = strings.TrimSpace(in.Name), strings.TrimSpace(in.Description)
	switch {
	case out.Name == "":
		v.add("name", "required")
	case utf8.RuneCountInString(out.Name) > MaxRoleName:
		v.add("name", "too_long")
	}
	if utf8.RuneCountInString(out.Description) > MaxRoleDescription {
		v.add("description", "too_long")
	}
	types, err := s.R.GuestPasses.Types(ctx)
	if err != nil {
		return out, err
	}
	if slices.ContainsFunc(types, func(t GuestPassType) bool { return t.ID != old.ID && strings.EqualFold(t.Name, out.Name) }) {
		v.add("name", "taken")
	}
	if out.MaxActive < 1 || out.MaxActive > guestPassMaxActive {
		v.add("maxActive", "invalid")
	}
	if out.MaxHours < 1 || out.MaxHours > guestPassMaxHours {
		v.add("maxHours", "invalid")
	}
	catalog, err := ModulePermissionCatalog(ctx, s.R)
	if err != nil {
		return out, err
	}
	modules, risk := modulePermSet(catalog), riskOf(catalog)
	out.Permissions = append([]Permission{}, in.Permissions...)
	slices.Sort(out.Permissions)
	out.Permissions = slices.Compact(out.Permissions)
	if len(out.Permissions) == 0 {
		v.add("permissions", "required")
	}
	for _, p := range out.Permissions {
		switch {
		case risk[p]:
			v.add("permissions", "risky")
		case !modules[p] && !slices.Contains(old.Permissions, p):
			v.add("permissions", "invalid")
		}
	}
	out.Issuers.RoleIDs, out.Issuers.StatusIDs = uniqueIDs(in.Issuers.RoleIDs), uniqueIDs(in.Issuers.StatusIDs)
	for _, id := range out.Issuers.RoleIDs {
		r, err := s.R.Roles.Get(ctx, id)
		if errors.Is(err, ErrNotFound) || (err == nil && r.System) { // Administrator may always, Residents is its own switch
			v.add("roleIds", "invalid")
		} else if err != nil {
			return out, err
		}
	}
	for _, id := range out.Issuers.StatusIDs {
		if _, err := s.R.Statuses.Get(ctx, id); errors.Is(err, ErrNotFound) {
			v.add("statusIds", "invalid")
		} else if err != nil {
			return out, err
		}
	}
	return out, v.err()
}

// typeEditor loads the person behind a, who must hold roles.manage.
func (s *GuestPassService) typeEditor(ctx context.Context, a Actor) (User, error) {
	if a.Service != "" || a.UserID == nil {
		return User{}, ErrForbidden
	}
	if err := s.require(ctx); err != nil {
		return User{}, err
	}
	by, err := actingUser(ctx, s.R, a)
	if err == nil && !by.Can(PermRolesManage) {
		err = ErrForbidden
	}
	return by, err
}

// typeWidens reports whether now lets anyone do or issue more than old did (a zero old: a new type).
func typeWidens(old, now GuestPassType) bool {
	if !now.Enabled {
		return false
	}
	added := func(had, has []int64) bool {
		return slices.ContainsFunc(has, func(id int64) bool { return !slices.Contains(had, id) })
	}
	return !old.Enabled || now.MaxActive > old.MaxActive || now.MaxHours > old.MaxHours ||
		(now.Issuers.Residents && !old.Issuers.Residents) || added(old.Issuers.RoleIDs, now.Issuers.RoleIDs) ||
		added(old.Issuers.StatusIDs, now.Issuers.StatusIDs) ||
		slices.ContainsFunc(now.Permissions, func(p Permission) bool { return !slices.Contains(old.Permissions, p) })
}

// storedType loads the type an edit names; id 0 is a new one.
func (s *GuestPassService) storedType(ctx context.Context, id int64) (GuestPassType, error) {
	if id == 0 {
		return GuestPassType{}, nil
	}
	return s.R.GuestPasses.Type(ctx, id)
}

// NeedsApproval reports whether an agent must propose saving in instead of saving it: it widens what people may do.
func (s *GuestPassService) NeedsApproval(ctx context.Context, in GuestPassType) (bool, error) {
	if err := s.require(ctx); err != nil {
		return false, err
	}
	old, err := s.storedType(ctx, in.ID)
	if err != nil {
		return false, err
	}
	now, err := s.cleanType(ctx, in, old)
	return err == nil && typeWidens(old, now), err
}

// SaveType makes a type (ID 0) or changes one.
func (s *GuestPassService) SaveType(ctx context.Context, in GuestPassType, a Actor) (GuestPassType, error) {
	var out GuestPassType
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		by, err := s.typeEditor(ctx, a)
		if err != nil {
			return err
		}
		old, err := s.storedType(ctx, in.ID)
		if err != nil {
			return err
		}
		if out, err = s.cleanType(ctx, in, old); err != nil {
			return err
		}
		if a.Via == ViaMCP && typeWidens(old, out) {
			return ErrForbidden
		}
		for _, p := range out.Permissions {
			if !slices.Contains(old.Permissions, p) && !by.Can(p) {
				return ErrForbidden
			}
		}
		action := ActGuestPassTypeUpdated
		if old.ID == 0 {
			action = ActGuestPassTypeCreated
		}
		if err := s.R.GuestPasses.SaveType(ctx, &out); err != nil {
			return err
		}
		if err := s.queueTypeMenus(ctx); err != nil {
			return err
		}
		return s.audit(ctx, a, action, GuestPassTypeTarget(out.ID), map[string]any{"name": out.Name, "enabled": out.Enabled,
			"permissions": out.Permissions, "residents": out.Issuers.Residents, "roles": out.Issuers.RoleIDs,
			"statuses": out.Issuers.StatusIDs, "maxActive": out.MaxActive, "maxHours": out.MaxHours})
	})
	return out, err
}

// queueTypeMenus queues everyone's menu: /guest and the guests' /services come and go with the types.
func (s *GuestPassService) queueTypeMenus(ctx context.Context) error {
	if s.R.Menus == nil {
		return nil
	}
	_, err := s.R.Menus.EnqueueAll(ctx)
	return err
}

// livePasses returns the type's passes that have not ended.
func (s *GuestPassService) livePasses(ctx context.Context, typeID int64) ([]GuestPass, error) {
	live, err := s.R.GuestPasses.Live(ctx)
	return slices.DeleteFunc(live, func(g GuestPass) bool { return g.TypeID != typeID }), err
}

// DeleteType deletes a type and ends its passes. An agent deletes only a type nobody has a live pass of.
func (s *GuestPassService) DeleteType(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.typeEditor(ctx, a); err != nil {
			return err
		}
		t, err := s.R.GuestPasses.Type(ctx, id)
		if err != nil {
			return err
		}
		live, err := s.livePasses(ctx, id)
		if err != nil {
			return err
		}
		if a.Via == ViaMCP && len(live) > 0 {
			return ErrForbidden
		}
		for _, g := range live {
			if err := s.end(ctx, g, GuestPassTypeDeleted, a); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, a, ActGuestPassTypeDeleted, GuestPassTypeTarget(id), map[string]any{"name": t.Name}); err != nil {
			return err
		}
		if err := s.R.GuestPasses.DeleteType(ctx, id); err != nil {
			return err
		}
		return s.queueTypeMenus(ctx)
	})
}
