package domain

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Role proposals (roles and access, spec §10): what an agent may not do to roles directly, it proposes, and a person
// in the panel decides. The rules:
//   - applying runs the role service's own methods as the applier, so every rule of §8 holds for them: roles.assign
//     or roles.manage, coverage of every permission, nobody but an Administrator changes their own roles. Nothing escalates through a
//     proposal;
//   - Administrator is never proposed: every Check and Apply refuses it (ErrForbidden), whoever applies; Residents
//     only for a change of its permissions (role.save);
//   - the agent never learns about people (D3): role.assign names a phone, its Check never fails because of it, its
//     summary names only the role and the masked phone, its target holds an HMAC of the phone (AssignTarget), its
//     result no user id; the preview names the person found for the panel only (ProposalHidesPreview);
//   - a widening of a role in use and every role.assign alert the administrators (agentRoleProposal).

// Kinds of role proposals.
const (
	ProposalRoleSave   = "role.save"
	ProposalRoleDelete = "role.delete"
	ProposalRoleAssign = "role.assign"
)

// RoleSavePayload changes a role: its name, description and permissions, as the role editor sends them.
type RoleSavePayload struct {
	RoleID      int64        `json:"role_id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Permissions []Permission `json:"permissions"`
}

// RoleDeletePayload deletes a role.
type RoleDeletePayload struct {
	RoleID int64 `json:"role_id"`
}

// RoleAssignPayload gives a role to the person with a phone (E.164, normalized by the caller).
type RoleAssignPayload struct {
	RoleID int64  `json:"role_id"`
	Phone  string `json:"phone"`
	// Until is when the role ends by itself; nil: never. For a person who holds the role it is the new end.
	Until *time.Time `json:"until,omitempty"`
}

// RoleSavePreview is what saving a role would do: its names before and after, the permissions added and removed (the
// risky ones among the added), and who it reaches.
type RoleSavePreview struct {
	RoleID      int64  `json:"roleId"`
	Name        string `json:"name"`
	OldName     string `json:"oldName"`
	Description string `json:"description"`
	// OldDescription is the stored one, so the panel shows a changed description.
	OldDescription string       `json:"oldDescription"`
	Added          []Permission `json:"added"`
	Removed        []Permission `json:"removed"`
	Risky          []Permission `json:"risky"`
	Holders        int          `json:"holders"`
	Invitations    int          `json:"invitations"`
}

// RoleDeletePreview is what deleting a role would do: take it from its holders (any status) and revoke the open
// invitations naming it.
type RoleDeletePreview struct {
	RoleID      int64  `json:"roleId"`
	Name        string `json:"name"`
	Holders     int    `json:"holders"`
	Invitations int    `json:"invitations"`
}

// RoleAssignPreview is what giving a role would do, for the panel only: the role, the masked phone and the person
// who has it now (nil for nobody or an erased person).
type RoleAssignPreview struct {
	RoleID      int64             `json:"roleId"`
	RoleName    string            `json:"roleName"`
	Permissions []Permission      `json:"permissions"`
	Phone       string            `json:"phone"`
	Until       *time.Time        `json:"until,omitempty"`
	Person      *RoleAssignPerson `json:"person"`
}

// RoleAssignPerson is the person a role.assign proposal would give the role to.
type RoleAssignPerson struct {
	ID       int64               `json:"id"`
	Name     string              `json:"name"`
	Status   UserStatus          `json:"status"`
	Premises []RoleAssignPremise `json:"premises"`
}

// RoleAssignPremise is one of that person's premises.
type RoleAssignPremise struct {
	HouseID int64       `json:"houseId"`
	Number  string      `json:"number"`
	Type    PremiseType `json:"type"`
}

// AssignTarget is the target of a role.assign proposal (D3): the role and 16 hex digits of an HMAC of the phone, so a
// second proposal for the same role and phone replaces the first and no phone is in an audit target. phone is the
// E.164 form (NormalizePhone), so that every spelling of one phone is one target. Without the app secret anyone could
// compute the HMAC and read the phone back (phones are a small space): no target then.
func (s *RoleService) AssignTarget(roleID int64, phone string) (string, error) {
	if len(s.Secret) == 0 {
		return "", errors.New("role assign target: no app secret")
	}
	return RoleTarget(roleID) + "/assign:" + hex.EncodeToString(HashSecret(s.Secret, "role-assign:"+phone))[:16], nil
}

// ProposalHidesPreview reports whether the agent may not read a proposal's preview: role.assign's and person.merge's
// name people.
func ProposalHidesPreview(kind string) bool {
	return kind == ProposalRoleAssign || kind == ProposalPersonMerge
}

// proposedRole loads the role a proposal names. Administrator is never proposed (ErrForbidden): NeedsApproval and the
// coverage checks would not stop it, since Administrator's PermAll covers everything. Residents is proposed only for
// a change of its permissions (save): nobody deletes it, gives it or takes it.
func (s *RoleService) proposedRole(ctx context.Context, id int64, save bool) (Role, error) {
	r, err := s.R.Roles.Get(ctx, id)
	if err != nil {
		return Role{}, err
	}
	switch {
	case r.Automatic() && save:
		return r, nil
	case r.System || r.Key == RoleKeyAdmin:
		return Role{}, ErrForbidden
	}
	return r, nil
}

// reach counts the role's holders (any status) and the open invitations naming it.
func (s *RoleService) reach(ctx context.Context, id int64) (holders, invitations int, err error) {
	if holders, err = s.R.Roles.CountHolders(ctx, id, false); err != nil {
		return 0, 0, err
	}
	open, err := s.R.Invitations.OpenNamingRole(ctx, id)
	return holders, len(open), err
}

// proposedPhone reads a role.assign payload's phone; a malformed one is invalid, whoever has it.
func (s *RoleService) proposedPhone(phone string) (string, error) {
	n, err := NormalizePhone(phone, s.Region)
	if err != nil {
		return "", &ValidationError{Fields: map[string]string{"phone": "invalid"}}
	}
	return n, nil
}

// checkSave is role.save's preview.
func (s *RoleService) checkSave(ctx context.Context, in RoleSavePayload) (RoleSavePreview, Role, error) {
	r, err := s.proposedRole(ctx, in.RoleID, true)
	if err != nil {
		return RoleSavePreview{}, Role{}, err
	}
	modules, risk, err := s.moduleCatalog(ctx)
	if err != nil {
		return RoleSavePreview{}, Role{}, err
	}
	clean, err := s.cleanInput(r, RoleInput{Name: in.Name, Description: in.Description, Permissions: in.Permissions}, modules, risk)
	if err != nil {
		return RoleSavePreview{}, Role{}, err
	}
	if !r.System {
		if err := s.nameFree(ctx, clean.Name, r.ID); err != nil {
			return RoleSavePreview{}, Role{}, err
		}
	}
	perms := keepHidden(r.Permissions, clean.Permissions, modules)
	p := RoleSavePreview{RoleID: r.ID, Name: clean.Name, OldName: r.Name, Description: clean.Description,
		OldDescription: r.Description,
		Added:          []Permission{}, Removed: []Permission{}, Risky: []Permission{}}
	for _, k := range perms {
		if !slices.Contains(r.Permissions, k) {
			p.Added = append(p.Added, k)
			if risk[k] {
				p.Risky = append(p.Risky, k)
			}
		}
	}
	for _, k := range r.Permissions {
		if !slices.Contains(perms, k) {
			p.Removed = append(p.Removed, k)
		}
	}
	if p.Holders, p.Invitations, err = s.reach(ctx, r.ID); err != nil {
		return RoleSavePreview{}, Role{}, err
	}
	return p, r, nil
}

// checkAssign is role.assign's preview. It never fails because of who has the phone: nobody, an erased person and
// anyone else give the same summary, only the panel's preview names the person.
func (s *RoleService) checkAssign(ctx context.Context, in RoleAssignPayload) (RoleAssignPreview, error) {
	phone, err := s.proposedPhone(in.Phone)
	if err != nil {
		return RoleAssignPreview{}, err
	}
	r, err := s.proposedRole(ctx, in.RoleID, false)
	if err != nil {
		return RoleAssignPreview{}, err
	}
	if err := s.checkUntil(r, in.Until); err != nil {
		return RoleAssignPreview{}, err
	}
	p := RoleAssignPreview{RoleID: r.ID, RoleName: r.Name, Permissions: r.Permissions, Phone: MaskPhone(phone), Until: in.Until}
	if p.Permissions == nil {
		p.Permissions = []Permission{}
	}
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		return p, nil
	}
	if err != nil {
		return RoleAssignPreview{}, err
	}
	if u.ErasedAt != nil {
		return p, nil
	}
	rs, err := s.R.Residencies.ListByUser(ctx, u.ID)
	if err != nil {
		return RoleAssignPreview{}, err
	}
	person := &RoleAssignPerson{ID: u.ID, Name: strings.TrimSpace(u.FirstName + " " + u.LastName), Status: u.Status,
		Premises: make([]RoleAssignPremise, 0, len(rs))}
	for _, x := range rs {
		person.Premises = append(person.Premises, RoleAssignPremise{HouseID: x.HouseID, Number: x.Number, Type: x.PremiseType})
	}
	p.Person = person
	return p, nil
}

// roleSummary is a role proposal's one line in lang.
func roleSummary(tr *i18n.Bundle, lang, key string, data map[string]any, fallback string) string {
	if tr == nil {
		return fallback
	}
	return tr.T(lang, "proposal.summary."+key, data, nil)
}

// RoleProposalKinds are the proposals of roles; s.Alerts tells the administrators of an agent's widening.
func RoleProposalKinds(s *RoleService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalRoleSave: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in RoleSavePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				p, r, err := s.checkSave(ctx, in)
				if err != nil {
					return nil, "", err
				}
				summary := roleSummary(tr, lang, "role_save",
					map[string]any{"role": r.Name, "added": len(p.Added), "removed": len(p.Removed)}, ProposalRoleSave+" "+r.Key)
				return p, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in RoleSavePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				if _, err := s.proposedRole(ctx, in.RoleID, true); err != nil {
					return nil, err
				}
				r, err := s.Update(ctx, in.RoleID, RoleInput{Name: in.Name, Description: in.Description, Permissions: in.Permissions}, a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"role": r.Key, "updated": true}, nil
			},
			// Only a widening of a role in use is told (Alerts only): the rest an agent may do directly.
			Proposed: func(ctx context.Context, p Proposal, a Actor) error {
				var in RoleSavePayload
				if err := json.Unmarshal(p.Payload, &in); err != nil {
					return err
				}
				widens, err := s.NeedsApproval(ctx, in.RoleID, RoleInput{Name: in.Name, Description: in.Description, Permissions: in.Permissions})
				if err != nil || !widens {
					return err
				}
				return s.Alerts.Tell(ctx, AlertAgentRoleProposal, p.Summary, a)
			},
		},
		ProposalRoleDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in RoleDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				r, err := s.proposedRole(ctx, in.RoleID, false)
				if err != nil {
					return nil, "", err
				}
				p := RoleDeletePreview{RoleID: r.ID, Name: r.Name}
				if p.Holders, p.Invitations, err = s.reach(ctx, r.ID); err != nil {
					return nil, "", err
				}
				return p, roleSummary(tr, lang, "role_delete", map[string]any{"role": r.Name}, ProposalRoleDelete+" "+r.Key), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in RoleDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				r, err := s.proposedRole(ctx, in.RoleID, false)
				if err != nil {
					return nil, err
				}
				if err := s.Delete(ctx, r.ID, a); err != nil {
					return nil, err
				}
				return map[string]any{"role": r.Key, "deleted": true}, nil
			},
		},
		ProposalRoleAssign: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in RoleAssignPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				p, err := s.checkAssign(ctx, in)
				if err != nil {
					return nil, "", err
				}
				key, data := "role_assign", map[string]any{"role": p.RoleName, "phone": p.Phone}
				if p.Until != nil {
					key, data["until"] = "role_assign_until", p.Until.In(time.Local).Format("02.01.2006 15:04")
				}
				summary := roleSummary(tr, lang, key, data, ProposalRoleAssign+" "+p.Phone)
				return p, summary, nil
			},
			// Apply gives the role as the applier, to whoever has the phone now. Nobody, or an erased person, is
			// ErrConflict and the proposal stays pending: the panel rejects it.
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in RoleAssignPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				phone, err := s.proposedPhone(in.Phone)
				if err != nil {
					return nil, err
				}
				r, err := s.proposedRole(ctx, in.RoleID, false)
				if err != nil {
					return nil, err
				}
				u, err := s.R.Users.GetByPhone(ctx, phone)
				if errors.Is(err, ErrNotFound) {
					return nil, ErrConflict
				}
				if err != nil {
					return nil, err
				}
				if u.ErasedAt != nil {
					return nil, ErrConflict
				}
				if err := s.Assign(ctx, u.ID, r.ID, in.Until, a); err != nil {
					return nil, err
				}
				return map[string]any{"role": r.Key, "assigned": true}, nil
			},
			Proposed: func(ctx context.Context, p Proposal, a Actor) error {
				return s.Alerts.Tell(ctx, AlertAgentRoleProposal, p.Summary, a)
			},
		},
	}
}
