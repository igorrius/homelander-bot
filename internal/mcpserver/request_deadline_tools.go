package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Deadlines of requests through MCP (spec 2026-12-15 §7): the rules and the working hours, the same as in the panel.

type requestDeadlineOut struct {
	ID         int64                 `json:"id"`
	CategoryID *int64                `json:"category_id"`
	UrgencyID  *int64                `json:"urgency_id"`
	Process    string                `json:"process"`
	State      string                `json:"state"`
	Limit      int                   `json:"limit_minutes"`
	WorkHours  bool                  `json:"work_hours"`
	Steps      []domain.DeadlineStep `json:"steps"`
	Enabled    bool                  `json:"enabled"`
}

func deadlineOut(d domain.RequestDeadline) requestDeadlineOut {
	if d.Steps == nil {
		d.Steps = []domain.DeadlineStep{}
	}
	return requestDeadlineOut{ID: d.ID, CategoryID: d.CategoryID, UrgencyID: d.UrgencyID, Process: d.Process, State: d.State,
		Limit: d.Limit, WorkHours: d.WorkHours, Steps: d.Steps, Enabled: d.Enabled}
}

type requestDeadlineStepIn struct {
	After     int    `json:"after" jsonschema:"minutes from the deadline: negative is before it, 0 at it, positive after it; counted on the rule's clock"`
	Do        string `json:"do" jsonschema:"remind (the people the request waits for), dispatchers, label, urgency or edge"`
	LabelID   int64  `json:"label_id,omitempty" jsonschema:"for label: a label's id (label_list)"`
	UrgencyID int64  `json:"urgency_id,omitempty" jsonschema:"for urgency: the urgency to set"`
	Edge      string `json:"edge,omitempty" jsonschema:"for edge: the id of an edge leaving the step; only for a rule on a step"`
	Text      string `json:"text,omitempty" jsonschema:"for edge: the text it asks for (an outcome), or a public comment, in the community's language"`
}

type requestDeadlineIn struct {
	ID         int64                   `json:"id,omitempty" jsonschema:"0 or absent creates a rule; a change replaces the whole rule"`
	CategoryID *int64                  `json:"category_id,omitempty" jsonschema:"only this category; absent: any"`
	UrgencyID  *int64                  `json:"urgency_id,omitempty" jsonschema:"only this urgency; absent: any"`
	Process    string                  `json:"process,omitempty" jsonschema:"with state: the process whose step is limited; both absent: the time from filing to closing"`
	State      string                  `json:"state,omitempty" jsonschema:"the step's node id"`
	Limit      int                     `json:"limit_minutes" jsonschema:"how long it may take, in minutes, at least 5"`
	WorkHours  bool                    `json:"work_hours,omitempty" jsonschema:"count only the community's working hours; false: day and night"`
	Steps      []requestDeadlineStepIn `json:"steps,omitempty" jsonschema:"what happens and when, at most 10"`
	Disabled   bool                    `json:"disabled,omitempty" jsonschema:"keep the rule but turn it off"`
}

type requestDeadlineDeleteIn struct {
	ID int64 `json:"id"`
}

type requestWorkHoursIn struct {
	Days    []*domain.WorkDay `json:"days" jsonschema:"exactly 7 entries, Monday to Sunday: from and to as HH:MM, or null for a day off"`
	DaysOff []string          `json:"days_off,omitempty" jsonschema:"dates nobody works, YYYY-MM-DD, such as public holidays; replaces the list"`
}

func (t tools) addRequestDeadlines(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "requests_deadline_save", Description: "Create (no id) or change a deadline rule of " +
		"requests: how long a request may stand on one step of its process, or take from filing to closing, for a category or " +
		"an urgency or any, and what happens before, at and after the deadline (remind, tell the dispatchers or a label, set the " +
		"urgency, take an edge by itself). It applies to open requests at once but acts only on moments still to come. Read " +
		"requests_guide, section 3, first."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestDeadlineIn) (requestDeadlineOut, error) {
			d := domain.RequestDeadline{ID: in.ID, CategoryID: in.CategoryID, UrgencyID: in.UrgencyID, Process: in.Process,
				State: in.State, Limit: in.Limit, WorkHours: in.WorkHours, Enabled: !in.Disabled}
			for _, st := range in.Steps {
				d.Steps = append(d.Steps, domain.DeadlineStep(st))
			}
			d, err := t.d.Requests.SaveDeadline(ctx, d, a)
			return deadlineOut(d), err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_deadline_delete", Description: "Delete a deadline rule of requests by its id " +
		"(requests_setup_get). What it did stays in the requests' history. To stop it for a while, save it with disabled instead."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestDeadlineDeleteIn) (requestDeadlineDeleteIn, error) {
			return in, t.d.Requests.DeleteDeadline(ctx, in.ID, a)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_work_hours_save", Description: "Set the community's working hours for deadline " +
		"rules that count only those: the hours of each weekday and the dates off. It replaces both."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestWorkHoursIn) (domain.WorkHours, error) {
			h := domain.WorkHours{DaysOff: in.DaysOff}
			if len(in.Days) != len(h.Days) {
				return h, &domain.ValidationError{Fields: map[string]string{"days": "invalid"}}
			}
			copy(h.Days[:], in.Days)
			return t.d.Requests.SaveWorkHours(ctx, h, a)
		}))
}
