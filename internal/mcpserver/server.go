// Package mcpserver serves Homelander's MCP endpoint: tools through which an
// admin's AI agent manages the data space and writes home-page drafts. Every
// request carries an OAuth access token from domain.McpAuthService; the tools
// act as that admin, marked "via MCP" in the audit log.
package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// Deps are the services the tools call.
type Deps struct {
	Auth *domain.McpAuthService
	// Users serves person_merge (nil: not offered).
	Users *domain.UserService
	Data  *domain.DataService
	Pages *domain.PageService
	// SiteSettings serves site_settings_get and site_settings_save (nil: neither).
	SiteSettings *domain.SiteSettingsService
	SimplePages  *domain.SimplePageService
	Catalog      *domain.CatalogService
	// Languages serves the tools that add and translate languages (nil: only
	// language_list, language_enable and language_disable).
	Languages *domain.LanguageService
	// Stock serves the housing stock tools (nil: none of them).
	Stock *domain.StockService
	// Fields serves the custom field tools (nil: none of them).
	Fields *domain.FieldService
	// Modules serves module_list, module_enable and module_disable (nil: none of them).
	Modules *domain.ModuleService
	// Runtime serves the tools that build, test and propose modules a model
	// writes (nil: none of them).
	Runtime *domain.ModuleRuntime
	// Labels and Chats serve the label, notification and chat tools (chat tools need both).
	Labels *domain.LabelService
	Chats  *domain.ChatService
	// Questionnaires serves the questionnaire tools (nil: none of them).
	Questionnaires *domain.QuestionnaireService
	// Feed, Penalties and Projects serve module_settings_* for their modules
	// (with SimplePages for pages); nil leaves a module out.
	Feed      *domain.FeedService
	Penalties *domain.PenaltyService
	Projects  *domain.ProjectService // also the project_* tools
	// Vehicles serves vehicles_stats and module_settings_* for the Vehicles module (nil: neither).
	Vehicles *domain.VehicleService
	// Pets serves pets_stats and module_settings_* for the Pets module (nil: neither).
	Pets *domain.PetService
	// Documents serves the document_* tools (nil: none of them).
	Documents *domain.DocumentLibrary
	// Doors serves the doorbell_* and sign_* tools (nil: none of them).
	Doors *domain.DoorService
	// Life serves community_life (nil: not offered).
	Life *domain.CommunityLifeService
	// Requests serves the requests_* tools (nil: none of them).
	Requests *domain.RequestService
	// Meetings serves the meeting_* tools (nil: none of them).
	Meetings *domain.MeetingService
	// Roles serves the role tools (nil: none of them); PermissionTexts names the core permissions in
	// permission_catalog (the panel's English texts).
	Roles           *domain.RoleService
	PermissionTexts map[domain.Permission]domain.PermissionText
	// Guests serves the guest_pass_type_* tools (nil: none of them).
	Guests *domain.GuestPassService
	// Proposals keeps the changes that wait for an admin (deletes, wider
	// visibility); without it those changes are refused.
	Proposals *domain.ProposalService
	// Reports and Render serve the report tools (both set, or none of them).
	// Audit serves audit_list (nil: no audit tool).
	Audit   domain.AuditRepo
	Reports *domain.ReportLibrary
	Render  ReportRenderer
	// Health serves system_health (nil: not offered).
	Health Health
	// Meter records tool calls (nil: nothing is recorded).
	Meter     metric.Meter
	Limits    *ratelimit.Limiter
	PublicURL string
	Now       domain.Clock
	Log       *slog.Logger // nil discards
}

const (
	rateLimit   = 300
	rateWindow  = time.Minute
	maxBodySize = 32 << 20 // a page draft of 20 MiB in base64, plus JSON
)

const instructions = `Homelander is the website and bot of one resident community. Through these tools you act as the admin who connected you.
- The data space holds named values and tables (keys like "house.address"). Each item has a visibility: public (anyone), residents (signed-in residents and admins) or admins (only admins). Site pages read public items themselves and get residents items from the header when a resident is logged in. Items with an owner (e.g. "feed.posts", owner module:feed) are written by a built-in module: read-only except their visibility. "premises.stats" (owner core:premises) is kept by the system: how many premises of each type (apartment, nonresidential, technical, parking, storage) each house has and in total, and their total area in m² (area_total); it has no premise numbers and says nothing about who lives where.
- Before writing or changing the site (index.html is the home page, every other root *.html is a page at /<name>), call page_guide (also the resource homelander://guide/page): the page runs in a sandbox with strict rules, under our header or, in the full layout, in the whole window with the <homelander-account> sign-in widget. The site's own settings (a holiday theme by dates, a banner), declared in its homelander.json, are read and changed with site_settings_get and site_settings_save.
- Simple pages (house chat rules and other text pages at /p/<slug>) are Markdown in Homelander's own design, written with the simple_page_* tools; call simple_page_guide first.
- Reports (poll turnout and results, project collections, general meetings, ownership register, coverage) are read with report_list, report_data and report_file. To make a custom report, poster, slides or dashboard, call report_guide first (also the resource homelander://guide/report): everything you make must carry a visible "Powered by Homelander" credit with the repository link, and per-flat data never goes on public site pages.
- Custom fields (fields admins define for a kind of record, such as a registry number on owners' ownership records) are read with fields_list and defined with fields_save. With the personal scope, property_export gives the ownership register (owners' names, shares, starts, exported fields) as CSV and property_import loads owners and field values from CSV (a register extract, an old table, another instance's export): preview first, new records wait for an admin's check with a scan.
- The housing stock (houses, entrances, premises and the floor rules that make them) is read with stock_overview and stock_house_get and set up with the stock_* tools; call stock_guide first (also the resource homelander://guide/stock), especially when working from photos, floor plans or tables. The stock never says who lives where.
- Community settings (the site's name, texts and icon, its languages, residency statuses, modules) are read with site_get, language_list, status_list and module_list and changed with site_save, language_enable, language_disable, status_save and module_enable. Write texts only in the languages the community uses (languages in site_get). A language the system does not ship is added and translated with language_add, language_strings_get, language_strings_save and language_validate; deleting one (language_delete) is a proposal. Turning a module off (module_disable) is a proposal. A module's own settings are read and changed with module_settings_get and module_settings_save.
- Modules you build: the admin can ask you to build a module, JavaScript that reacts to events (a schedule, a change in the data space, a message in a group, another module's event) and keeps its own data. Read module_guide first (also the resource homelander://guide/module) and follow its process: agree the requirements and a plan with the admin, save a draft (module_draft_save), test it in the sandbox (module_test) until it passes, then propose it (module_propose); only an admin installs it. module_list and module_get show modules and drafts; module_logs and module_metrics show how an installed module is doing, and module_kv what it keeps in its own storage (kv). The guide lists every limit; mind the ones of kv (one value for the whole community grows past them). Removing an installed module (module_remove) is a proposal.
- Labels route messages: a message sent to a label reaches every accepted chat and forum topic carrying it and, privately, every person an admin gave it (news, polls, project status, reports, modules, notices, backups alike). Each residency status (owner, tenant, …) has a label the system keeps on exactly the people with a residency of it (status_id in label_list), so a send to it reaches, say, every owner. Read them with label_list and chat_list (you never see messages or members); change them with label_save, chat_set_labels, chat_accept, chat_mute and notifications_save. Deleting a label (label_delete) and leaving a chat (chat_leave) are proposals.
- Advanced polls (questionnaires: forms residents fill in, a damage survey, an inventory, a sign-up; the Polls module's second kind next to simple one-question votes, and residents only ever see the word "poll"): call questionnaire_guide first (also the resource homelander://guide/questionnaire). Read them with questionnaire_list and questionnaire_get, write drafts with questionnaire_save_draft and check them with questionnaire_validate; publishing, closing and cancelling (questionnaire_publish, questionnaire_close, questionnaire_cancel) are proposals. The answers are the report of kind "questionnaire" (report_data, report_file), never with texts, phones or names.
- Projects' money (repairs, purchases): project_list, then project_estimate_get for the estimate (planned lines), the expenses and plan against fact. When the admin gives you a bill or a receipt, read it, match each row to an estimate line by its meaning, tell the admin what goes where and what matches nothing, then record it with project_expense_save (rows without a line count as outside the estimate). A contractor's quote not paid yet is a plan: project_estimate_save.
- News posts: read them with feed_list and write drafts with feed_create_draft and feed_update_draft; an admin publishes a draft and chooses where it goes (give them the admin_url).
- page_validate and simple_page_validate run every check of a draft without saving: use them before writing. Pages may not load anything from other sites (no CDNs, fonts, analytics, images). asset_list shows uploaded files and whether anything uses them; asset_delete removes an unused one.
- You can only write drafts of pages. An admin previews and publishes them in the admin panel; give them the admin_url you get back.
- Deleting a data item or a label, leaving a chat, making a data item more visible (admins → residents → public), deleting a premise or an entrance, and applying floor rules that remove premises are proposals: nothing changes until an admin applies them in the panel. Such a tool answers with a proposal and its admin_url; give it to the admin, and read the decision later with proposal_get or proposal_list.
- Roles (named sets of permissions an admin gives to people) are read with role_list, role_get and permission_catalog. Creating a role, renaming it, narrowing it (role_save) and taking a role from a phone the admin gives you (role_unassign) happen at once. Adding permissions to a role in use (role_save), deleting a role someone holds (role_delete) and giving a role to a phone (role_assign, always) are proposals. You never see people: only how many hold a role, and role_assign answers the same whether or not anyone has the phone. The Administrator role is never changed through you. Residents (key resident) is held by every resident automatically: only its permissions change (modules' ordinary ones), and it is never given, taken or deleted.
- Guest passes let someone from outside (a visitor, a courier, a contractor) use some modules' actions in the bot for a while, through a one-time link a resident or an admin issues with /guest or in the cabinet. You set up their types with guest_pass_type_list, guest_pass_type_save and guest_pass_type_delete: which modules' ordinary permissions a type gives, who may issue it, how many at once and for how long. What lets people do or give more, and deleting a type in use, are proposals. You never see who issues or uses a pass, and you issue none. They need the module guestpasses on (module_enable).
- General meetings of co-owners (the formal vote by area on signed sheets, the Meetings module; not a poll): list and read them with meeting_list and meeting_get, prepare a draft with meeting_create, meeting_save and meeting_file_upload, and look at the sheet people fill in with meeting_sheet. Starting, closing, cancelling and deleting (meeting_start, meeting_close, meeting_cancel, meeting_delete) are proposals. meeting_results counts a running or closed voting and meeting_turnout lists the premises that took part; its reports are kind meeting of report_data and report_file. meeting_sends_get shows the rules that send those reports to chats; changing them (meeting_sends_save) and sending now (meeting_send_now) are proposals. meeting_protocol_get draws the protocol and meeting_protocol_save writes its number, chair, secretary and how the meeting went. With the personal scope, meeting_voters lists the owners who vote, meeting_voter_sheet gives an owner's filled-in sheet, and paper sheets are entered with meeting_find_voters, meeting_scan_upload and meeting_ballot_add (corrected with meeting_ballot_annul, listed with meeting_ballots); meeting_vote_list draws the list of who voted how.
- The community's documents (the Documents module, off by default: the charter, estimates, reports, contracts as files or links, each for everyone, residents or admins): read them with document_list; put a file in with document_upload (up to about 20 MB) or document_upload_link, then document_save. A site page lists them from the data items documents.list (public) and documents.residents. Ask the admin who should see each one, and never put a paper with surnames, phones, flat numbers or signatures up for everyone without their word. Showing anything to everyone and document_delete are proposals.
- The doorbell (the Doorbell module, off by default: a visitor scans the QR code at an entrance or on a flat's door and rings the flat through the bot): give places codes with doorbell_point_list and doorbell_point_save; doorbell_stats counts rings, never who visited whom. To design printed signs for this house or its flats, call sign_guide first (also the resource homelander://guide/sign), then sign_template_list, sign_template_get and sign_template_save.
- A person who registered twice (two phones, two accounts): with the personal scope, person_merge proposes to merge the duplicate account into the one to keep, by the two phones the admin gave you. An admin sees both people and what moves in the panel and applies it; you never learn who has the phones.
- Phone numbers in the data space (phone values and phone columns) are masked for you unless the admin gave you the personal permission: every digit but the last two is •. Never write a masked number back; leave those cells out and they stay as they are.
- Everything you change is recorded in the audit log as the admin, via MCP; read it with audit_list (this_agent: true for your own changes) to check or explain what was done.
- The admin chose what you may do when connecting you: you see only the tools you are allowed. If a tool answers insufficient_scope, tell the admin which permission to tick when they connect you again.`

// New returns the /mcp handler: bearer-token auth, a per-grant rate limit,
// and the MCP Streamable HTTP transport (stateless, JSON responses).
func New(d Deps) http.Handler {
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	t := tools{d}
	measure := measureTools(d.Meter)
	build := func() *mcp.Server {
		s := mcp.NewServer(&mcp.Implementation{Name: "homelander", Title: "Homelander", Version: "1"},
			&mcp.ServerOptions{Instructions: instructions})
		t.addData(s)
		t.addPages(s)
		t.addPageChecks(s)
		t.addAssets(s)
		if d.SimplePages != nil {
			t.addSimplePages(s)
		}
		if d.Reports != nil && d.Render != nil {
			t.addReports(s)
		}
		if d.Proposals != nil {
			t.addProposals(s)
		}
		if d.Stock != nil {
			t.addStock(s)
		}
		t.addSettings(s)
		t.addLanguages(s)
		t.addCommunity(s)
		if d.Health != nil {
			t.addHealth(s)
		}
		if d.Audit != nil {
			t.addAudit(s)
		}
		if d.Feed != nil {
			t.addFeed(s)
		}
		if d.Runtime != nil {
			t.addModules(s)
		}
		if d.Questionnaires != nil {
			t.addQuestionnaires(s)
		}
		if d.Vehicles != nil {
			t.addVehicles(s)
		}
		if d.Pets != nil {
			t.addPets(s)
		}
		if d.Doors != nil {
			t.addDoorbell(s)
		}
		if d.Documents != nil {
			t.addDocuments(s)
		}
		if d.Life != nil {
			t.addCommunityLife(s)
		}
		if d.Requests != nil {
			t.addRequests(s)
			t.addRequestProcesses(s)
			t.addRequestDeadlines(s)
			t.addRequestRules(s)
			t.addRequestProjects(s)
		}
		if d.Meetings != nil {
			t.addMeetings(s)
		}
		if d.Projects != nil {
			t.addProjects(s)
		}
		if d.Fields != nil {
			t.addFields(s)
		}
		if d.Roles != nil {
			t.addRoles(s)
		}
		if d.Guests != nil {
			t.addGuestPasses(s)
		}
		if d.Users != nil {
			t.addPersons(s)
		}
		s.AddReceivingMiddleware(measure)
		return s
	}
	ss := &servers{build: build, byKey: map[string]*mcp.Server{}}
	h := mcp.NewStreamableHTTPHandler(ss.forRequest,
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxBodySize})
	verify := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		p, err := d.Auth.Verify(ctx, token)
		if errors.Is(err, domain.ErrUnauthorized) {
			return nil, fmt.Errorf("%w: token is not valid or the admin lost access", auth.ErrInvalidToken)
		}
		if err != nil {
			d.Log.Error("mcp token check failed", "err", err)
			return nil, errors.New("internal error")
		}
		return &auth.TokenInfo{UserID: strconv.FormatInt(p.User.ID, 10), Expiration: p.ExpiresAt,
			Extra: map[string]any{"principal": p}}, nil
	}
	base := strings.TrimRight(d.PublicURL, "/")
	return LiftWriteDeadline(auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: base + "/.well-known/oauth-protected-resource/mcp",
	})(limit(d, h)))
}

// limit allows rateLimit requests per minute per grant.
func limit(d Deps, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p, ok := principalOf(auth.TokenInfoFromContext(r.Context())); ok && d.Limits != nil &&
			!d.Limits.Allow("mcp:"+strconv.FormatInt(p.Grant.ID, 10), rateLimit, rateWindow) {
			w.Header().Set("Retry-After", "60")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32000,"message":"rate limited: at most 300 requests a minute"}}`))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func principalOf(ti *auth.TokenInfo) (domain.MCPPrincipal, bool) {
	if ti == nil {
		return domain.MCPPrincipal{}, false
	}
	p, ok := ti.Extra["principal"].(domain.MCPPrincipal)
	return p, ok
}

type tools struct{ d Deps }

// actor is who a tool call acts as: the admin behind the token, via MCP.
func actor(req *mcp.CallToolRequest) (domain.Actor, error) {
	var ti *auth.TokenInfo
	if req != nil && req.Extra != nil {
		ti = req.Extra.TokenInfo
	}
	p, ok := principalOf(ti)
	if !ok {
		return domain.Actor{}, errors.New("not authorized")
	}
	id := p.User.ID
	return domain.Actor{UserID: &id, Via: domain.ViaMCP, Client: p.Grant.ClientName, GrantID: p.Grant.ID}, nil
}

// toolError turns a domain error into the readable text of a tool error.
func (t tools) toolError(err error) error {
	var ve *domain.ValidationError
	var pe *domain.ProcessError
	switch {
	case errors.As(err, &pe):
		return errors.New("invalid process: " + strings.TrimPrefix(pe.Error(), "process: ") + " (requests_guide explains each rule)")
	case errors.As(err, &ve):
		parts := make([]string, 0, len(ve.Fields))
		for f, reason := range ve.Fields {
			parts = append(parts, f+": "+reason)
		}
		sort.Strings(parts)
		msg := "validation failed: " + strings.Join(parts, ", ")
		if ve.Fields["key"] == "key_reserved" {
			msg += " (keys starting with a module code, such as \"feed.\", belong to that module; choose another key)"
		}
		if len(ve.Details) > 0 {
			keys := make([]string, 0, len(ve.Details))
			for k := range ve.Details {
				keys = append(keys, k+"="+ve.Details[k])
			}
			sort.Strings(keys)
			msg += " (" + strings.Join(keys, ", ") + ")"
		}
		return errors.New(msg)
	case errors.Is(err, domain.ErrOwned):
		return errors.New("a module writes this item (see its owner): it is read-only except its visibility (data_set_visibility), and it cannot be deleted")
	case errors.Is(err, domain.ErrModuleOff):
		return errors.New("module_off: the module this belongs to is turned off; module_list shows which, and module_enable or an admin in the panel turns it on")
	case errors.Is(err, domain.ErrNotFound):
		return errors.New("not found")
	case errors.Is(err, domain.ErrConflict):
		return errors.New("conflict: the item is in a state that does not allow this (e.g. a published page version cannot be edited, or the draft changed since you read it)")
	case errors.Is(err, domain.ErrRateLimited):
		return errors.New("rate limited")
	case errors.Is(err, errInput):
		return err
	}
	var plain plainError
	if errors.As(err, &plain) {
		return plain
	}
	t.d.Log.Error("mcp tool failed", "err", err)
	return errors.New("internal error")
}

// plainError is a tool error whose text is already written for the model.
type plainError string

func (e plainError) Error() string { return string(e) }

// errInput marks a problem with the tool arguments themselves.
var errInput = errors.New("invalid input")

func inputError(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errInput, fmt.Sprintf(format, a...))
}
