package mcpserver

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// auditAreas are the actions an agent may read: the parts of the system the
// MCP tools change. People's records (users, logins, votes, property,
// penalties, privacy) are never shown.
var auditAreas = []string{"data.", "page.", "pages.", "site.", "status.", "house.", "entrance.", "premise.", "premises.",
	"label.", "notifications.", "chat.", "topic.", "module.", "proposal.", "feed.", "asset.", "library."}

// auditPersonTargets are the targets of entries about one person: never shown, whatever the area (a label bound to a
// person, such as a role's label once a role.assign proposal is applied, would name them by id).
var auditPersonTargets = []string{"user:"}

// auditHidden are detail keys that name a person or are only for the panel.
var auditHidden = []string{"via", "client", "grant", "addedBy"}

type (
	auditListIn struct {
		Target    string `json:"target,omitempty" jsonschema:"one target, such as data:house.address, house:3, chat:5, proposal:12"`
		Action    string `json:"action,omitempty" jsonschema:"an action (data.updated) or an area ending in a dot (data., stock changes are house., entrance., premise., premises.)"`
		ThisAgent bool   `json:"this_agent,omitempty" jsonschema:"only what this agent (this connection) did"`
		ViaMCP    bool   `json:"via_mcp,omitempty" jsonschema:"only what agents did, through MCP"`
		Since     string `json:"since,omitempty" jsonschema:"RFC 3339 time: entries at or after it"`
		Until     string `json:"until,omitempty" jsonschema:"RFC 3339 time: entries before it"`
		Offset    int    `json:"offset,omitempty"`
		Limit     int    `json:"limit,omitempty" jsonschema:"1..100, default 50"`
	}
	auditEntryOut struct {
		ID     int64     `json:"id"`
		At     time.Time `json:"at"`
		Action string    `json:"action"`
		Target string    `json:"target"`
		// TargetName(s) name the target for people; TargetDeleted: it no longer exists.
		TargetName    string               `json:"target_name,omitempty" jsonschema:"the target's name, when it has one name"`
		TargetNames   domain.LocalizedText `json:"target_names,omitempty" jsonschema:"the target's name per language, when it has them"`
		TargetDeleted bool                 `json:"target_deleted,omitempty" jsonschema:"the object was deleted; its name is the one it had"`
		Actor         string               `json:"actor" jsonschema:"you (the admin who connected this agent), another_admin, module:<code> (a module by itself) or system"`
		Agent         string               `json:"agent,omitempty" jsonschema:"the agent's name when it was done through MCP"`
		ThisAgent     bool                 `json:"this_agent" jsonschema:"done by this agent (this connection)"`
		Details       map[string]any       `json:"details,omitempty"`
	}
	auditListOut struct {
		Entries []auditEntryOut `json:"entries"`
		Total   int             `json:"total"`
	}
)

func parseTimeArg(name, v string) (time.Time, error) {
	if v == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return t, inputError("%s must be an RFC 3339 time, such as 2026-12-01T00:00:00Z", name)
	}
	return t, nil
}

func toAuditEntry(e domain.AuditEntry, a domain.Actor) auditEntryOut {
	o := auditEntryOut{ID: e.ID, At: e.At, Action: e.Action, Target: e.Target, Actor: "system"}
	switch {
	case e.ActorService != "":
		o.Actor = domain.ModuleOwner(e.ActorService)
	case e.ActorUserID != nil && a.UserID != nil && *e.ActorUserID == *a.UserID:
		o.Actor = "you"
	case e.ActorUserID != nil:
		o.Actor = "another_admin"
	}
	if e.Details["via"] == domain.ViaMCP {
		o.Agent, _ = e.Details["client"].(string)
		g, _ := e.Details["grant"].(float64)
		o.ThisAgent = a.GrantID != 0 && int64(g) == a.GrantID
	}
	for k, v := range e.Details {
		if slices.Contains(auditHidden, k) {
			continue
		}
		if o.Details == nil {
			o.Details = map[string]any{}
		}
		o.Details[k] = v
	}
	return o
}

func (t tools) addAudit(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "audit_list", Description: "Read the audit log of what was changed in the parts you can manage (data, pages, site and statuses, housing stock, labels, chats, modules, proposals, news posts), newest first, to see or explain what you or others did. Never people's records, votes or logins."},
		handler(t, func(ctx context.Context, a domain.Actor, in auditListIn) (auditListOut, error) {
			if in.Limit == 0 {
				in.Limit = 50
			}
			if in.Limit < 1 || in.Limit > 100 || in.Offset < 0 {
				return auditListOut{}, inputError("limit must be 1..100 and offset at least 0")
			}
			f := domain.AuditFilter{Target: in.Target, ActionPrefixes: auditAreas, HideTargetPrefixes: auditPersonTargets,
				Limit: in.Limit, Offset: in.Offset}
			var err error
			if f.Since, err = parseTimeArg("since", in.Since); err != nil {
				return auditListOut{}, err
			}
			if f.Until, err = parseTimeArg("until", in.Until); err != nil {
				return auditListOut{}, err
			}
			if in.Action != "" {
				if !slices.ContainsFunc(auditAreas, func(p string) bool { return strings.HasPrefix(in.Action, p) }) {
					return auditListOut{}, inputError("action %q is outside what you can read; areas: %s", in.Action, strings.Join(auditAreas, " "))
				}
				if strings.HasSuffix(in.Action, ".") {
					f.ActionPrefixes = []string{in.Action}
				} else {
					f.Actions = []string{in.Action}
				}
			}
			if in.ViaMCP || in.ThisAgent {
				f.Via = domain.ViaMCP
			}
			if in.ThisAgent {
				if a.GrantID == 0 {
					return auditListOut{Entries: []auditEntryOut{}}, nil
				}
				f.Grant = a.GrantID
			}
			list, total, err := t.d.Audit.List(ctx, f)
			if err != nil {
				return auditListOut{}, err
			}
			targets := make([]string, 0, len(list))
			for _, e := range list {
				targets = append(targets, e.Target)
			}
			named, err := t.d.Audit.Targets(ctx, targets)
			if err != nil {
				return auditListOut{}, err
			}
			out := auditListOut{Entries: make([]auditEntryOut, 0, len(list)), Total: total}
			for _, e := range list {
				o := toAuditEntry(e, a)
				if n, ok := named[e.Target]; ok {
					names := n.Names
					if len(names) == 0 && n.Gone {
						names = e.TargetName
					}
					// A name that is a phone (an owner without a name) never goes out whole.
					if len(names) > 0 {
						masked := make(domain.LocalizedText, len(names))
						for k, v := range names {
							masked[k] = domain.MaskIfPhone(domain.User{}, v)
						}
						names = masked
					}
					if plain, one := names[""]; one && len(names) == 1 {
						o.TargetName = plain
					} else if len(names) > 0 {
						o.TargetNames = names
					}
					o.TargetDeleted = n.Gone
				}
				out.Entries = append(out.Entries, o)
			}
			return out, nil
		}))
}
