package mcpserver

import (
	"context"
	"net/http"
	"slices"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// toolScopes is the scope every tool needs. A tool missing here is never
// offered (TestMCPEveryToolHasAScope keeps the list complete).
var toolScopes = map[string]string{
	"data_catalog": domain.ScopeRead, "data_get": domain.ScopeRead,
	"data_set_value": domain.ScopeData, "data_create_table": domain.ScopeData, "data_update_table_columns": domain.ScopeData,
	"data_rows_upsert": domain.ScopeData, "data_rows_delete": domain.ScopeData, "data_set_visibility": domain.ScopeData,
	"data_delete": domain.ScopeData, "asset_upload": domain.ScopeData,

	"site_settings_get": domain.ScopeRead, "site_settings_save": domain.ScopeSettings,
	"page_guide": domain.ScopeRead, "page_list_versions": domain.ScopeRead, "page_get_version": domain.ScopeRead,
	"page_create_draft": domain.ScopePages, "page_update_draft": domain.ScopePages, "page_copy_to_draft": domain.ScopePages,

	"simple_page_guide": domain.ScopeRead, "simple_page_list": domain.ScopeRead, "simple_page_get": domain.ScopeRead,
	"simple_page_list_versions": domain.ScopeRead,
	"simple_page_create":        domain.ScopePages, "simple_page_create_draft": domain.ScopePages, "simple_page_update_draft": domain.ScopePages,

	"report_guide": domain.ScopeRead, "report_list": domain.ScopeRead, "report_data": domain.ScopeRead, "report_file": domain.ScopeRead,

	"audit_list":    domain.ScopeRead,
	"page_validate": domain.ScopeRead, "simple_page_validate": domain.ScopeRead, "asset_list": domain.ScopeRead,
	"asset_delete":  domain.ScopeData,
	"document_list": domain.ScopeRead, "document_upload": domain.ScopeData, "document_upload_link": domain.ScopeData,
	"document_save": domain.ScopeData, "document_sections_save": domain.ScopeData, "document_delete": domain.ScopeData,
	"feed_list": domain.ScopeRead, "feed_create_draft": domain.ScopePages, "feed_update_draft": domain.ScopePages,

	"questionnaire_guide": domain.ScopeRead, "questionnaire_list": domain.ScopeRead, "questionnaire_get": domain.ScopeRead,
	"questionnaire_validate": domain.ScopeRead, "questionnaire_save_draft": domain.ScopePages, "questionnaire_publish": domain.ScopePages,
	"questionnaire_close": domain.ScopePages, "questionnaire_cancel": domain.ScopePages,

	"proposal_list": domain.ScopeRead, "proposal_get": domain.ScopeRead,

	"stock_guide": domain.ScopeRead, "stock_overview": domain.ScopeRead, "stock_house_get": domain.ScopeRead,
	"stock_rules_preview": domain.ScopeRead,
	"stock_house_save":    domain.ScopeStock, "stock_entrance_rename": domain.ScopeStock, "stock_premise_save": domain.ScopeStock,
	"stock_import": domain.ScopeStock, "stock_rules_apply": domain.ScopeStock, "stock_premise_delete": domain.ScopeStock,
	"stock_entrance_delete": domain.ScopeStock,

	"site_get": domain.ScopeRead, "status_list": domain.ScopeRead, "module_list": domain.ScopeRead,
	"site_save": domain.ScopeSettings, "status_save": domain.ScopeSettings, "module_enable": domain.ScopeSettings,
	"module_disable": domain.ScopeSettings,
	"language_list":  domain.ScopeRead, "language_enable": domain.ScopeSettings, "language_disable": domain.ScopeSettings,
	"module_settings_get": domain.ScopeRead, "label_list": domain.ScopeRead, "chat_list": domain.ScopeRead,
	"module_settings_save": domain.ScopeSettings, "label_save": domain.ScopeSettings, "label_delete": domain.ScopeSettings,
	"notifications_save": domain.ScopeSettings, "chat_accept": domain.ScopeSettings, "chat_mute": domain.ScopeSettings,
	"chat_set_labels": domain.ScopeSettings, "chat_leave": domain.ScopeSettings,

	"system_health": domain.ScopeRead, "vehicles_stats": domain.ScopeRead, "pets_stats": domain.ScopeRead, "community_life": domain.ScopeRead,
	"doorbell_stats": domain.ScopeRead, "doorbell_point_list": domain.ScopeRead,
	"doorbell_point_save": domain.ScopeStock, "doorbell_point_remove": domain.ScopeStock,
	"sign_guide": domain.ScopeRead, "sign_template_list": domain.ScopeRead, "sign_template_get": domain.ScopeRead,
	"sign_template_save": domain.ScopePages, "sign_template_delete": domain.ScopePages,
	"requests_setup_get": domain.ScopeRead, "requests_stats": domain.ScopeRead,
	"requests_category_save": domain.ScopeSettings, "requests_urgency_save": domain.ScopeSettings,
	"requests_deadline_save": domain.ScopeSettings, "requests_deadline_delete": domain.ScopeSettings,
	"requests_work_hours_save": domain.ScopeSettings, "requests_rule_save": domain.ScopeSettings,
	"requests_rule_delete": domain.ScopeSettings, "requests_rule_try": domain.ScopeRead,
	"requests_guide": domain.ScopeRead, "requests_process_get": domain.ScopeRead, "requests_process_validate": domain.ScopeRead,
	"requests_process_save": domain.ScopeSettings, "requests_process_publish": domain.ScopeSettings,
	"fields_list": domain.ScopeRead, "fields_save": domain.ScopeSettings,
	// Owners' names: only with the personal scope.
	"property_export": domain.ScopePersonal, "property_import": domain.ScopePersonal,
	// Requests carry residents' own words: moving them into projects (#459) needs the personal scope.
	"requests_project_list": domain.ScopePersonal, "requests_project_link": domain.ScopePersonal,
	"requests_project_unlink": domain.ScopePersonal, "requests_project_create": domain.ScopePersonal,
	// General meetings (#109): drafts are written like questionnaires; who votes is owners' names.
	"meeting_list": domain.ScopeRead, "meeting_get": domain.ScopeRead, "meeting_sheet": domain.ScopeRead,
	"meeting_create": domain.ScopePages, "meeting_save": domain.ScopePages, "meeting_file_upload": domain.ScopePages,
	"meeting_start": domain.ScopePages, "meeting_cancel": domain.ScopePages, "meeting_delete": domain.ScopePages,
	"meeting_sends_get": domain.ScopeRead, "meeting_sends_save": domain.ScopePages, "meeting_send_now": domain.ScopePages,
	"meeting_results": domain.ScopeRead, "meeting_turnout": domain.ScopeRead,
	"meeting_owners_total": domain.ScopePages, "meeting_remind": domain.ScopePages, "meeting_close": domain.ScopePages,
	"meeting_find_voters": domain.ScopePersonal, "meeting_ballots": domain.ScopePersonal, "meeting_ballot_add": domain.ScopePersonal,
	"meeting_ballot_scans": domain.ScopePersonal, "meeting_ballot_annul": domain.ScopePersonal, "meeting_scan_upload": domain.ScopePersonal,
	"meeting_voters": domain.ScopePersonal, "meeting_voter_sheet": domain.ScopePersonal,
	"meeting_protocol_get": domain.ScopeRead, "meeting_protocol_save": domain.ScopePages, "meeting_vote_list": domain.ScopePersonal,
	// Projects' estimates and expenses (#460): the lines are only for the team, so even reading
	// them needs a scope an admin ticks.
	"project_list": domain.ScopeRead, "project_estimate_get": domain.ScopeSettings,
	"project_estimate_save": domain.ScopeSettings, "project_expense_save": domain.ScopeSettings,
	"project_expense_delete": domain.ScopeSettings,
	// Merging duplicate accounts (#497) names people by phone: personal.
	"person_merge": domain.ScopePersonal,

	"module_guide": domain.ScopeRead, "module_get": domain.ScopeRead, "module_logs": domain.ScopeRead, "module_trace": domain.ScopeRead, "module_map": domain.ScopeRead, "module_kv": domain.ScopeRead, "module_files": domain.ScopeRead, "module_metrics": domain.ScopeRead,
	"module_draft_save": domain.ScopeModules, "module_test": domain.ScopeModules, "module_propose": domain.ScopeModules,
	"module_remove": domain.ScopeModules,

	"role_list": domain.ScopeRoles, "role_get": domain.ScopeRoles, "permission_catalog": domain.ScopeRoles,
	"role_save": domain.ScopeRoles, "role_delete": domain.ScopeRoles, "role_assign": domain.ScopeRoles,
	"role_unassign":        domain.ScopeRoles,
	"guest_pass_type_list": domain.ScopeRoles, "guest_pass_type_save": domain.ScopeRoles, "guest_pass_type_delete": domain.ScopeRoles,
}

// scopeWords says in a tool error what a scope lets an agent do.
var scopeWords = map[string]string{
	domain.ScopeRead:     "read",
	domain.ScopeData:     "change the data space and the community's documents",
	domain.ScopePages:    "write page, news, questionnaire and meeting drafts and design printed signs",
	domain.ScopeStock:    "change the housing stock",
	domain.ScopeSettings: "change the community's settings and its projects' estimates and expenses",
	domain.ScopeModules:  "build modules",
	domain.ScopeRoles:    "see and change roles and types of guest passes",
}

// allowed reports whether a grant with scopes may call tool.
func allowed(tool string, scopes []string) bool {
	need, ok := toolScopes[tool]
	return ok && slices.Contains(scopes, need)
}

// servers keeps one MCP server per set of scopes: tools/list then shows an
// agent only the tools its grant allows.
type servers struct {
	build func() *mcp.Server
	mu    sync.Mutex
	byKey map[string]*mcp.Server
}

func (ss *servers) get(scopes []string) *mcp.Server {
	key := domain.ScopeString(scopes)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if s, ok := ss.byKey[key]; ok {
		return s
	}
	s := ss.build()
	var gone []string
	for name := range toolScopes {
		if !allowed(name, scopes) {
			gone = append(gone, name)
		}
	}
	s.RemoveTools(gone...)
	// A call to a tool outside the grant (an old tool list, a hand-made call)
	// gets a readable tool error instead of "unknown tool".
	s.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if ct, ok := req.(*mcp.CallToolRequest); ok && ct.Params != nil {
				if need, known := toolScopes[ct.Params.Name]; known && !slices.Contains(scopes, need) {
					return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "insufficient_scope: this agent may not " +
						scopeWords[need] + " (scope \"" + need + "\"); an admin can allow it by connecting the agent again and leaving \"" +
						need + "\" ticked"}}}, nil
				}
			}
			return next(ctx, method, req)
		}
	})
	ss.byKey[key] = s
	return s
}

// forRequest picks the server for the grant behind the request's token.
func (ss *servers) forRequest(r *http.Request) *mcp.Server {
	p, ok := principalOf(auth.TokenInfoFromContext(r.Context()))
	if !ok {
		return ss.get([]string{domain.ScopeRead})
	}
	return ss.get(p.Grant.Scopes)
}
