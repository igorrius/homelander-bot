package mcpserver

import (
	"context"
	_ "embed"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The requests module through MCP (spec 2026-12-15 §10): the agent reads and sets up the catalog and the processes
// and reads the numbers. It never reads a request: they carry names, flats, photos and the team's closed talk.
// Publishing a process is a proposal an admin applies.

//go:embed requests_guide.md
var requestsGuide string

type requestsSetupIn struct{}

type requestsSetupOut struct {
	Categories   []requestCategoryOut    `json:"categories"`
	Urgencies    []requestUrgencyOut     `json:"urgencies"`
	Roles        []requestRoleOut        `json:"roles" jsonschema:"roles that can be a category's team (id and name)"`
	Processes    []requestProcessOut     `json:"processes" jsonschema:"the processes categories run on (latest published version and whether a draft waits); requests_process_get shows one in full"`
	FieldTypes   []string                `json:"field_types"`
	ConditionOps []string                `json:"condition_ops"`
	Deadlines    []requestDeadlineOut    `json:"deadlines" jsonschema:"the deadline rules (requests_guide explains them)"`
	Rules        []requestRuleOut        `json:"rules" jsonschema:"the rules that open requests from modules' events (requests_guide, section 4)"`
	Topics       []domain.PublishedTopic `json:"topics" jsonschema:"what the installed modules publish, for rules: the topic, its module and its fields with their types"`
	WorkHours    domain.WorkHours        `json:"work_hours" jsonschema:"the working hours deadlines with work_hours count: days Monday to Sunday (null: a day off) and dates off"`
	Icons        []string                `json:"icons"`
	Colors       []string                `json:"colors"`
}

type requestCategoryOut struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Process          string  `json:"process"`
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
	Process          string  `json:"process,omitempty" jsonschema:"the key of the process its new requests run on (requests_setup_get); default basic, a change keeps the current one"`
}

type requestUrgencyIn struct {
	ID       int64  `json:"id,omitempty" jsonschema:"0 or absent creates an urgency"`
	Name     string `json:"name" jsonschema:"up to 60 characters"`
	Color    string `json:"color,omitempty" jsonschema:"gray, blue, green, yellow, orange or red"`
	Archived bool   `json:"archived,omitempty"`
}

type requestStatsOut struct {
	Open             int            `json:"open"`
	Overdue          int            `json:"overdue" jsonschema:"open requests past a deadline"`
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
	return requestCategoryOut{ID: c.ID, Name: c.Name, Process: c.Process, Icon: c.Icon, DefaultUrgencyID: c.DefaultUrgencyID,
		ResidentsMayFile: c.ResidentsMayFile, TeamRoleIDs: c.TeamRoleIDs, Distribution: c.Distribution,
		NotifyLabelID: c.NotifyLabelID, Archived: c.Archived}
}

func urgencyOut(u domain.RequestUrgency) requestUrgencyOut {
	return requestUrgencyOut{ID: u.ID, Name: u.Name, Color: u.Color, Archived: u.Archived}
}

func (t tools) addRequests(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "requests_setup_get", Description: "The Requests module's setup: request categories " +
		"(with their default urgency, whether residents may pick them, and the roles of their team), the urgency levels, the " +
		"roles a team can be made of, the processes requests run on (graphs of states and transitions; requests_guide explains " +
		"them), the deadline rules and working hours, the rules that open requests from modules' events, and the allowed icons and colours. The module must be on (module_enable \"requests\"). Requests themselves are never shown to agents."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ requestsSetupIn) (requestsSetupOut, error) {
			out := requestsSetupOut{Categories: []requestCategoryOut{}, Urgencies: []requestUrgencyOut{}, Roles: []requestRoleOut{},
				Processes: []requestProcessOut{}, FieldTypes: domain.ProcessFieldTypes, ConditionOps: domain.ProcessConditionOps,
				Icons: domain.RequestCategoryIcons, Colors: domain.RequestUrgencyColors}
			procs, err := t.d.Requests.Processes(ctx)
			if err != nil {
				return out, err
			}
			for _, p := range procs {
				out.Processes = append(out.Processes, processSummary(p))
			}
			rules, err := t.d.Requests.Deadlines(ctx)
			if err != nil {
				return out, err
			}
			out.Deadlines = []requestDeadlineOut{}
			for _, d := range rules {
				out.Deadlines = append(out.Deadlines, deadlineOut(d))
			}
			auto, topics, err := t.d.Requests.RulesAndTopics(ctx)
			if err != nil {
				return out, err
			}
			out.Rules, out.Topics = []requestRuleOut{}, topics
			for _, x := range auto {
				out.Rules = append(out.Rules, ruleOut(x))
			}
			if out.WorkHours, err = t.d.Requests.WorkHours(ctx); err != nil {
				return out, err
			}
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
			c, err := t.d.Requests.SaveCategory(ctx, domain.RequestCategory{ID: in.ID, Name: in.Name, Icon: in.Icon, Process: in.Process,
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
		"places: open, overdue and closed requests, requests by state, open ones by category and urgency, and the median time to close."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ requestsSetupIn) (requestStatsOut, error) {
			st, err := t.d.Requests.Stats(ctx)
			if err != nil {
				return requestStatsOut{}, err
			}
			out := requestStatsOut{Open: st.Open, Overdue: st.Overdue, Closed: st.Closed, ByState: st.ByState, OpenByCategory: map[string]int{},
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

type requestProcessOut struct {
	Key        string            `json:"key"`
	Name       map[string]string `json:"name"`
	Version    int               `json:"version" jsonschema:"the latest published version; 0 if never published"`
	HasDraft   bool              `json:"has_draft"`
	BuiltIn    bool              `json:"built_in"`
	Categories []int64           `json:"categories" jsonschema:"ids of the categories that run on it"`
	OpenCount  int               `json:"open_count"`
}

func processSummary(p domain.ProcessInfo) requestProcessOut {
	out := requestProcessOut{Key: p.Key, Name: p.Name, HasDraft: p.Draft != nil, BuiltIn: p.BuiltIn, Categories: p.Categories}
	if p.Published != nil {
		out.Version = p.Published.Version
	}
	for _, o := range p.Open {
		out.OpenCount += o.Count
	}
	return out
}

type requestProcessGetIn struct {
	Key string `json:"key" jsonschema:"the process's key, e.g. basic"`
}

type requestProcessOpenOut struct {
	Version int    `json:"version"`
	State   string `json:"state"`
	Count   int    `json:"count"`
}

type requestProcessGetOut struct {
	requestProcessOut
	Published *domain.Process         `json:"published" jsonschema:"the latest published graph"`
	Draft     *domain.Process         `json:"draft" jsonschema:"the draft waiting to be published, if any"`
	Versions  []int                   `json:"versions"`
	Open      []requestProcessOpenOut `json:"open" jsonschema:"open requests by version and node"`
}

type requestProcessSaveIn struct {
	Key   string            `json:"key,omitempty" jsonschema:"the process to change; a new key (lowercase letters, digits, _ and -) or none creates a process"`
	Name  map[string]string `json:"name,omitempty" jsonschema:"its name per language code, required for a new process"`
	Graph domain.Process    `json:"graph" jsonschema:"the whole graph: nodes and edges as requests_guide describes; id and version are ignored"`
}

type requestProcessSaveOut struct {
	Key      string                  `json:"key"`
	Version  int                     `json:"version" jsonschema:"the version publishing the draft would make"`
	Problems []domain.ProcessProblem `json:"problems" jsonschema:"what stops publishing; empty when the draft can be published"`
}

type requestProcessValidateIn struct {
	Graph domain.Process `json:"graph"`
}

type requestProcessValidateOut struct {
	OK       bool                    `json:"ok"`
	Problems []domain.ProcessProblem `json:"problems"`
}

type requestProcessPublishIn struct {
	Key     string            `json:"key"`
	Migrate bool              `json:"migrate,omitempty" jsonschema:"move the requests open on earlier versions to the new one; otherwise they finish on their own version"`
	Mapping map[string]string `json:"mapping,omitempty" jsonschema:"with migrate: where open requests on a node the new version lacks go, old node id to new node id"`
	Note    string            `json:"note,omitempty" jsonschema:"why, for the admin"`
}

func (t tools) addRequestProcesses(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "requests_guide", Description: "Read this before changing a requests process: the graph " +
		"format (states, steps, who takes them, fields, conditions, approvals), drafts, versions and publishing."},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: requestsGuide}}}, nil, nil
		})
	mcp.AddTool(s, &mcp.Tool{Name: "requests_process_get", Description: "One requests process in full: its latest " +
		"published graph, its draft, its versions and where its open requests stand (counts by version and node, no people)."},
		handler(t, func(ctx context.Context, _ domain.Actor, in requestProcessGetIn) (requestProcessGetOut, error) {
			p, err := t.d.Requests.Process(ctx, in.Key)
			if err != nil {
				return requestProcessGetOut{}, err
			}
			out := requestProcessGetOut{requestProcessOut: processSummary(p), Published: p.Published, Draft: p.Draft,
				Versions: []int{}, Open: []requestProcessOpenOut{}}
			for _, v := range p.Versions {
				out.Versions = append(out.Versions, v.Version)
			}
			for _, o := range p.Open {
				out.Open = append(out.Open, requestProcessOpenOut{Version: o.Version, State: o.State, Count: o.Count})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_process_save", Description: "Save a requests process's draft (or create a " +
		"process). The draft may be unfinished; the answer lists every problem that stops publishing it, each naming its " +
		"node, edge or field. Nothing changes for requests until the draft is published (requests_process_publish)."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestProcessSaveIn) (requestProcessSaveOut, error) {
			p, problems, err := t.d.Requests.SaveProcessDraft(ctx, in.Key, in.Name, in.Graph, a)
			if err != nil {
				return requestProcessSaveOut{}, err
			}
			out := requestProcessSaveOut{Key: p.Key, Problems: problems, Version: 1}
			if p.Published != nil {
				out.Version = p.Published.Version + 1
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_process_validate", Description: "Check a requests process graph without " +
		"saving it: every problem, each naming its node, edge or field."},
		handler(t, func(ctx context.Context, _ domain.Actor, in requestProcessValidateIn) (requestProcessValidateOut, error) {
			ps, err := t.d.Requests.ValidateProcess(ctx, in.Graph)
			return requestProcessValidateOut{OK: len(ps) == 0, Problems: ps}, err
		}))
	if t.d.Proposals != nil {
		mcp.AddTool(s, &mcp.Tool{Name: "requests_process_publish", Description: "Ask an admin to publish a requests " +
			"process's draft as its next version. Nothing changes yet: an admin applies it in the panel; give them the " +
			"admin_url. The draft must have no problems. With migrate, open requests move to the new version (mapping " +
			"names where requests on removed nodes go); without it they finish on their own version."},
			handler(t, func(ctx context.Context, a domain.Actor, in requestProcessPublishIn) (proposalRef, error) {
				return t.propose(ctx, domain.ProposalRequestsProcessPublish, "request_process:"+in.Key,
					domain.RequestProcessPublishPayload{Key: in.Key, ProcessPublishInput: domain.ProcessPublishInput{
						Migrate: in.Migrate, Mapping: in.Mapping}}, in.Note, a)
			}))
	}
}
