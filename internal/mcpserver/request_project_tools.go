package mcpserver

import (
	"context"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Requests done in a project (#459) through MCP: the same powers a dispatcher has in the panel. Requests carry
// residents' own words, so these tools need the personal scope.

// userHandler adapts a tool body that acts as the connected admin (a domain User), like handler does with the actor.
func userHandler[In, Out any](t tools, fn func(context.Context, domain.User, domain.Actor, In) (Out, error)) mcp.ToolHandlerFor[In, Out] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
		var zero Out
		u, err := t.user(req)
		if err != nil {
			return nil, zero, err
		}
		return handler(t, func(ctx context.Context, a domain.Actor, in In) (Out, error) { return fn(ctx, u, a, in) })(ctx, req, in)
	}
}

// placeText names a request's place in one line: house, entrance, premise, the resident's own words.
func placeText(p domain.RequestPlace) string {
	var parts []string
	if p.HouseName != "" {
		parts = append(parts, p.HouseName)
	}
	if p.EntranceName != "" {
		parts = append(parts, p.EntranceName)
	} else if p.EntranceNumber != 0 {
		parts = append(parts, "entrance "+strconv.Itoa(p.EntranceNumber))
	}
	if p.PremiseNumber != "" {
		parts = append(parts, "premise "+p.PremiseNumber)
	}
	if p.Text != "" {
		parts = append(parts, p.Text)
	}
	return strings.Join(parts, ", ")
}

type requestProjectListIn struct {
	ProjectID int64 `json:"project_id,omitempty" jsonschema:"the project whose requests to list; 0 or absent lists the projects requests can move into"`
}

type projectOptionOut struct {
	ID        int64                `json:"id"`
	Title     string               `json:"title"`
	Status    domain.ProjectStatus `json:"status"`
	Published bool                 `json:"published" jsonschema:"false: a draft; residents of its requests then see only that work is planned"`
	Stages    []projectStageOut    `json:"stages" jsonschema:"the visible stages not finished; a request may be moved into one"`
}

type projectStageOut struct {
	ID     int64                `json:"id"`
	Title  string               `json:"title"`
	Status domain.ProjectStatus `json:"status"`
}

type linkedRequestOut struct {
	Number     int64  `json:"number"`
	Title      string `json:"title"`
	State      string `json:"state" jsonschema:"the id of the process step it stands on"`
	Place      string `json:"place"`
	StageID    *int64 `json:"stage_id,omitempty" jsonschema:"the stage it is linked to; absent: the whole project"`
	Duplicates int    `json:"duplicates" jsonschema:"requests merged into it, which follow it"`
}

type requestProjectListOut struct {
	Projects []projectOptionOut `json:"projects,omitempty" jsonschema:"without project_id: the projects requests can move into"`
	Count    int                `json:"count" jsonschema:"with project_id: how many requests the project leads, duplicates included"`
	Requests []linkedRequestOut `json:"requests,omitempty" jsonschema:"with project_id: the requests it leads, newest first"`
}

type requestProjectLinkIn struct {
	ProjectID int64   `json:"project_id" jsonschema:"the project (not finished) to move the requests into"`
	StageID   *int64  `json:"stage_id,omitempty" jsonschema:"one of its visible stages; absent: the whole project"`
	Numbers   []int64 `json:"numbers" jsonschema:"request numbers (up to 200); a duplicate counts as its main request"`
}

type requestProjectUnlinkIn struct {
	Number int64 `json:"number" jsonschema:"the request to take out of its project"`
}

type requestProjectCreateIn struct {
	Title   string  `json:"title" jsonschema:"the new project's title"`
	Summary string  `json:"summary,omitempty" jsonschema:"one or two sentences about the work"`
	Numbers []int64 `json:"numbers" jsonschema:"request numbers (up to 200) to move into it"`
}

type requestProjectDoneOut struct {
	Linked    int    `json:"linked,omitempty"`
	ProjectID int64  `json:"project_id,omitempty"`
	State     string `json:"state,omitempty" jsonschema:"the step the request stands on now"`
}

func (t tools) addRequestProjects(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "requests_project_list", Description: "Requests done in a project: a project " +
		"(Projects module) can lead residents' requests about one problem, e.g. many pothole reports fixed by one repair. " +
		"Without project_id: the projects requests can move into, with their stages. With project_id: how many requests " +
		"it leads and the requests (number, title, step, place). Both Requests and Projects modules must be on."},
		userHandler(t, func(ctx context.Context, u domain.User, _ domain.Actor, in requestProjectListIn) (requestProjectListOut, error) {
			out := requestProjectListOut{}
			if in.ProjectID == 0 {
				list, err := d.Requests.ProjectOptions(ctx, u)
				if err != nil {
					return out, err
				}
				out.Projects = []projectOptionOut{}
				for _, p := range list {
					o := projectOptionOut{ID: p.ID, Title: p.Title, Status: p.Status, Published: p.Published, Stages: []projectStageOut{}}
					for _, st := range p.Stages {
						o.Stages = append(o.Stages, projectStageOut{ID: st.ID, Title: st.Title, Status: st.Status})
					}
					out.Projects = append(out.Projects, o)
				}
				return out, nil
			}
			pr, err := d.Requests.ProjectRequests(ctx, in.ProjectID, u)
			if err != nil {
				return out, err
			}
			out.Count, out.Requests = pr.Count, []linkedRequestOut{}
			for _, it := range pr.Items {
				out.Requests = append(out.Requests, linkedRequestOut{Number: it.Number, Title: it.Title, State: it.State,
					Place: placeText(it.Place), StageID: it.ProjectStageID, Duplicates: it.Duplicates})
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_project_link", Description: "Move requests into a project (or one of its " +
		"stages), as a dispatcher does: each goes to its process's \"In a project\" step, its people are told in the bot, " +
		"then the project's updates and status changes reach them, its (or the stage's) Done closes the requests with the " +
		"project's outcome and its Cancelled hands them back to the dispatcher. A request in another project moves over. " +
		"Find projects with requests_project_list. Written to the audit log."},
		userHandler(t, func(ctx context.Context, u domain.User, a domain.Actor, in requestProjectLinkIn) (requestProjectDoneOut, error) {
			ids, err := d.Requests.IDsOfNumbers(ctx, in.Numbers, "numbers")
			if err != nil {
				return requestProjectDoneOut{}, err
			}
			list, err := d.Requests.LinkToProject(ctx, u, ids, in.ProjectID, in.StageID, a)
			return requestProjectDoneOut{Linked: len(list)}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_project_unlink", Description: "Take a request out of its project: it goes " +
		"back to \"Accepted\" for the dispatcher and its people are told. Written to the audit log."},
		userHandler(t, func(ctx context.Context, u domain.User, a domain.Actor, in requestProjectUnlinkIn) (requestProjectDoneOut, error) {
			ids, err := d.Requests.IDsOfNumbers(ctx, []int64{in.Number}, "number")
			if err != nil {
				return requestProjectDoneOut{}, err
			}
			r, err := d.Requests.UnlinkFromProject(ctx, u, ids[0], a)
			return requestProjectDoneOut{State: r.State}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_project_create", Description: "Make a draft project of requests and move " +
		"them into it: who it is for comes from the requests' places (their entrances or houses, else the whole " +
		"community). Fill in the rest and publish it in the admin panel; until then the requests' residents see only " +
		"that work is planned. Written to the audit log."},
		userHandler(t, func(ctx context.Context, u domain.User, a domain.Actor, in requestProjectCreateIn) (requestProjectDoneOut, error) {
			if d.Projects == nil {
				return requestProjectDoneOut{}, domain.ErrModuleOff
			}
			ids, err := d.Requests.IDsOfNumbers(ctx, in.Numbers, "numbers")
			if err != nil {
				return requestProjectDoneOut{}, err
			}
			p, err := d.Requests.ProjectFromRequests(ctx, d.Projects, u, in.Title, in.Summary, ids, a)
			return requestProjectDoneOut{ProjectID: p.ID, Linked: len(ids)}, err
		}))
}
