package domain

import (
	"context"
	"errors"
)

// What an agent (an Administrator's connected client, Actor.Via ViaMCP) may do to roles directly (roles and access,
// spec §10). An agent narrows; it never widens:
//   - it never gives a role and never gives or takes Administrator (mayChange);
//   - it takes a role from a person it names by phone only (UnassignByPhone), learning nothing about who is there;
//   - it makes roles (nobody holds a new one) and changes them, but a change that widens a role in use needs an
//     Administrator's approval (NeedsApproval: the agent proposes it instead);
//   - it deletes only a role nobody holds.

// InUse reports whether the role is in use (D2): someone holds it, whatever their status, an open invitation names
// it, or a pending role.assign proposal gives it, since accepting either gives the role. Residents is always in use:
// anyone may become a resident at any moment (an approved application, an invitation with premises).
func (s *RoleService) InUse(ctx context.Context, id int64) (bool, error) {
	r, err := s.R.Roles.Get(ctx, id)
	if err != nil {
		return false, err
	}
	if r.Key == RoleKeyResident {
		return true, nil
	}
	n, err := s.R.Roles.CountHolders(ctx, id, false)
	if err != nil || n > 0 {
		return n > 0, err
	}
	open, err := s.R.Invitations.OpenNamingRole(ctx, id)
	if err != nil || len(open) > 0 {
		return len(open) > 0, err
	}
	n, err = s.R.Proposals.CountPendingPrefix(ctx, ProposalRoleAssign, RoleTarget(id)+"/assign:")
	return n > 0, err
}

// NeedsApproval reports whether saving in to the role would widen a role in use: the cleaned input (with the hidden
// keys the role keeps, D1) grants a permission, directly or by implication, that the stored role does not, and the
// role is InUse. An invalid input is its ValidationError.
func (s *RoleService) NeedsApproval(ctx context.Context, id int64, in RoleInput) (bool, error) {
	r, err := s.R.Roles.Get(ctx, id)
	if err != nil {
		return false, err
	}
	modules, risk, err := s.moduleCatalog(ctx)
	if err != nil {
		return false, err
	}
	if in, err = s.cleanInput(r, in, modules, risk); err != nil {
		return false, err
	}
	return s.widensInUse(ctx, r, keepHidden(r.Permissions, in.Permissions, modules))
}

// widensInUse reports whether giving r the permissions perms widens it while it is InUse.
func (s *RoleService) widensInUse(ctx context.Context, r Role, perms []Permission) (bool, error) {
	if EffectivePerms(r.Permissions).Covers(EffectivePerms(perms)) {
		return false, nil
	}
	return s.InUse(ctx, r.ID)
}

// UnassignByPhone takes the role from the person with the phone (read in s.Region). The answer never says whether
// anybody has that phone: a phone nobody has, an erased person and a person not holding the role are nil with nothing
// written, like a taken role. So everything that may refuse — a bad phone, a missing role, an actor who may not take
// it (for an agent: Administrator) — is checked before anyone is looked up.
func (s *RoleService) UnassignByPhone(ctx context.Context, phone string, roleID int64, a Actor) error {
	phone, err := NormalizePhone(phone, s.Region)
	if err != nil {
		return &ValidationError{Fields: map[string]string{"phone": "invalid"}}
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		role, err := s.R.Roles.Get(ctx, roleID)
		if err != nil {
			return err
		}
		if _, err := s.mayHandle(ctx, a, role, false); err != nil {
			return err
		}
		u, err := s.R.Users.GetByPhone(ctx, phone)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if u.ErasedAt != nil || !u.holds(role.Key) {
			return nil
		}
		return s.Unassign(ctx, u.ID, role.ID, a)
	})
}
