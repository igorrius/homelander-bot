package mcpserver

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// QuestionnaireGuide tells an agent how a questionnaire is built; questionnaire_guide returns it.
//
//go:embed questionnaire_guide.md
var QuestionnaireGuide string

// QuestionnaireGuideURI is the guide as a resource.
const QuestionnaireGuideURI = "homelander://guide/questionnaire"

type (
	qListIn struct {
		Tab    string `json:"tab,omitempty" jsonschema:"drafts, open or finished (closed and cancelled); omit for all"`
		Offset int    `json:"offset,omitempty"`
		Limit  int    `json:"limit,omitempty" jsonschema:"1..100, default 50"`
	}
	qListItem struct {
		ID        int64      `json:"id"`
		Title     string     `json:"title"`
		State     string     `json:"state" jsonschema:"draft, open, closed or cancelled"`
		Audience  string     `json:"audience"`
		EndsAt    *time.Time `json:"ends_at,omitempty"`
		Questions int        `json:"questions"`
		AdminURL  string     `json:"admin_url"`
	}
	qListOut struct {
		Questionnaires []qListItem `json:"questionnaires"`
		Total          int         `json:"total"`
	}
	qIDIn struct {
		ID int64 `json:"id"`
	}
	qStatsOut struct {
		Audience  int `json:"audience" jsonschema:"premises or people who fill it in now (0 for a draft)"`
		Submitted int `json:"submitted"`
		Drafts    int `json:"drafts" jsonschema:"responses saved but not sent"`
	}
	qOut struct {
		ID             int64          `json:"id"`
		Title          string         `json:"title"`
		Description    string         `json:"description"`
		State          string         `json:"state"`
		Audience       string         `json:"audience"`
		HouseIDs       []int64        `json:"house_ids"`
		EntranceIDs    []int64        `json:"entrance_ids"`
		StatusIDs      []int64        `json:"status_ids"`
		PremiseTypes   []string       `json:"premise_types"`
		TargetLabelIDs []int64        `json:"target_label_ids"`
		LabelIDs       []int64        `json:"label_ids"`
		AllowEdit      bool           `json:"allow_edit"`
		ResultsVisible bool           `json:"results_visible"`
		AnnounceOnly   bool           `json:"announce_only"`
		EndsAt         *time.Time     `json:"ends_at,omitempty"`
		PublishedAt    *time.Time     `json:"published_at,omitempty"`
		ClosedAt       *time.Time     `json:"closed_at,omitempty"`
		CancelReason   string         `json:"cancel_reason,omitempty"`
		Schema         domain.QSchema `json:"schema"`
		Stats          qStatsOut      `json:"stats"`
		AdminURL       string         `json:"admin_url" jsonschema:"where an admin previews, publishes and reads the answers: give it to the admin"`
	}
	// The form as the tools take it: domain.QSchema with only ids and types required (a draft may be incomplete).
	qConditionIn struct {
		Question string   `json:"question" jsonschema:"the id of an earlier question"`
		Op       string   `json:"op" jsonschema:"equals, not_equals, any_of, answered or not_answered"`
		Values   []string `json:"values,omitempty"`
	}
	qOptionIn struct {
		ID   string `json:"id" jsonschema:"a-z, 0-9, _; stable"`
		Text string `json:"text,omitempty"`
	}
	qQuestionIn struct {
		ID       string        `json:"id" jsonschema:"a-z, 0-9, _, up to 40 characters, unique in the form"`
		Type     string        `json:"type" jsonschema:"info, short_text, long_text, single, multiple, dropdown, yes_no, number, date, phone, email, scale, files, premise or consent"`
		Title    string        `json:"title,omitempty"`
		Help     string        `json:"help,omitempty"`
		Required bool          `json:"required,omitempty"`
		Options  []qOptionIn   `json:"options,omitempty"`
		Other    bool          `json:"other,omitempty"`
		Min      *float64      `json:"min,omitempty"`
		Max      *float64      `json:"max,omitempty"`
		Unit     string        `json:"unit,omitempty"`
		MinLabel string        `json:"minLabel,omitempty"`
		MaxLabel string        `json:"maxLabel,omitempty"`
		Show     *qConditionIn `json:"show,omitempty"`
	}
	qPageIn struct {
		ID          string        `json:"id" jsonschema:"a-z, 0-9, _, up to 40 characters"`
		Title       string        `json:"title,omitempty"`
		Description string        `json:"description,omitempty"`
		Show        *qConditionIn `json:"show,omitempty"`
		Questions   []qQuestionIn `json:"questions"`
	}
	qSchemaIn struct {
		Pages []qPageIn `json:"pages"`
	}
	qDraftIn struct {
		ID             int64      `json:"id,omitempty" jsonschema:"the draft to change; omit to create a new draft"`
		Title          *string    `json:"title,omitempty" jsonschema:"required for a new draft, up to 300 characters"`
		Description    *string    `json:"description,omitempty" jsonschema:"the introduction residents read first, up to 4000 characters"`
		Schema         *qSchemaIn `json:"schema,omitempty" jsonschema:"the whole form: pages with questions (see questionnaire_guide)"`
		Audience       *string    `json:"audience,omitempty" jsonschema:"premise (one response per premises, default), person (each resident) or labels (people with target_label_ids)"`
		HouseIDs       *[]int64   `json:"house_ids,omitempty" jsonschema:"houses in scope (empty: all); not with entrance_ids"`
		EntranceIDs    *[]int64   `json:"entrance_ids,omitempty" jsonschema:"entrances in scope (empty: all)"`
		StatusIDs      *[]int64   `json:"status_ids,omitempty" jsonschema:"residency statuses in scope, from status_list (empty: all)"`
		PremiseTypes   *[]string  `json:"premise_types,omitempty" jsonschema:"premise audience: apartment, nonresidential, technical, parking, storage (empty: apartments and nonresidential)"`
		TargetLabelIDs *[]int64   `json:"target_label_ids,omitempty" jsonschema:"labels audience: the labels whose people fill it in"`
		LabelIDs       *[]int64   `json:"label_ids,omitempty" jsonschema:"labels whose chats, topics and people get the announcement on publishing"`
		AllowEdit      *bool      `json:"allow_edit,omitempty" jsonschema:"answers may change after sending, until it closes (default true)"`
		ResultsVisible *bool      `json:"results_visible,omitempty" jsonschema:"residents see the summary once it is closed"`
		AnnounceOnly   *bool      `json:"announce_only,omitempty" jsonschema:"only announce in the label_ids chats and people: no personal invitation when it opens and no automatic reminder; needs label_ids to publish"`
		EndsAt         *string    `json:"ends_at,omitempty" jsonschema:"RFC 3339 time it closes by itself; empty clears it"`
	}
	qValidateOut struct {
		OK     bool              `json:"ok" jsonschema:"true: an admin can publish it as it is"`
		Errors map[string]string `json:"errors,omitempty" jsonschema:"field path (e.g. pages.0.questions.2.title) → reason (required, invalid, too_long, duplicate, out_of_range, past, …)"`
	}
	qProposeIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"your reason, shown to the admin (up to 500 characters)"`
	}
	qCancelIn struct {
		ID     int64  `json:"id"`
		Reason string `json:"reason" jsonschema:"why it is cancelled: residents read it (up to 500 characters)"`
		Note   string `json:"note,omitempty" jsonschema:"your reason, shown to the admin"`
	}
)

func (t tools) qAdminURL(id int64) string {
	return strings.TrimRight(t.d.PublicURL, "/") + "/admin/modules/questionnaires/" + strconv.FormatInt(id, 10)
}

func qQuestions(s domain.QSchema) int {
	n := 0
	for _, p := range s.Pages {
		for _, q := range p.Questions {
			if q.Type != domain.QInfo && q.Type != domain.QPremise {
				n++
			}
		}
	}
	return n
}

func (t tools) toQ(ctx context.Context, q domain.Questionnaire) (qOut, error) {
	o := qOut{ID: q.ID, Title: q.Title, Description: q.Description, State: string(q.State), Audience: string(q.Audience),
		HouseIDs: nonNil(q.HouseIDs), EntranceIDs: nonNil(q.EntranceIDs), StatusIDs: nonNil(q.StatusIDs), PremiseTypes: []string{},
		TargetLabelIDs: nonNil(q.TargetLabelIDs), LabelIDs: nonNil(q.LabelIDs), AllowEdit: q.AllowEdit, ResultsVisible: q.ResultsVisible, AnnounceOnly: q.AnnounceOnly,
		EndsAt: q.EndsAt, PublishedAt: q.PublishedAt, ClosedAt: q.ClosedAt, CancelReason: q.CancelReason, Schema: q.Schema,
		AdminURL: t.qAdminURL(q.ID)}
	if o.Schema.Pages == nil {
		o.Schema.Pages = []domain.QPage{}
	}
	for _, p := range q.PremiseTypes {
		o.PremiseTypes = append(o.PremiseTypes, string(p))
	}
	if q.State != domain.QDraft {
		st, err := t.d.Questionnaires.Stats(ctx, q)
		if err != nil {
			return o, err
		}
		o.Stats = qStatsOut{Audience: st.Audience, Submitted: st.Submitted, Drafts: st.Drafts}
	}
	return o, nil
}

// qInput turns a draft's fields into the service's input; unset fields stay as they are.
func qInput(in qDraftIn) (domain.QuestionnaireInput, error) {
	out := domain.QuestionnaireInput{Title: in.Title, Description: in.Description, HouseIDs: in.HouseIDs,
		EntranceIDs: in.EntranceIDs, StatusIDs: in.StatusIDs, TargetLabelIDs: in.TargetLabelIDs, LabelIDs: in.LabelIDs,
		AllowEdit: in.AllowEdit, ResultsVisible: in.ResultsVisible, AnnounceOnly: in.AnnounceOnly}
	if in.Schema != nil {
		// The same JSON as domain.QSchema.
		raw, err := json.Marshal(in.Schema)
		if err != nil {
			return out, err
		}
		var sc domain.QSchema
		if err := json.Unmarshal(raw, &sc); err != nil {
			return out, err
		}
		if sc.Pages == nil {
			sc.Pages = []domain.QPage{}
		}
		out.Schema = &sc
	}
	if in.Audience != nil {
		a := domain.QAudience(*in.Audience)
		out.Audience = &a
	}
	if in.PremiseTypes != nil {
		ts := make([]domain.PremiseType, 0, len(*in.PremiseTypes))
		for _, p := range *in.PremiseTypes {
			ts = append(ts, domain.PremiseType(p))
		}
		out.PremiseTypes = &ts
	}
	if in.EndsAt != nil {
		var at time.Time
		if *in.EndsAt != "" {
			var err error
			if at, err = time.Parse(time.RFC3339, *in.EndsAt); err != nil {
				return out, inputError("ends_at must be an RFC 3339 time, such as 2026-12-31T18:00:00+02:00")
			}
		}
		out.EndsAt = &at
	}
	return out, nil
}

// addQuestionnaires adds the questionnaire tools. An agent writes drafts; publishing, closing and cancelling are
// proposals an admin applies; the answers are read as the questionnaire report (report_data).
func (t tools) addQuestionnaires(s *mcp.Server) {
	qs := t.d.Questionnaires
	s.AddResource(&mcp.Resource{URI: QuestionnaireGuideURI, Name: "questionnaire-guide", Title: "How to build Homelander questionnaires", MIMEType: "text/markdown"},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: QuestionnaireGuideURI, MIMEType: "text/markdown", Text: QuestionnaireGuide}}}, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "questionnaire_guide", Description: "Read this before building a questionnaire (an advanced poll: a form residents fill in, a damage survey, an inventory; residents see it as a poll): the process, question types, conditions, who fills it in, settings, and how to read the answers."},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: QuestionnaireGuide}}}, nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "questionnaire_list", Description: "List the questionnaires (advanced polls), newest first: drafts, open, finished (closed and cancelled), with their state, audience, end and admin_url."},
		handler(t, func(ctx context.Context, _ domain.Actor, in qListIn) (qListOut, error) {
			if in.Limit == 0 {
				in.Limit = 50
			}
			if in.Limit < 1 || in.Limit > 100 || in.Offset < 0 {
				return qListOut{}, inputError("limit must be 1..100 and offset at least 0")
			}
			if _, ok := domain.QuestionnaireTabStates[in.Tab]; !ok {
				return qListOut{}, inputError("tab: drafts, open or finished, or omit it")
			}
			list, total, err := qs.List(ctx, in.Tab, in.Limit, in.Offset)
			out := qListOut{Questionnaires: make([]qListItem, 0, len(list)), Total: total}
			for _, q := range list {
				out.Questionnaires = append(out.Questionnaires, qListItem{ID: q.ID, Title: q.Title, State: string(q.State),
					Audience: string(q.Audience), EndsAt: q.EndsAt, Questions: qQuestions(q.Schema), AdminURL: t.qAdminURL(q.ID)})
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "questionnaire_get", Description: "Read one questionnaire: its form (schema), who fills it in, settings, state and counts. For the answers use report_data with kind questionnaire."},
		handler(t, func(ctx context.Context, _ domain.Actor, in qIDIn) (qOut, error) {
			q, err := qs.Get(ctx, in.ID)
			if err != nil {
				return qOut{}, err
			}
			return t.toQ(ctx, q)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "questionnaire_save_draft", Description: "Create a draft questionnaire (no id) or change a draft (id): only the fields given change, and schema is always the whole form. The form is checked as you save; a draft may still be incomplete (run questionnaire_validate). Nothing reaches residents: an admin publishes it; give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in qDraftIn) (qOut, error) {
			qi, err := qInput(in)
			if err != nil {
				return qOut{}, err
			}
			var q domain.Questionnaire
			if in.ID == 0 {
				if in.Title == nil {
					return qOut{}, inputError("title is required for a new draft")
				}
				q, err = qs.Create(ctx, qi, a)
			} else {
				var cur domain.Questionnaire
				if cur, err = qs.Get(ctx, in.ID); err != nil {
					return qOut{}, err
				}
				if cur.State != domain.QDraft {
					return qOut{}, plainError("this questionnaire is " + string(cur.State) + ": only drafts are written here; an admin changes it in the panel")
				}
				q, err = qs.Update(ctx, in.ID, qi, a)
			}
			if err != nil {
				return qOut{}, err
			}
			return t.toQ(ctx, q)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "questionnaire_validate", Description: "Run every check publishing runs on a questionnaire, without changing it: ok, or the fields to fix."},
		handler(t, func(ctx context.Context, _ domain.Actor, in qIDIn) (qValidateOut, error) {
			err := qs.Validate(ctx, in.ID)
			var ve *domain.ValidationError
			if errors.As(err, &ve) {
				return qValidateOut{Errors: ve.Fields}, nil
			}
			return qValidateOut{OK: err == nil}, err
		}))

	propose := func(name, kind, desc string) {
		mcp.AddTool(s, &mcp.Tool{Name: name, Description: desc},
			handler(t, func(ctx context.Context, a domain.Actor, in qProposeIn) (proposalRef, error) {
				return t.propose(ctx, kind, domain.QuestionnaireTarget(in.ID), domain.QuestionnaireProposalPayload{ID: in.ID}, in.Note, a)
			}))
	}
	propose("questionnaire_publish", domain.ProposalQuestionnairePublish, "Propose publishing a draft questionnaire (run questionnaire_validate first). Nothing changes until an admin applies it in the panel; then it opens, the announcement goes to its label_ids and everyone who has to answer gets an invitation (unless announce_only). Give the admin the admin_url.")
	propose("questionnaire_close", domain.ProposalQuestionnaireClose, "Propose closing an open questionnaire now (it stops taking answers; residents get the summary when results_visible is on). Nothing changes until an admin applies it in the panel.")
	mcp.AddTool(s, &mcp.Tool{Name: "questionnaire_cancel", Description: "Propose cancelling an open questionnaire with a reason residents read; its answers stay for admins. Nothing changes until an admin applies it in the panel."},
		handler(t, func(ctx context.Context, a domain.Actor, in qCancelIn) (proposalRef, error) {
			return t.propose(ctx, domain.ProposalQuestionnaireCancel, domain.QuestionnaireTarget(in.ID),
				domain.QuestionnaireProposalPayload{ID: in.ID, Reason: in.Reason}, in.Note, a)
		}))
}
