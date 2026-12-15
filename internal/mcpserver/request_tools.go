package mcpserver

import (
	"context"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The requests module through MCP (spec 2026-12-15 §10, stage 1): the agent reads and sets up the catalog and
// reads the numbers. It never reads a request: they carry names, flats, photos and the team's closed talk.

type requestsSetupIn struct{}

type requestsSetupOut struct {
	Categories []requestCategoryOut `json:"categories"`
	Urgencies  []requestUrgencyOut  `json:"urgencies"`
	Roles      []requestRoleOut     `json:"roles" jsonschema:"roles that can be a category's team (id and name)"`
	Process    domain.Process       `json:"process" jsonschema:"the Basic process every category runs on in this version"`
	Icons      []string             `json:"icons"`
	Colors     []string             `json:"colors"`
}

type requestCategoryOut struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Icon             string  `json:"icon"`
	DefaultUrgencyID *int64  `json:"default_urgency_id"`
	ResidentsMayFile bool    `json:"residents_may_file"`
	TeamRoleIDs      []int64 `json:"team_role_ids"`
	Distribution     string  `json:"distribution"`
	NotifyLabelID    *int64  `json:"notify_label_id"`
	Archived         bool    `json:"archived"`
}

type requestUrgencyOut struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"`
	Archived bool   `json:"archived"`
}

type requestRoleOut struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type requestCategoryIn struct {
	ID               int64   `json:"id,omitempty" jsonschema:"0 or absent creates a category"`
	Name             string  `json:"name" jsonschema:"up to 60 characters, in the community's language"`
	Icon             string  `json:"icon,omitempty" jsonschema:"one of the icons requests_setup_get lists; default other"`
	DefaultUrgencyID *int64  `json:"default_urgency_id,omitempty" jsonschema:"the urgency residents' requests get"`
	ResidentsMayFile bool    `json:"residents_may_file" jsonschema:"residents pick this category themselves; false: only staff file it"`
	TeamRoleIDs      []int64 `json:"team_role_ids,omitempty" jsonschema:"roles whose holders with requests.work see and work its requests"`
	Distribution     string  `json:"distribution,omitempty" jsonschema:"who hands out new requests: dispatcher (default; the dispatchers hear and assign), team (the team hears and one member takes each), both"`
	NotifyLabelID    *int64  `json:"notify_label_id,omitempty" jsonschema:"a label (label_list) new requests are also posted to, e.g. the team's group chat; it grants no rights"`
	Archived         bool    `json:"archived,omitempty" jsonschema:"hide it from new requests; existing requests keep it"`
}

type requestUrgencyIn struct {
	ID       int64  `json:"id,omitempty" jsonschema:"0 or absent creates an urgency"`
	Name     string `json:"name" jsonschema:"up to 60 characters"`
	Color    string `json:"color,omitempty" jsonschema:"gray, blue, green, yellow, orange or red"`
	Archived bool   `json:"archived,omitempty"`
}

type requestStatsOut struct {
	Open             int            `json:"open"`
	Closed           int            `json:"closed"`
	ByState          map[string]int `json:"by_state"`
	OpenByCategory   map[string]int `json:"open_by_category" jsonschema:"by category id"`
	OpenByUrgency    map[string]int `json:"open_by_urgency" jsonschema:"by urgency id"`
	MedianCloseHours float64        `json:"median_close_hours" jsonschema:"median hours from filing to closing, last 90 days"`
}

func categoryOut(c domain.RequestCategory) requestCategoryOut {
	if c.TeamRoleIDs == nil {
		c.TeamRoleIDs = []int64{}
	}
	return requestCategoryOut{ID: c.ID, Name: c.Name, Icon: c.Icon, DefaultUrgencyID: c.DefaultUrgencyID,
		ResidentsMayFile: c.ResidentsMayFile, TeamRoleIDs: c.TeamRoleIDs, Distribution: c.Distribution,
		NotifyLabelID: c.NotifyLabelID, Archived: c.Archived}
}

func urgencyOut(u domain.RequestUrgency) requestUrgencyOut {
	return requestUrgencyOut{ID: u.ID, Name: u.Name, Color: u.Color, Archived: u.Archived}
}

func (t tools) addRequests(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "requests_setup_get", Description: "The Requests module's setup: request categories " +
		"(with their default urgency, whether residents may pick them, and the roles of their team), the urgency levels, the " +
		"roles a team can be made of, the process requests run on (a graph of states and transitions), and the allowed icons " +
		"and colours. The module must be on (module_enable \"requests\"). Requests themselves are never shown to agents."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ requestsSetupIn) (requestsSetupOut, error) {
			out := requestsSetupOut{Categories: []requestCategoryOut{}, Urgencies: []requestUrgencyOut{}, Roles: []requestRoleOut{},
				Process: domain.BasicProcess, Icons: domain.RequestCategoryIcons, Colors: domain.RequestUrgencyColors}
			cats, err := t.d.Requests.Categories(ctx, true)
			if err != nil {
				return out, err
			}
			for _, c := range cats {
				out.Categories = append(out.Categories, categoryOut(c))
			}
			urgs, err := t.d.Requests.Urgencies(ctx, true)
			if err != nil {
				return out, err
			}
			for _, u := range urgs {
				out.Urgencies = append(out.Urgencies, urgencyOut(u))
			}
			roles, err := t.d.Requests.TeamRoles(ctx)
			if err != nil {
				return out, err
			}
			for _, r := range roles {
				out.Roles = append(out.Roles, requestRoleOut{ID: r.ID, Name: r.Name})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_category_save", Description: "Create (no id) or change a request category: " +
		"its name, icon, default urgency, whether residents may pick it, its team (role ids from requests_setup_get), how new " +
		"requests are handed out (the dispatcher assigns, the team takes them itself, or both) and a label they are also posted to. " +
		"Archive a category instead of deleting it. Written to the audit log."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestCategoryIn) (requestCategoryOut, error) {
			c, err := t.d.Requests.SaveCategory(ctx, domain.RequestCategory{ID: in.ID, Name: in.Name, Icon: in.Icon,
				DefaultUrgencyID: in.DefaultUrgencyID, ResidentsMayFile: in.ResidentsMayFile, TeamRoleIDs: in.TeamRoleIDs,
				Distribution: in.Distribution, NotifyLabelID: in.NotifyLabelID, Archived: in.Archived}, a)
			return categoryOut(c), err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_urgency_save", Description: "Create (no id) or change an urgency level of " +
		"requests: its name and colour. New urgencies go last; archive one instead of deleting it."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestUrgencyIn) (requestUrgencyOut, error) {
			u, err := t.d.Requests.SaveUrgency(ctx, domain.RequestUrgency{ID: in.ID, Name: in.Name, Color: in.Color,
				Archived: in.Archived}, a)
			return urgencyOut(u), err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_stats", Description: "The Requests module's numbers, with no people, texts or " +
		"places: open and closed requests, requests by state, open ones by category and urgency, and the median time to close."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ requestsSetupIn) (requestStatsOut, error) {
			st, err := t.d.Requests.Stats(ctx)
			if err != nil {
				return requestStatsOut{}, err
			}
			out := requestStatsOut{Open: st.Open, Closed: st.Closed, ByState: st.ByState, OpenByCategory: map[string]int{},
				OpenByUrgency: map[string]int{}, MedianCloseHours: st.MedianCloseHours}
			for k, v := range st.ByCategory {
				out.OpenByCategory[strconv.FormatInt(k, 10)] = v
			}
			for k, v := range st.ByUrgency {
				out.OpenByUrgency[strconv.FormatInt(k, 10)] = v
			}
			return out, nil
		}))
}
