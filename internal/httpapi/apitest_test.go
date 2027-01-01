package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/report"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
	"github.com/igorrius/homelander-bot/internal/updatecheck"
	"github.com/igorrius/homelander-bot/locales"
	"github.com/igorrius/homelander-bot/web"
)

var ctx = context.Background()

type fakeMessenger struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeMessenger) Type() string   { return "telegram" }
func (f *fakeMessenger) BotURL() string { return "https://t.me/test_bot" }
func (f *fakeMessenger) Send(_ context.Context, _ domain.Destination, m domain.OutMessage) (domain.SentMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m.Text)
	return domain.SentMessage{ID: strconv.Itoa(len(f.sent))}, nil
}

func (f *fakeMessenger) Unpin(context.Context, domain.Destination, string) error { return nil }
func (f *fakeMessenger) Edit(context.Context, domain.Destination, string, domain.OutMessage) error {
	return nil
}
func (f *fakeMessenger) LeaveChat(context.Context, string) error { return nil }

func (f *fakeMessenger) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		return ""
	}
	return f.sent[len(f.sent)-1]
}

type apiEnv struct {
	updates *updatecheck.Checker // a release build on github.com/o/r; never checks unless a test calls Check
	t       *testing.T
	db      sqlite.DB
	r       domain.Repos
	api     httpapi.API
	h       http.Handler
	cfg     config.Config
	msgr    *fakeMessenger
	now     time.Time
	house   domain.House
	owner   domain.ResidencyStatus
	ipSeq   int
	// backups is the real backup engine over the test database (not running
	// on schedule); backupDir is its folder.
	backups   *backup.Engine
	backupDir string
	// static is the built web app the server serves; nil: not built.
	static fs.FS
}

func newAPIEnv(t *testing.T) *apiEnv {
	t.Helper()
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	e := &apiEnv{t: t, db: db, r: r, msgr: &fakeMessenger{}, now: time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return e.now }
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	limits := ratelimit.New(clock)
	pub, _ := url.Parse("https://example.com")
	cfg := config.Config{PublicURL: pub, SessionMaxTTL: 168 * time.Hour, DefaultLocale: "uk"}
	locs := []string{"uk", "en"}
	secret := []byte("0123456789abcdef0123456789abcdef")
	defLocale := func(context.Context) string { return "uk" }
	silent := slog.New(slog.NewTextHandler(io.Discard, nil))
	notifier := &domain.Notifier{R: r, Now: clock, I18n: tr, DefaultLocale: defLocale}
	data := &domain.DataService{R: r, Now: clock, Limits: limits, Locales: locs, Secret: secret}
	stock := &domain.StockService{R: r, Now: clock, Data: data}
	modules := &domain.ModuleService{R: r, Now: clock}
	feed := &domain.FeedService{R: r, Now: clock, Modules: modules, Data: data, Notifier: notifier, I18n: tr,
		DefaultLocale: defLocale, PublicURL: "https://example.com"}
	penalties := &domain.PenaltyService{R: r, Now: clock, Modules: modules, Notifier: notifier, I18n: tr, DefaultLocale: defLocale}
	simplePages := &domain.SimplePageService{R: r, Now: clock, Modules: modules, Data: data, Notifier: notifier, I18n: tr,
		Locales: locs, DefaultLocale: defLocale, PublicURL: "https://example.com"}
	penalties.Pages = simplePages
	polls := &domain.PollService{R: r, Now: clock, Modules: modules, Data: data, Notifier: notifier, I18n: tr,
		DefaultLocale: defLocale, PublicURL: "https://example.com", BotURL: func() string { return "https://t.me/test_bot" }}
	property := &domain.PropertyService{R: r, Now: clock, Modules: modules, Store: docstore.New(t.TempDir()), Location: time.UTC,
		Exports: docstore.NewExports(filepath.Join(t.TempDir(), "exports")),
		Limits:  limits, Notifier: notifier, I18n: tr, DefaultLocale: defLocale, PublicURL: "https://example.com",
		Secret: []byte("property-test-secret-0123456789abcdef")}
	catalog := &domain.CatalogService{R: r, Now: clock, Locales: locs, HousesChanged: stock.Refresh, AllLocales: tr.Supported}
	sources, err := domain.LoadLanguageSources(locales.FS, web.Locales(), locs, "en")
	if err != nil {
		t.Fatal(err)
	}
	languages := &domain.LanguageService{R: r, Now: clock, Sources: sources, Builtin: locs, Reference: "en"}
	languages.Changed = func(ctx context.Context) error {
		files, err := languages.BotFiles(ctx)
		if err != nil {
			return err
		}
		return tr.SetPacks(files)
	}
	catalog.LanguageReady = languages.Ready
	projects := &domain.ProjectService{R: r, Now: clock, Modules: modules, Data: data, Catalog: catalog, I18n: tr, DefaultLocale: defLocale,
		Store: docstore.New(t.TempDir()), Notifier: notifier, Feed: feed, BotURL: func() string { return "https://t.me/test_bot" }}
	questionnaires := &domain.QuestionnaireService{R: r, Now: clock, Modules: modules, Region: "UA", Store: docstore.New(t.TempDir()),
		Notifier: notifier, I18n: tr, DefaultLocale: defLocale, PublicURL: "https://home.example"}
	// Most modules start off by default; the API tests want every one on.
	// Vehicles and join requests stay off, as in a new community: their tests turn them on.
	doors := &domain.DoorService{R: r, Now: clock, Modules: modules, I18n: tr, DefaultLocale: func(context.Context) string { return "uk" },
		Notifier: &domain.Notifier{R: r, Now: clock, I18n: tr}, PublicURL: "https://example.com", Secret: []byte("0123456789abcdef0123456789abcdef")}
	files := &domain.FileService{R: r, Now: clock, Store: docstore.New(t.TempDir()), Secret: secret}
	documents := &domain.DocumentLibrary{R: r, Now: clock, Modules: modules, Data: data, Files: files, PublicURL: "https://example.com"}
	vehicles := &domain.VehicleService{R: r, Now: clock, Modules: modules}
	pets := &domain.PetService{R: r, Now: clock, Modules: modules, Files: files, I18n: tr, DefaultLocale: defLocale, PublicURL: "https://example.com", Secret: secret}
	modules.Defs = []domain.ModuleDef{on(feed.Def()), on(simplePages.Def()), on(penalties.Def()), on(polls.Def()), on(property.Def()), on(projects.Def()),
		vehicles.Def(), pets.Def(), doors.Def(), documents.Def(), domain.JoinGuardDef(), domain.GuestPassesDef()}
	data.Modules = modules
	if err := modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	e.backupDir = t.TempDir()
	e.backups = &backup.Engine{DB: db.DB, R: r, Dir: e.backupDir, Now: clock, Log: silent}
	e.updates = updatecheck.New("v0.1.0", "https://github.com/o/r", silent)
	e.api = httpapi.API{
		Updates: e.updates,
		// A Mini App's launch data here is "tg:<telegram id>", maybe followed by "&<more fields>"; anything else is
		// refused.
		MiniApp: func(initData string) (domain.MessengerAccount, error) {
			first, _, _ := strings.Cut(initData, "&")
			id, ok := strings.CutPrefix(first, "tg:")
			if !ok {
				return domain.MessengerAccount{}, errors.New("bad init data")
			}
			return domain.MessengerAccount{Type: "telegram", ExternalID: id}, nil
		},
		Backups: &domain.BackupService{R: r, Now: clock, Runner: e.backups, Dir: e.backupDir,
			Files:      &domain.BackupFiles{N: notifier, Messengers: domain.Messengers{"telegram": e.msgr}},
			Encryption: &domain.DocumentEncryptionService{R: r, Now: clock, Cipher: docstore.New(t.TempDir())}},
		Users: &domain.UserService{R: r, Now: clock, Limits: limits, Region: "UA", PendingCap: 200, Locales: locs,
			Secret: secret, Notifier: notifier, I18n: tr, PublicURL: "https://example.com", DefaultLocale: defLocale},
		Chats:            &domain.ChatService{R: r, Now: clock, Messengers: domain.Messengers{"telegram": e.msgr}, Log: silent, LeaveGrace: 2 * time.Minute, Modules: modules},
		Labels:           &domain.LabelService{R: r, Now: clock},
		Notifier:         notifier,
		Catalog:          catalog,
		Languages:        languages,
		Projects:         projects,
		Vehicles:         vehicles,
		Pets:             pets,
		Doors:            doors,
		Documents:        documents,
		CommunityReports: &domain.CommunityReportService{R: r, Now: clock, Modules: modules, I18n: tr, DefaultLocale: defLocale, Location: time.UTC},
		Stock:            stock,
		Property:         property,
		Data:             data,
		Modules:          modules,
		Feed:             feed,
		SimplePages:      simplePages,
		Penalties:        penalties,
		Polls:            polls,
		Questionnaires:   questionnaires,
		Pages:            &domain.PageService{R: r, Now: clock, Secret: secret},
		Auth: &domain.AuthService{R: r, Now: clock, Limits: limits, Secret: secret,
			Region: "UA", Messenger: e.msgr, I18n: tr, CodeTTL: 5 * time.Minute, MaxAttempts: 5,
			IdleTTL: 12 * time.Hour, MaxTTL: 168 * time.Hour, Deliver: func(f func()) { f() },
			PublicURL: "https://example.com", TokenTTL: time.Hour},
		MCPAuth: &domain.McpAuthService{R: r, Now: clock, Resource: "https://example.com/mcp", Allowed: domain.RedirectPolicy{
			"https://claude.ai/api/mcp/auth_callback", "https://claude.com/api/mcp/auth_callback", "http://localhost:*", "http://127.0.0.1:*"}},
		Limits:    limits,
		Reports:   report.New(tr),
		Messenger: e.msgr,
		Cfg:       cfg,
	}
	e.api.Life = &domain.CommunityLifeService{R: r, Now: clock, Modules: modules, Reports: e.api.CommunityReports, Vehicles: vehicles, Location: time.UTC}
	e.api.Roles = &domain.RoleService{R: r, Now: clock, DefaultLocale: defLocale}
	e.api.SiteSettings = &domain.SiteSettingsService{R: r, Now: clock, Pages: e.api.Pages, Data: e.api.Data}
	e.api.Pages.OnPublished = e.api.SiteSettings.Refresh
	e.api.Proposals = &domain.ProposalService{R: r, Now: clock, Kinds: domain.MergeKinds(domain.DataProposalKinds(data, tr), domain.StockProposalKinds(stock, tr), domain.ModuleProposalKinds(modules, tr), domain.DocumentProposalKinds(documents, tr)), Notifier: notifier,
		I18n: tr, DefaultLocale: defLocale, PublicURL: "https://example.com"}
	e.api.ReportCards = &domain.ReportCards{R: r, Now: clock, I18n: tr, Notifier: notifier, Draw: e.api.Reports, Polls: polls, Projects: projects,
		Community: e.api.CommunityReports, Messengers: domain.Messengers{"telegram": e.msgr}, DefaultLocale: defLocale,
		BotURL: func() string { return "https://t.me/test_bot" }}
	e.api.Invites = &domain.InviteService{R: r, Now: clock, I18n: tr, Notifier: notifier, DefaultLocale: defLocale,
		BotURL: func() string { return "https://t.me/test_bot" }}
	e.api.Invitations = &domain.InvitationService{R: r, Now: clock, Secret: secret, Region: "UA", Limits: limits, Notifier: notifier,
		Messengers: domain.Messengers{"telegram": e.msgr}, I18n: tr, PublicURL: "https://example.com", DefaultLocale: defLocale, Log: silent}
	e.api.Guests = &domain.GuestPassService{R: r, Now: clock, Secret: secret, Region: "UA", Limits: limits, Notifier: notifier,
		Messengers: domain.Messengers{"telegram": e.msgr}, I18n: tr, DefaultLocale: defLocale,
		BotURL: func() string { return "https://t.me/test_bot" }, Log: silent}
	e.api.Auth.Guests = e.api.Guests
	e.cfg = cfg
	e.rebuild()
	sts, _ := r.Statuses.List(ctx, false)
	e.owner = sts[0]
	if err := stock.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	e.house = e.mkHouse("1", 1, 10)
	return e
}

// rebuild makes the server again from e.api (after a test swapped a part).
func (e *apiEnv) rebuild() {
	s := httpapi.New(e.cfg, httpapi.Deps{DB: e.db.DB, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Static: e.static})
	s.WithSession(e.api.Auth)
	httpapi.RegisterPublic(s, e.api)
	httpapi.RegisterAdmin(s, e.api)
	httpapi.RegisterOAuth(s, e.api)
	httpapi.RegisterCabinet(s, e.api)
	s.MountPrefix("/site/", httpapi.SiteHandler(e.api))
	e.h = s.Handler()
}

// mkHouse adds a house with apartments from..to.
func (e *apiEnv) mkHouse(name string, from, to int) domain.House {
	e.t.Helper()
	h := domain.House{Name: name}
	if err := e.r.Houses.Create(ctx, &h); err != nil {
		e.t.Fatal(err)
	}
	for n := from; n <= to; n++ {
		p := domain.Premise{HouseID: h.ID, Number: strconv.Itoa(n), Type: domain.PremiseApartment,
			SortKey: domain.PremiseSortKey(strconv.Itoa(n)), Origin: domain.OriginMigrated}
		if err := e.r.Premises.Create(ctx, &p); err != nil {
			e.t.Fatal(err)
		}
	}
	if err := e.api.Stock.Refresh(ctx); err != nil {
		e.t.Fatal(err)
	}
	return h
}

// mkPremise adds one premise to house h.
func (e *apiEnv) mkPremise(h domain.House, number string, typ domain.PremiseType) int64 {
	e.t.Helper()
	p := domain.Premise{HouseID: h.ID, Number: number, Type: typ, SortKey: domain.PremiseSortKey(number), Origin: domain.OriginMigrated}
	if err := e.r.Premises.Create(ctx, &p); err != nil {
		e.t.Fatal(err)
	}
	if err := e.api.Stock.Refresh(ctx); err != nil {
		e.t.Fatal(err)
	}
	return p.ID
}

// apt is the id of premise n of house h.
func (e *apiEnv) apt(h domain.House, n int) int64 {
	e.t.Helper()
	ps, _, err := e.r.Premises.List(ctx, domain.PremiseFilter{HouseID: &h.ID, Query: strconv.Itoa(n), Limit: 1})
	if err != nil || len(ps) == 0 || ps[0].Number != strconv.Itoa(n) {
		e.t.Fatalf("no premise %d in %s: %v", n, h.Name, err)
	}
	return ps[0].ID
}

type resp struct {
	*httptest.ResponseRecorder
	t *testing.T
}

func (r resp) json() map[string]any {
	r.t.Helper()
	var v map[string]any
	if err := json.Unmarshal(r.Body.Bytes(), &v); err != nil {
		r.t.Fatalf("body %q: %v", r.Body.String(), err)
	}
	return v
}

func (r resp) errCode() string {
	e, _ := r.json()["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

// do sends a request; token is a session token or "", ip the client address.
func (e *apiEnv) do(method, path string, body any, token, ip string) resp {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, _ := json.Marshal(b)
		rd = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("X-Requested-With", "homelander")
	if rd != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: token})
	}
	if ip == "" {
		e.ipSeq++
		ip = "10.9." + string(rune('0'+e.ipSeq/10)) + "." + string(rune('0'+e.ipSeq%10))
	}
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{rec, e.t}
}

func (e *apiEnv) mkUser(phone string, mod ...func(*domain.User)) domain.User {
	e.t.Helper()
	u := domain.User{Phone: phone, FirstName: "F", LastName: "L", Status: domain.StatusActive, Source: domain.SourceAdmin}
	for _, m := range mod {
		m(&u)
	}
	if err := e.r.Users.Create(ctx, &u); err != nil {
		e.t.Fatal(err)
	}
	return u
}

// withResidency gives u a residency (the owner status) in premise and returns u loaded again: a resident is an
// active person with a residency, which the load computes.
func (e *apiEnv) withResidency(u domain.User, premise int64) domain.User {
	e.t.Helper()
	if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: premise, StatusID: e.owner.ID}); err != nil {
		e.t.Fatal(err)
	}
	got, err := e.r.Users.Get(ctx, u.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

// mkResident stores a user (as mkUser) who lives in premise.
func (e *apiEnv) mkResident(phone string, premise int64, mod ...func(*domain.User)) domain.User {
	e.t.Helper()
	return e.withResidency(e.mkUser(phone, mod...), premise)
}

var codeRe = regexp.MustCompile(`\b\d{6}\b`)

// login links a Telegram channel to u and returns a session token from the real login flow.
func (e *apiEnv) login(u domain.User) string {
	e.t.Helper()
	ch := domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: u.Phone, ChatID: "1"}
	_ = e.r.Channels.Create(ctx, &ch)
	if r := e.do("POST", "/api/v1/auth/code", map[string]string{"phone": u.Phone}, "", ""); r.Code != 202 {
		e.t.Fatalf("auth/code %d %s", r.Code, r.Body)
	}
	code := codeRe.FindString(e.msgr.last())
	r := e.do("POST", "/api/v1/auth/verify", map[string]string{"phone": u.Phone, "code": code}, "", "")
	if r.Code != 200 {
		e.t.Fatalf("verify %d %s", r.Code, r.Body)
	}
	for _, c := range r.Result().Cookies() {
		if c.Name == httpapi.SessionCookie {
			return c.Value
		}
	}
	e.t.Fatal("no session cookie")
	return ""
}

// admin makes the stored user an Administrator.
func admin(u *domain.User) { u.Roles = append(u.Roles, domain.RoleRef{Key: domain.RoleKeyAdmin}) }

func jsonUnmarshal(b []byte, v any) error { return json.Unmarshal(b, v) }

// on returns d turned on by default.
func on(d domain.ModuleDef) domain.ModuleDef {
	d.DefaultEnabled = true
	return d
}
