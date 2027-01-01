package mcpserver_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/mcpserver"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
	"github.com/igorrius/homelander-bot/locales"
	"github.com/igorrius/homelander-bot/web"
)

var ctx = context.Background()

var (
	engineOnce sync.Once
	sharedEng  *modrt.Engine
	engineErr  error
)

// engine is one module engine for every test: it compiles QuickJS once, on
// the first module loaded.
func engine(t *testing.T) *modrt.Engine {
	t.Helper()
	engineOnce.Do(func() { sharedEng, engineErr = modrt.New() })
	if engineErr != nil {
		t.Fatal(engineErr)
	}
	return sharedEng
}

const (
	cb       = "https://claude.ai/api/mcp/auth_callback"
	verifier = "a-verifier-that-is-long-enough-for-pkce-0123456789"
	pubURL   = "https://example.com"
)

// clock follows real time (the SDK checks token expiry against time.Now) and
// can be moved forward.
type clock struct {
	mu  sync.Mutex
	off time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().UTC().Add(c.off)
}

type env struct {
	t      *testing.T
	r      domain.Repos
	db     sqlite.DB
	deps   mcpserver.Deps
	users  *domain.UserService
	srv    *httptest.Server
	admin  domain.User
	grant  domain.MCPGrant
	access string
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func newEnv(t *testing.T) *env { t.Helper(); return newEnvWith(t, nil) }

// newEnvWith is newEnv with more dependencies: setup runs before the server starts.
func newEnvWith(t *testing.T, setup func(*env)) *env {
	t.Helper()
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	c := &clock{}
	limits := ratelimit.New(c.Now)
	auth := &domain.McpAuthService{R: r, Now: c.Now, Allowed: domain.RedirectPolicy{cb}, Resource: pubURL + "/mcp"}
	e := &env{t: t, r: r, db: db}
	e.users = &domain.UserService{R: r, Now: c.Now, Limits: limits, Region: "UA"}
	e.deps = mcpserver.Deps{
		Auth:      auth,
		Data:      &domain.DataService{R: r, Now: c.Now, Limits: limits, Locales: []string{"uk", "en"}},
		Pages:     &domain.PageService{R: r, Now: c.Now, Secret: []byte("0123456789abcdef0123456789abcdef")},
		Catalog:   &domain.CatalogService{R: r, Now: c.Now, Locales: []string{"uk", "en"}},
		Limits:    limits,
		PublicURL: pubURL,
		Now:       c.Now,
	}
	// Without Data the stock keeps no public counts item, so the data catalog stays as the tests expect.
	e.deps.Stock = &domain.StockService{R: r, Now: c.Now}
	modules := &domain.ModuleService{R: r, Now: c.Now}
	e.deps.Modules = modules
	e.deps.Proposals = &domain.ProposalService{R: r, Now: c.Now, PublicURL: pubURL,
		Kinds: domain.MergeKinds(domain.DataProposalKinds(e.deps.Data, nil), domain.StockProposalKinds(e.deps.Stock, nil),
			domain.ModuleProposalKinds(modules, nil))}
	e.deps.Audit = r.Audit
	e.deps.Fields = &domain.FieldService{R: r, Now: c.Now, Region: "UA"}
	e.deps.Labels = &domain.LabelService{R: r, Now: c.Now}
	e.deps.Chats = &domain.ChatService{R: r, Now: c.Now}
	e.deps.Proposals.Kinds = domain.MergeKinds(e.deps.Proposals.Kinds, domain.ChatProposalKinds(e.deps.Chats, e.deps.Labels, nil))
	e.deps.Runtime = &domain.ModuleRuntime{R: r, Now: c.Now, Engine: engine(t), Data: e.deps.Data, Modules: modules,
		Log: slog.New(slog.DiscardHandler)}
	e.deps.Proposals.Kinds = domain.MergeKinds(e.deps.Proposals.Kinds, domain.InstalledModuleProposalKinds(e.deps.Runtime, nil))
	e.deps.SiteSettings = &domain.SiteSettingsService{R: r, Now: c.Now, Pages: e.deps.Pages, Data: e.deps.Data}
	e.deps.Pages.OnPublished = e.deps.SiteSettings.Refresh
	e.deps.SimplePages = &domain.SimplePageService{R: r, Now: c.Now, Modules: modules, Data: e.deps.Data, Locales: []string{"uk", "en"},
		DefaultLocale: func(context.Context) string { return "uk" }, PublicURL: pubURL}
	modules.Defs = []domain.ModuleDef{e.deps.SimplePages.Def()}
	// The feed module is not in Defs (off); TestMCPFeedDrafts turns it on.
	e.deps.Feed = &domain.FeedService{R: r, Now: c.Now, Modules: modules, Data: e.deps.Data,
		DefaultLocale: func(context.Context) string { return "uk" }, PublicURL: pubURL}
	// The polls module (questionnaires are one of its types) is not in Defs (off); TestMCPQuestionnaires turns it on.
	e.deps.Questionnaires = &domain.QuestionnaireService{R: r, Now: c.Now, Modules: modules, Region: "UA"}
	e.deps.Proposals.Kinds = domain.MergeKinds(e.deps.Proposals.Kinds, domain.QuestionnaireProposalKinds(e.deps.Questionnaires, nil))
	// The vehicles module is not in Defs (off); TestMCPVehicles turns it on.
	e.deps.Vehicles = &domain.VehicleService{R: r, Now: c.Now, Modules: modules}
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	// The pets module is not in Defs (off); TestMCPPets turns it on.
	e.deps.Pets = &domain.PetService{R: r, Now: c.Now, Modules: modules, I18n: tr}
	// The doorbell module is not in Defs (off); TestMCPDoorbell turns it on.
	e.deps.Doors = &domain.DoorService{R: r, Now: c.Now, Modules: modules, I18n: tr, PublicURL: pubURL,
		DefaultLocale: func(context.Context) string { return "uk" }}
	// The documents module is not in Defs (off); TestMCPDocuments turns it on.
	e.deps.Documents = &domain.DocumentLibrary{R: r, Now: c.Now, Modules: modules, Data: e.deps.Data, PublicURL: pubURL,
		Files: &domain.FileService{R: r, Now: c.Now, Store: docstore.New(t.TempDir()), Secret: []byte("files-test-secret-0123456789abcdef")}}
	e.deps.Life = &domain.CommunityLifeService{R: r, Now: c.Now, Modules: modules, Vehicles: e.deps.Vehicles, Location: time.UTC,
		Reports: &domain.CommunityReportService{R: r, Now: c.Now, Modules: modules, I18n: tr, Location: time.UTC}}
	// The requests module is not in Defs (off); TestMCPRequests turns it on.
	e.deps.Requests = &domain.RequestService{R: r, Now: c.Now, Modules: modules, Region: "UA"}
	e.deps.Roles = &domain.RoleService{R: r, Now: c.Now, Region: "UA", Secret: []byte("0123456789abcdef0123456789abcdef")}
	texts, err := domain.LoadPermissionTexts(web.Locales(), "en")
	if err != nil {
		t.Fatal(err)
	}
	e.deps.PermissionTexts = texts
	e.deps.Guests = &domain.GuestPassService{R: r, Now: c.Now, Region: "UA", Secret: []byte("0123456789abcdef0123456789abcdef")}
	e.users.Secret = []byte("0123456789abcdef0123456789abcdef")
	e.deps.Users = e.users
	e.deps.Proposals.Kinds = domain.MergeKinds(e.deps.Proposals.Kinds, domain.RoleProposalKinds(e.deps.Roles, nil),
		domain.RequestProposalKinds(e.deps.Requests, nil), domain.PersonProposalKinds(e.users, nil),
		domain.GuestPassProposalKinds(e.deps.Guests, nil), domain.QRPointProposalKinds(e.deps.Doors, nil), domain.DocumentProposalKinds(e.deps.Documents, nil))
	if setup != nil {
		setup(e)
	}
	e.srv = httptest.NewServer(mcpserver.New(e.deps))
	t.Cleanup(e.srv.Close)
	e.admin = e.mkUser("+380500000099", func(u *domain.User) { u.Roles, u.IsMCP = adminRole(), true })
	e.mkUser("+380500000098", func(u *domain.User) { u.Roles = adminRole() })
	e.access = e.token(e.admin)
	gs, _ := auth.Grants(ctx, e.admin.ID)
	e.grant = gs[0]
	return e
}

// applyProposal applies proposal id as the admin, on the preview stored now.
func (e *env) applyProposal(id int64) {
	e.t.Helper()
	p, err := e.deps.Proposals.Get(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.deps.Proposals.Apply(ctx, id, domain.PreviewHash(p.Preview), domain.Actor{UserID: &e.admin.ID}); err != nil {
		e.t.Fatal(err)
	}
}

// adminRole is the Administrator role, for a user made by mkUser.
func adminRole() []domain.RoleRef { return []domain.RoleRef{{Key: domain.RoleKeyAdmin}} }

func (e *env) mkUser(phone string, mod func(*domain.User)) domain.User {
	e.t.Helper()
	u := domain.User{Phone: phone, FirstName: "F", LastName: "L", Status: domain.StatusActive, Source: domain.SourceAdmin}
	mod(&u)
	if err := e.r.Users.Create(ctx, &u); err != nil {
		e.t.Fatal(err)
	}
	return u
}

func (e *env) token(u domain.User) string {
	e.t.Helper()
	c, err := e.deps.Auth.Register(ctx, "Claude", []string{cb})
	if err != nil {
		e.t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(verifier))
	code, err := e.deps.Auth.Approve(ctx, u, domain.MCPAuthRequest{ClientID: c.ID, RedirectURI: cb,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]), Method: "S256"}, domain.Actor{UserID: &u.ID})
	if err != nil {
		e.t.Fatal(err)
	}
	tk, err := e.deps.Auth.Exchange(ctx, code, c.ID, cb, verifier)
	if err != nil {
		e.t.Fatal(err)
	}
	return tk.Access
}

func (e *env) session(token string) *mcp.ClientSession {
	e.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	s, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: e.srv.URL, HTTPClient: &http.Client{Transport: bearer{token}}}, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = s.Close() })
	return s
}

// call runs a tool and returns its result; a protocol failure fails the test.
func call(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// ok runs a tool that must succeed and decodes its structured output.
func ok(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) map[string]any {
	t.Helper()
	res := call(t, s, name, args)
	if res.IsError {
		t.Fatalf("%s failed: %s", name, text(res))
	}
	var out map[string]any
	raw, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("%s output %s: %v", name, raw, err)
	}
	return out
}

func post(url, token string) *http.Response {
	req, _ := http.NewRequest("POST", url, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	_ = res.Body.Close()
	return res
}

func TestMCPRequiresToken(t *testing.T) {
	e := newEnv(t)
	res := post(e.srv.URL, "")
	if res.StatusCode != 401 || !strings.Contains(res.Header.Get("WWW-Authenticate"), `resource_metadata="https://example.com/.well-known/oauth-protected-resource/mcp"`) {
		t.Errorf("no token = %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
	if res := post(e.srv.URL, "garbage"); res.StatusCode != 401 {
		t.Errorf("bad token = %d", res.StatusCode)
	}
	if res := post(e.srv.URL, e.access); res.StatusCode != 200 {
		t.Errorf("good token = %d", res.StatusCode)
	}
}

func TestMCPToolsList(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	res, err := s.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
		if tl.Description == "" {
			t.Errorf("%s has no description", tl.Name)
		}
	}
	for _, want := range []string{"data_catalog", "data_get", "data_set_value", "data_create_table", "data_update_table_columns",
		"data_rows_upsert", "data_rows_delete", "data_set_visibility", "data_delete", "asset_upload"} {
		if !slices.Contains(names, want) {
			t.Errorf("tools/list lacks %s (has %v)", want, names)
		}
	}
	if slices.Contains(names, "data_set_public") {
		t.Error("data_set_public is still listed")
	}
	if init := s.InitializeResult(); init == nil || !strings.Contains(init.Instructions, "page_guide") {
		t.Errorf("instructions = %+v", init)
	}
}

func TestMCPSetValue(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	out := ok(t, s, "data_set_value", map[string]any{"key": "house.address", "value_type": "text", "value": "1 Example Street",
		"description": "Postal address", "visibility": "public"})
	if out["key"] != "house.address" || out["value"] != "1 Example Street" || out["visibility"] != "public" {
		t.Errorf("created = %v", out)
	}
	var details string
	if err := e.db.QueryRow(`SELECT details FROM audit_log WHERE action = 'data.created'`).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(details, `"via":"mcp"`) || !strings.Contains(details, `"client":"Claude"`) {
		t.Errorf("audit details = %s", details)
	}
	out = ok(t, s, "data_set_value", map[string]any{"key": "house.address", "value": "2 Example Street"})
	if out["value"] != "2 Example Street" || out["value_type"] != "text" || out["description"] != "Postal address" {
		t.Errorf("patched = %v", out)
	}
	res := call(t, s, "data_set_value", map[string]any{"key": "Bad Key", "value_type": "text", "value": "x"})
	if !res.IsError || !strings.Contains(text(res), "key: invalid") {
		t.Errorf("bad key = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "data_set_value", map[string]any{"key": "new.one", "value": "x"})
	if !res.IsError || !strings.Contains(text(res), "value_type") {
		t.Errorf("missing type = %v %q", res.IsError, text(res))
	}
	if out := ok(t, s, "data_set_value", map[string]any{"key": "plain", "value_type": "text", "value": "x"}); out["visibility"] != "admins" {
		t.Errorf("default visibility = %v", out["visibility"])
	}
	res = call(t, s, "data_get", map[string]any{"key": "nope"})
	if !res.IsError || !strings.Contains(text(res), "not found") {
		t.Errorf("missing key = %v %q", res.IsError, text(res))
	}
}

func TestMCPTables(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	ok(t, s, "data_create_table", map[string]any{"key": "contacts", "description": "Phones", "columns": []map[string]any{
		{"name": "name", "label": "Name", "type": "text"}, {"name": "phone", "label": "Phone", "type": "phone"}}})
	out := ok(t, s, "data_rows_upsert", map[string]any{"key": "contacts", "rows": []map[string]any{
		{"cells": map[string]any{"name": "Office", "phone": "+380500000001"}},
		{"cells": map[string]any{"name": "Guard", "phone": "+380500000002"}}}})
	rows, _ := out["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %v", out)
	}
	first := rows[0].(map[string]any)
	got := ok(t, s, "data_get", map[string]any{"key": "contacts", "limit": 1})
	if got["total"] != float64(2) || len(got["rows"].([]any)) != 1 || got["item"].(map[string]any)["kind"] != "table" {
		t.Errorf("data_get = %v", got)
	}
	ok(t, s, "data_rows_delete", map[string]any{"key": "contacts", "ids": []any{first["id"]}})
	ok(t, s, "data_update_table_columns", map[string]any{"key": "contacts", "columns": []map[string]any{
		{"name": "name", "label": "Name", "type": "text"}}})
	// Widening is a proposal: nothing changes until an admin applies it.
	out = ok(t, s, "data_set_visibility", map[string]any{"key": "contacts", "visibility": "residents", "note": "for the site"})
	prop, _ := out["proposal"].(map[string]any)
	if out["visibility"] != "admins" || prop["status"] != "pending" || !strings.HasPrefix(prop["admin_url"].(string), pubURL+"/admin/proposals/") {
		t.Fatalf("set visibility = %v", out)
	}
	e.applyProposal(int64(prop["id"].(float64)))
	res := call(t, s, "data_set_visibility", map[string]any{"key": "contacts", "visibility": "everyone"})
	if !res.IsError || !strings.Contains(text(res), "visibility: invalid") {
		t.Errorf("bad visibility = %v %q", res.IsError, text(res))
	}
	cat := ok(t, s, "data_catalog", nil)
	items, _ := cat["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("catalog = %v", cat)
	}
	it := items[0].(map[string]any)
	if it["key"] != "contacts" || it["row_count"] != float64(1) || it["visibility"] != "residents" || len(it["columns"].([]any)) != 1 {
		t.Errorf("catalog item = %v", it)
	}
	del := ok(t, s, "data_delete", map[string]any{"key": "contacts"})["proposal"].(map[string]any)
	if cat := ok(t, s, "data_catalog", nil); len(cat["items"].([]any)) != 1 {
		t.Errorf("a proposed delete deleted: %v", cat)
	}
	e.applyProposal(int64(del["id"].(float64)))
	if got := ok(t, s, "proposal_get", map[string]any{"id": del["id"]}); got["status"] != "applied" || got["result"] == nil {
		t.Errorf("proposal_get = %v", got)
	}
	if cat := ok(t, s, "data_catalog", nil); len(cat["items"].([]any)) != 0 {
		t.Errorf("after delete = %v", cat)
	}
	res = call(t, s, "data_get", map[string]any{"key": "contacts", "limit": 500})
	if !res.IsError {
		t.Errorf("limit 500 accepted")
	}
}

func TestMCPAssetUpload(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")
	out := ok(t, s, "asset_upload", map[string]any{"filename": "a.png", "base64": base64.StdEncoding.EncodeToString(png)})
	id, _ := out["id"].(float64)
	if id == 0 || out["url"] != "/api/v1/assets/"+strconv.Itoa(int(id)) {
		t.Errorf("upload = %v", out)
	}
	res := call(t, s, "asset_upload", map[string]any{"filename": "a.png", "base64": "!!!"})
	if !res.IsError {
		t.Error("bad base64 accepted")
	}
}

func TestMCPCutOff(t *testing.T) {
	e := newEnv(t)
	other, _ := e.r.Users.GetByPhone(ctx, "+380500000098")
	if _, err := e.users.Update(ctx, e.admin.ID, domain.UserPatch{IsMCP: ptr(false)}, domain.Actor{UserID: &other.ID}); err != nil {
		t.Fatal(err)
	}
	if res := post(e.srv.URL, e.access); res.StatusCode != 401 {
		t.Errorf("MCP revoked after issue = %d", res.StatusCode)
	}
}

func TestMCPRateLimit(t *testing.T) {
	e := newEnv(t)
	key := "mcp:" + strconv.FormatInt(e.grant.ID, 10)
	for range 300 {
		e.deps.Limits.Allow(key, 300, time.Minute)
	}
	if res := post(e.srv.URL, e.access); res.StatusCode != 429 {
		t.Errorf("301st request = %d", res.StatusCode)
	}
}

func ptr[T any](v T) *T { return &v }

func TestMCPPageToolsList(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	res, err := s.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range res.Tools {
		names = append(names, tl.Name)
		// questionnaire_publish only proposes: an admin publishes.
		if (strings.Contains(tl.Name, "publish") && tl.Name != "questionnaire_publish") || strings.Contains(tl.Name, "delete_page") || tl.Name == "page_delete" {
			t.Errorf("tool %s lets the agent publish or delete pages", tl.Name)
		}
	}
	for _, want := range []string{"page_guide", "page_list_versions", "page_get_version", "page_create_draft", "page_update_draft", "page_copy_to_draft"} {
		if !slices.Contains(names, want) {
			t.Errorf("tools/list lacks %s", want)
		}
	}
}

func TestMCPPageGuide(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	g := text(call(t, s, "page_guide", nil))
	for _, want := range []string{"/api/v1/public/data", "homelander:height", "homelander:lang", "index.html", `target="_top"`, "connect-src 'self'",
		"homelander:ready", "homelander:data", "signedIn", "residents", "data_set_visibility",
		`"layout": "full"`, "<homelander-account></homelander-account>", "missing_account_widget", "--homelander-account-accent"} {
		if !strings.Contains(g, want) {
			t.Errorf("guide lacks %q", want)
		}
	}
	rs, err := s.ListResources(ctx, nil)
	// The page guide, the simple page guide, the stock guide, the module guide, the questionnaire guide and the sign guide.
	if err != nil || len(rs.Resources) != 6 || !slices.ContainsFunc(rs.Resources, func(r *mcp.Resource) bool {
		return r.URI == "homelander://guide/page" && r.MIMEType == "text/markdown"
	}) {
		t.Fatalf("resources = %+v, %v", rs, err)
	}
	rr, err := s.ReadResource(ctx, &mcp.ReadResourceParams{URI: "homelander://guide/page"})
	if err != nil || len(rr.Contents) != 1 || rr.Contents[0].Text != g {
		t.Errorf("resource text differs from page_guide: %v", err)
	}
}

// credit is the "Powered by homelander-bot" link every page an agent writes must carry.
const credit = `<a href="https://github.com/igorrius/homelander-bot" target="_blank" rel="noopener">Powered by homelander-bot</a>`

const hello = "<h1>Hello</h1>" + credit

func TestMCPPageDrafts(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n"))
	out := ok(t, s, "page_create_draft", map[string]any{"note": "first try", "files": []map[string]any{
		{"path": "index.html", "text": hello}, {"path": "img/a.png", "base64": png}}})
	id := int64(out["id"].(float64))
	url, _ := out["admin_url"].(string)
	if url != pubURL+"/admin/pages/"+strconv.FormatInt(id, 10) || strings.Contains(url, "/site/preview/") {
		t.Errorf("admin_url = %q", url)
	}
	v, err := e.deps.Pages.Get(ctx, id)
	if err != nil || v.Status != domain.PageDraft || v.CreatedVia != "Claude" || len(v.Files) != 2 {
		t.Fatalf("version = %+v, %v", v, err)
	}

	res := call(t, s, "page_create_draft", map[string]any{"files": []map[string]any{{"path": "a.css", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "files: index_required") {
		t.Errorf("missing index = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "page_create_draft", map[string]any{"files": []map[string]any{{"path": "index.html", "text": "x", "base64": png}}})
	if !res.IsError || !strings.Contains(text(res), "exactly one of text or base64") {
		t.Errorf("both text and base64 = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "page_create_draft", map[string]any{"files": []map[string]any{{"path": "index.html", "text": "x"}, {"path": "../x.css", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "files: invalid") || !strings.Contains(text(res), "path=../x.css") {
		t.Errorf("bad path = %v %q", res.IsError, text(res))
	}

	seen := out["updated_at"]
	if at, _ := seen.(string); at == "" {
		t.Fatalf("create gives no updated_at: %v", out)
	}
	out = ok(t, s, "page_update_draft", map[string]any{"id": id, "updated_at": seen, "put": []map[string]any{{"path": "style.css", "text": "h1{}"}}, "delete": []string{"img/a.png"}})
	if out["admin_url"] != url || out["updated_at"] == seen {
		t.Errorf("update = %v", out)
	}
	// A writer that read the draft before that change, or passes no time, gets a conflict.
	res = call(t, s, "page_update_draft", map[string]any{"id": id, "updated_at": seen, "put": []map[string]any{{"path": "index.html", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "conflict") {
		t.Errorf("stale update = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "page_update_draft", map[string]any{"id": id, "updated_at": "yesterday", "put": []map[string]any{{"path": "index.html", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "updated_at must be") {
		t.Errorf("bad updated_at = %v %q", res.IsError, text(res))
	}
	got := ok(t, s, "page_get_version", map[string]any{"id": id})
	if got["updated_at"] != out["updated_at"] {
		t.Errorf("page_get_version updated_at = %v, want %v", got["updated_at"], out["updated_at"])
	}
	files, _ := got["files"].([]any)
	byPath := map[string]map[string]any{}
	for _, f := range files {
		m := f.(map[string]any)
		byPath[m["path"].(string)] = m
	}
	if len(files) != 2 || byPath["index.html"]["text"] != hello || byPath["style.css"]["text"] != "h1{}" || got["created_via"] != "Claude" {
		t.Errorf("page_get_version = %v", got)
	}

	list := ok(t, s, "page_list_versions", nil)
	if vs, _ := list["versions"].([]any); len(vs) != 1 || vs[0].(map[string]any)["status"] != "draft" || vs[0].(map[string]any)["updated_at"] != out["updated_at"] {
		t.Errorf("page_list_versions = %v", list)
	}

	adm := e.admin.ID
	if err := e.deps.Pages.Publish(ctx, id, domain.Actor{UserID: &adm}); err != nil {
		t.Fatal(err)
	}
	res = call(t, s, "page_update_draft", map[string]any{"id": id, "updated_at": ok(t, s, "page_get_version", map[string]any{"id": id})["updated_at"], "put": []map[string]any{{"path": "index.html", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "conflict") {
		t.Errorf("update published = %v %q", res.IsError, text(res))
	}
	cp := ok(t, s, "page_copy_to_draft", map[string]any{"id": id})
	cid := int64(cp["id"].(float64))
	if c, _ := e.deps.Pages.Get(ctx, cid); c.Status != domain.PageDraft || cid == id || c.CreatedVia != "Claude" {
		t.Errorf("copy = %+v", c)
	}
	many := make([]string, 201)
	for i := range many {
		many[i] = "f" + strconv.Itoa(i) + ".css"
	}
	res = call(t, s, "page_update_draft", map[string]any{"id": cid, "updated_at": cp["updated_at"], "delete": many})
	if !res.IsError || !strings.Contains(text(res), "files: too_many") {
		t.Errorf("201 deletes = %v %q", res.IsError, text(res))
	}
}

func TestMCPSeveralPages(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.access)
	out := ok(t, s, "page_create_draft", map[string]any{"files": []map[string]any{
		{"path": "index.html", "text": `<a href="/contacts" target="_top">Contacts</a>` + credit}, {"path": "contacts.html", "text": "<h1>Contacts</h1>" + credit}}})
	want := "[map[name:index path:/] map[name:contacts path:/contacts]]"
	if got := fmt.Sprint(out["pages"]); got != want {
		t.Errorf("create pages = %s", got)
	}
	id := out["id"]
	if got := fmt.Sprint(ok(t, s, "page_get_version", map[string]any{"id": id})["pages"]); got != want {
		t.Errorf("get pages = %s", got)
	}
	list := ok(t, s, "page_list_versions", nil)["versions"].([]any)
	if got := fmt.Sprint(list[0].(map[string]any)["pages"]); got != want {
		t.Errorf("list pages = %s", got)
	}
	upd := ok(t, s, "page_update_draft", map[string]any{"id": id, "updated_at": out["updated_at"], "put": []map[string]any{{"path": "rules.html", "text": "r" + credit}}})
	if got := fmt.Sprint(upd["pages"]); !strings.Contains(got, "path:/rules") {
		t.Errorf("update pages = %s", got)
	}
	res := call(t, s, "page_create_draft", map[string]any{"files": []map[string]any{{"path": "index.html", "text": "x"}, {"path": "admin.html", "text": "x"}}})
	if !res.IsError || !strings.Contains(text(res), "reserved_page_name") || !strings.Contains(text(res), "admin.html") {
		t.Errorf("reserved = %v %q", res.IsError, text(res))
	}
	res = call(t, s, "page_update_draft", map[string]any{"id": id, "updated_at": upd["updated_at"], "put": []map[string]any{{"path": "faq.html", "text": "<h1>FAQ</h1>"}}})
	if !res.IsError || !strings.Contains(text(res), "files: missing_credit (path=faq.html)") {
		t.Errorf("no credit = %v %q", res.IsError, text(res))
	}
	g := text(call(t, s, "page_guide", nil))
	for _, w := range []string{"Powered by homelander-bot", `href="https://github.com/igorrius/homelander-bot"`, "missing_credit", "Several pages", "contacts.html", "reserved", "homelander:navigate", "page_copy_to_draft", "`url`", "`phone`"} {
		if !strings.Contains(g, w) {
			t.Errorf("guide lacks %q", w)
		}
	}
}

func TestMCPModuleOwnedItem(t *testing.T) {
	e := newEnv(t)
	e.deps.Data.Modules = &domain.ModuleService{R: e.r, Now: e.deps.Now, Defs: []domain.ModuleDef{{Code: "feed", DefaultEnabled: true}}}
	cols := []domain.DataColumn{{Name: "text", Label: "Text", Type: domain.DataText}}
	if _, err := e.deps.Data.EnsureOwnedTable(ctx, "module:feed", "feed.posts", "Posts", cols, domain.VisResidents); err != nil {
		t.Fatal(err)
	}
	s := e.session(e.access)
	out := ok(t, s, "data_get", map[string]any{"key": "feed.posts"})
	if it := out["item"].(map[string]any); it["owner"] != "module:feed" || it["visibility"] != "residents" {
		t.Errorf("item = %v", it)
	}
	for name, args := range map[string]map[string]any{
		"data_rows_upsert":          {"key": "feed.posts", "rows": []any{map[string]any{"cells": map[string]any{"text": "x"}}}},
		"data_update_table_columns": {"key": "feed.posts", "columns": []any{}},
		"data_delete":               {"key": "feed.posts"},
	} {
		res := call(t, s, name, args)
		if !res.IsError || !strings.Contains(text(res), "read-only except its visibility") {
			t.Errorf("%s = %v %q", name, res.IsError, text(res))
		}
	}
	if out := ok(t, s, "data_set_visibility", map[string]any{"key": "feed.posts", "visibility": "admins"}); out["visibility"] != "admins" {
		t.Errorf("visibility = %v", out)
	}
	res := call(t, s, "data_set_value", map[string]any{"key": "feed.mine", "value_type": "text", "value": "x"})
	if !res.IsError || !strings.Contains(text(res), "key: key_reserved") || !strings.Contains(text(res), "belong to that module") {
		t.Errorf("reserved = %v %q", res.IsError, text(res))
	}
}

// on returns d turned on by default: most built-in modules start off, and a test of a module wants it on.
func on(d domain.ModuleDef) domain.ModuleDef {
	d.DefaultEnabled = true
	return d
}
