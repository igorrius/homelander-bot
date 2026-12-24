package mcpserver

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Rules that open requests from modules' events through MCP (spec 2026-12-15 §9.3). An agent saves a rule that is off;
// one that works is a proposal an admin applies.

type requestRulePlace struct {
	Scope string `json:"scope,omitempty" jsonschema:"premise, entrance, house or community (the default)"`
	ID    int64  `json:"id,omitempty" jsonschema:"a fixed place: its id in the housing stock"`
	From  string `json:"from,omitempty" jsonschema:"instead of id: the event's field that holds the id"`
	Text  string `json:"text,omitempty" jsonschema:"a spot, such as the roof; may use {{field}}"`
}

type requestRuleIn struct {
	ID         int64                  `json:"id,omitempty" jsonschema:"0 or absent creates a rule; a change replaces the whole rule"`
	Name       string                 `json:"name" jsonschema:"what admins call it, at most 60 characters"`
	Topic      string                 `json:"topic" jsonschema:"the bus topic it listens to: one of topics in requests_setup_get, or a core one (module_guide lists them); not request.*"`
	Only       []domain.RuleCondition `json:"only,omitempty" jsonschema:"which events it is about, all must hold (kind eq lift); fields are the payload's, nested as a.b"`
	When       []domain.RuleCondition `json:"when,omitempty" jsonschema:"what opens a request, all must hold (state eq off)"`
	Hold       int                    `json:"hold_minutes,omitempty" jsonschema:"open only after it has held this long; 0: at once"`
	Key        string                 `json:"key,omitempty" jsonschema:"names the thing the event is about (lift:{{id}}): one open request for each; needed when the topic covers several things"`
	CategoryID int64                  `json:"category_id"`
	UrgencyID  int64                  `json:"urgency_id,omitempty" jsonschema:"absent: the category's default"`
	Title      string                 `json:"title" jsonschema:"the request's title, may use {{field}}, in the community's language"`
	Text       string                 `json:"text,omitempty" jsonschema:"its first public comment, may use {{field}}"`
	Place      requestRulePlace       `json:"place,omitzero"`
	Until      []domain.RuleCondition `json:"until,omitempty" jsonschema:"the recovery, all must hold (state eq on)"`
	UntilText  string                 `json:"until_text,omitempty" jsonschema:"with until: the public comment added then, may use {{field}}"`
	UntilEdge  string                 `json:"until_edge,omitempty" jsonschema:"with until: the id of an edge of the category's process to take then; its who must have module"`
	Enabled    bool                   `json:"enabled,omitempty" jsonschema:"true asks an admin to turn the rule on: a proposal, nothing changes until they apply it"`
	Note       string                 `json:"note,omitempty" jsonschema:"for a proposal: why, for the admin"`
}

func (in requestRuleIn) rule() domain.RequestRule {
	return domain.RequestRule{ID: in.ID, Name: in.Name, Enabled: in.Enabled, Topic: in.Topic, Only: in.Only, When: in.When,
		Hold: in.Hold, Key: in.Key, CategoryID: in.CategoryID, UrgencyID: in.UrgencyID, Title: in.Title, Text: in.Text,
		Place: domain.RulePlace(in.Place), Until: in.Until, UntilText: in.UntilText, UntilEdge: in.UntilEdge}
}

type requestRuleOut struct {
	requestRuleIn
	Status    string     `json:"status" jsonschema:"on or off"`
	FiredAt   *time.Time `json:"fired_at" jsonschema:"when it last opened a request"`
	LastError string     `json:"last_error" jsonschema:"why it last could not: the field that was wrong, rate_limited or too_many_keys"`
}

func ruleOut(x domain.RequestRule) requestRuleOut {
	status := "off"
	if x.Enabled {
		status = "on"
	}
	return requestRuleOut{Status: status, requestRuleIn: requestRuleIn{ID: x.ID, Name: x.Name, Topic: x.Topic, Only: x.Only, When: x.When, Hold: x.Hold,
		Key: x.Key, CategoryID: x.CategoryID, UrgencyID: x.UrgencyID, Title: x.Title, Text: x.Text, Place: requestRulePlace(x.Place),
		Until: x.Until, UntilText: x.UntilText, UntilEdge: x.UntilEdge, Enabled: x.Enabled}, FiredAt: x.FiredAt, LastError: x.LastError}
}

type requestRuleSaveOut struct {
	Rule     *requestRuleOut `json:"rule,omitempty" jsonschema:"the saved rule; absent when an admin has to apply it"`
	Proposal *proposalRef    `json:"proposal,omitempty" jsonschema:"the proposal an admin applies"`
}

type requestRuleTryIn struct {
	Rule    requestRuleIn  `json:"rule"`
	Payload map[string]any `json:"payload" jsonschema:"an event as the module would publish it"`
}

type requestRuleDeleteIn struct {
	ID int64 `json:"id"`
}

func (t tools) addRequestRules(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "requests_rule_save", Description: "Create (no id) or change a rule that opens a request " +
		"when a module publishes an event (a lift stopped), without writing code. It is saved turned off; with enabled, or " +
		"for a rule that is on now, it becomes a proposal an admin applies: give them the admin_url. Try it first with " +
		"requests_rule_try. Read requests_guide, section 4, first."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestRuleIn) (requestRuleSaveOut, error) {
			x := in.rule()
			propose := x.Enabled
			if x.ID != 0 && !propose {
				have, err := t.d.Requests.Rules(ctx)
				if err != nil {
					return requestRuleSaveOut{}, err
				}
				propose = slices.ContainsFunc(have, func(o domain.RequestRule) bool { return o.ID == x.ID && o.Enabled })
			}
			if propose {
				if t.d.Proposals == nil {
					return requestRuleSaveOut{}, domain.ErrForbidden
				}
				ref, err := t.propose(ctx, domain.ProposalRequestsRule, "requests_rules:setup", x, in.Note, a)
				return requestRuleSaveOut{Proposal: &ref}, err
			}
			x, err := t.d.Requests.SaveRule(ctx, x, a)
			if err != nil {
				return requestRuleSaveOut{}, err
			}
			out := ruleOut(x)
			return requestRuleSaveOut{Rule: &out}, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_rule_try", Description: "Say what a rule, saved or not, would make of an event: " +
		"whether it is about it, opens a request or is the recovery, and the request's key, title and place. Nothing is saved."},
		handler(t, func(ctx context.Context, _ domain.Actor, in requestRuleTryIn) (domain.RuleTrial, error) {
			raw, err := json.Marshal(in.Payload)
			if err != nil {
				return domain.RuleTrial{}, err
			}
			return t.d.Requests.TryRule(ctx, in.Rule.rule(), raw)
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "requests_rule_delete", Description: "Delete a rule that opens requests, by its id " +
		"(requests_setup_get). The requests it opened stay."},
		handler(t, func(ctx context.Context, a domain.Actor, in requestRuleDeleteIn) (requestRuleDeleteIn, error) {
			return in, t.d.Requests.DeleteRule(ctx, in.ID, a)
		}))
}
