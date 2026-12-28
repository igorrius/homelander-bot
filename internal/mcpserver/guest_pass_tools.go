package mcpserver

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The guest pass tools (#412), under the roles scope: an agent sets up the types of passes and never sees who issued or
// uses one, nor issues any. What lets people do more is a proposal, as with roles.

type (
	guestPassTypeOut struct {
		ID          int64    `json:"id"`
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Enabled     bool     `json:"enabled"`
		Permissions []string `json:"permissions" jsonschema:"the modules' ordinary permissions a guest gets, in the bot only"`
		Residents   bool     `json:"residents" jsonschema:"every resident may issue it"`
		StatusIDs   []int64  `json:"status_ids" jsonschema:"residents with one of these statuses may issue it (status_list)"`
		RoleIDs     []int64  `json:"role_ids" jsonschema:"holders of these roles may issue it (role_list)"`
		MaxActive   int      `json:"max_active" jsonschema:"live passes of the type one issuer may have at once"`
		MaxHours    int      `json:"max_hours" jsonschema:"how long one pass may last"`
		Active      int      `json:"active" jsonschema:"how many passes of the type live now"`
	}
	guestPassTypeListOut struct {
		Types []guestPassTypeOut `json:"types"`
	}
	guestPassTypeSaveIn struct {
		ID          int64    `json:"id,omitempty" jsonschema:"the type to change; omit to create one"`
		Name        string   `json:"name"`
		Description string   `json:"description,omitempty" jsonschema:"what the pass is for, shown to whoever issues it"`
		Enabled     bool     `json:"enabled" jsonschema:"false: nobody can issue it and its passes end"`
		Permissions []string `json:"permissions" jsonschema:"modules' permissions that are not risky (permission_catalog, group module), every one the type gives after the save"`
		Residents   bool     `json:"residents,omitempty" jsonschema:"let every resident issue it"`
		StatusIDs   []int64  `json:"status_ids,omitempty" jsonschema:"let residents with these statuses issue it (status_list)"`
		RoleIDs     []int64  `json:"role_ids,omitempty" jsonschema:"let holders of these roles issue it (role_list)"`
		MaxActive   int      `json:"max_active,omitempty" jsonschema:"1 to 100 live passes for one issuer; 3 when omitted"`
		MaxHours    int      `json:"max_hours,omitempty" jsonschema:"1 to 720 hours for one pass; 24 when omitted"`
		Note        string   `json:"note,omitempty" jsonschema:"why, for the admin, if it becomes a proposal"`
	}
	guestPassTypeSaveOut struct {
		Type     *guestPassTypeOut `json:"type,omitempty" jsonschema:"the type as saved, when it changed at once"`
		Proposal *proposalRef      `json:"proposal,omitempty" jsonschema:"set when the change lets people do or give more and waits for an admin"`
	}
	guestPassTypeDeleteIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin, if it becomes a proposal"`
	}
	guestPassTypeDeleteOut struct {
		Deleted  bool         `json:"deleted" jsonschema:"true when the type is gone"`
		Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when the type has live passes: deleting it ends them and waits for an admin"`
	}
)

func toGuestPassTypeOut(v domain.GuestPassTypeView) guestPassTypeOut {
	keys := make([]string, 0, len(v.Permissions))
	for _, p := range v.Permissions {
		keys = append(keys, string(p))
	}
	return guestPassTypeOut{ID: v.ID, Name: v.Name, Description: v.Description, Enabled: v.Enabled, Permissions: keys,
		Residents: v.Issuers.Residents, StatusIDs: append([]int64{}, v.Issuers.StatusIDs...),
		RoleIDs: append([]int64{}, v.Issuers.RoleIDs...), MaxActive: v.MaxActive, MaxHours: v.MaxHours, Active: v.Active}
}

func guestPassTypeError(err error) error {
	if errors.Is(err, domain.ErrForbidden) {
		return plainError("forbidden: the admin who connected you must have the permission to manage roles and every permission the type gives")
	}
	return err
}

func (t tools) addGuestPasses(s *mcp.Server) {
	g := t.d.Guests
	mcp.AddTool(s, &mcp.Tool{Name: "guest_pass_type_list", Description: "List the types of guest passes: a pass lets someone from outside use some modules' actions in the bot for a while, through a one-time link. Each type says what it gives, who may issue it, its limits and how many passes live now, never whose. Holders of people.manage may issue every type; whoever issues must be allowed to do all it gives."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (guestPassTypeListOut, error) {
			views, err := g.TypeViews(ctx)
			out := guestPassTypeListOut{Types: make([]guestPassTypeOut, 0, len(views))}
			for _, v := range views {
				out.Types = append(out.Types, toGuestPassTypeOut(v))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "guest_pass_type_save", Description: "Create a type of guest pass (no id) or change one; send everything the type says, not only what changes. A change that only narrows happens at once, and so does a new type that is not enabled. What lets people do or give more (a new enabled type, turning one on, more permissions or issuers, larger limits) is a proposal an admin applies in the panel: give them the admin_url. Passes themselves are issued only by people, in the bot (/guest) or the cabinet."},
		handler(t, func(ctx context.Context, a domain.Actor, in guestPassTypeSaveIn) (guestPassTypeSaveOut, error) {
			if in.MaxActive == 0 {
				in.MaxActive = domain.GuestPassDefaultActive
			}
			if in.MaxHours == 0 {
				in.MaxHours = domain.GuestPassDefaultHours
			}
			typ := domain.GuestPassType{ID: in.ID, Name: in.Name, Description: in.Description, Enabled: in.Enabled,
				Permissions: perms(in.Permissions), MaxActive: in.MaxActive, MaxHours: in.MaxHours,
				Issuers: domain.GuestPassIssuers{Residents: in.Residents, StatusIDs: in.StatusIDs, RoleIDs: in.RoleIDs}}
			widens, err := g.NeedsApproval(ctx, typ)
			if err != nil {
				return guestPassTypeSaveOut{}, err
			}
			if widens {
				p, err := t.propose(ctx, domain.ProposalGuestPassTypeSave, g.SaveTarget(typ), typ, in.Note, a)
				if err != nil {
					return guestPassTypeSaveOut{}, guestPassTypeError(err)
				}
				return guestPassTypeSaveOut{Proposal: &p}, nil
			}
			saved, err := g.SaveType(ctx, typ, a)
			if err != nil {
				return guestPassTypeSaveOut{}, guestPassTypeError(err)
			}
			n, err := g.LiveCount(ctx, saved.ID)
			out := toGuestPassTypeOut(domain.GuestPassTypeView{GuestPassType: saved, Active: n})
			return guestPassTypeSaveOut{Type: &out}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "guest_pass_type_delete", Description: "Delete a type of guest pass. One without live passes goes at once; deleting one with live passes ends them and is a proposal an admin applies in the panel: give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in guestPassTypeDeleteIn) (guestPassTypeDeleteOut, error) {
			if _, err := g.TypeViews(ctx); err != nil { // the module is off
				return guestPassTypeDeleteOut{}, err
			}
			n, err := g.LiveCount(ctx, in.ID)
			if err != nil {
				return guestPassTypeDeleteOut{}, err
			}
			if n > 0 {
				p, err := t.propose(ctx, domain.ProposalGuestPassTypeDelete, domain.GuestPassTypeTarget(in.ID),
					domain.GuestPassTypeDeletePayload{TypeID: in.ID}, in.Note, a)
				if err != nil {
					return guestPassTypeDeleteOut{}, guestPassTypeError(err)
				}
				return guestPassTypeDeleteOut{Proposal: &p}, nil
			}
			if err := g.DeleteType(ctx, in.ID, a); err != nil {
				return guestPassTypeDeleteOut{}, guestPassTypeError(err)
			}
			return guestPassTypeDeleteOut{Deleted: true}, nil
		}))
}
