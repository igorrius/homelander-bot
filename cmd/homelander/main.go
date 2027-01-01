// Command homelander runs the Homelander service: HTTP API, web app and bot in one process.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // TZ works in a scratch image too: poll dates are shown in it

	"github.com/PaulSonOfLars/gotgbot/v2"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/buildinfo"
	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/kep"
	"github.com/igorrius/homelander-bot/internal/mcpserver"
	"github.com/igorrius/homelander-bot/internal/messenger/telegram"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/privacy"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/internal/report"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/telemetry"
	"github.com/igorrius/homelander-bot/internal/updatecheck"
	"github.com/igorrius/homelander-bot/locales"
	"github.com/igorrius/homelander-bot/web"
)

const (
	pendingCap      = 200
	codeTTL         = 5 * time.Minute
	maxCodeAttempts = 5
	shutdownTimeout = 15 * time.Second
	cleanupEvery    = time.Hour
	leaveGrace      = 2 * time.Minute
	leaveCheckEvery = 30 * time.Second

	registrationTokenTTL = time.Hour
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal, restore default handling so a second one kills the process.
	go func() { <-ctx.Done(); stop() }()
	args := os.Args[1:]
	// A start command that repeats the binary ("/homelander restore …") on
	// hosts that pass it as arguments to the image's entrypoint.
	if len(args) > 0 && filepath.Base(args[0]) == "homelander" {
		args = args[1:]
	}
	var err error
	if len(args) > 0 {
		err = command(ctx, args, os.Getenv, os.Stdout, os.Stderr)
	} else {
		err = run(ctx, os.Getenv, os.Stderr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, getenv func(string) string, stderr io.Writer) error {
	return runWith(ctx, getenv, stderr, func(token string) (telegram.API, error) {
		return gotgbot.NewBot(token, nil)
	})
}

// runWith runs the service; newAPI builds the Telegram client (a fake in tests).
func runWith(ctx context.Context, getenv func(string) string, stderr io.Writer, newAPI func(token string) (telegram.API, error)) error {
	cfg, err := config.Load(getenv)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	log.Info("starting", "config", cfg)
	if cfg.PublicURLLocal() {
		log.Warn("PUBLIC_URL works only on this computer: residents cannot open registration and login links",
			"public_url", cfg.PublicURL.String(), "help", config.NoDomainDocsURL)
	}

	rawDB, err := sqlite.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer func() { _ = rawDB.Close() }()
	if err := sqlite.Migrate(ctx, rawDB, sqlite.Migrations); err != nil {
		return err
	}
	// Metrics live in memory: the panel's dashboard, the bot's /metrics and
	// MCP read them; METRICS_ADDR also serves them to one's own Prometheus.
	tel, err := telemetry.New(telemetry.Options{Version: buildinfo.Display()})
	if err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	defer func() { _ = tel.Close(context.Background()) }()
	db := sqlite.DB{DB: rawDB, Metrics: sqlite.Instrument(rawDB, tel.Meter("homelander/db"))}

	tr, err := i18n.New(locales.FS, cfg.DefaultLocale, config.SupportedLocales)
	if err != nil {
		return err
	}

	repos := sqlite.NewRepos(db)
	now := domain.SystemClock
	// The core's event bus: what happens (a group message, a data change) is
	// published once and every subscriber gets it. Closed before the database,
	// so subscribers finish what is queued.
	events := bus.New(log)
	events.Instrument(tel.Meter("homelander/bus"))
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		events.Close(ctx)
	}()
	limits := ratelimit.New(now)
	siteLocale := func(ctx context.Context) string {
		if s, err := repos.Site.Get(ctx); err == nil && s.DefaultLocale != "" {
			return s.DefaultLocale
		}
		return cfg.DefaultLocale
	}
	notifier := &domain.Notifier{R: repos, Now: now, I18n: tr, DefaultLocale: siteLocale}
	alerts := &domain.AccessAlerts{R: repos, Notifier: notifier, I18n: tr, DefaultLocale: siteLocale}
	users := &domain.UserService{R: repos, Now: now, Limits: limits, Region: cfg.DefaultPhoneRegion,
		PendingCap: pendingCap, Locales: config.SupportedLocales, AllLocales: tr.Supported,
		Secret: cfg.AppSecret, Notifier: notifier, I18n: tr, PublicURL: cfg.PublicURL.String(), DefaultLocale: siteLocale,
		Alerts: alerts}
	labels := &domain.LabelService{R: repos, Now: now}
	catalog := &domain.CatalogService{R: repos, Now: now, Locales: config.SupportedLocales, DefaultLocale: cfg.DefaultLocale, AllLocales: tr.Supported}
	data := &domain.DataService{R: repos, Now: now, Limits: limits, Locales: config.SupportedLocales, AllLocales: tr.Supported, Secret: cfg.AppSecret, Bus: events}
	// Languages added as packs (#214): their bot texts load next to the shipped ones.
	sources, err := domain.LoadLanguageSources(locales.FS, web.Locales(), config.SupportedLocales, "en")
	if err != nil {
		return fmt.Errorf("language sources: %w", err)
	}
	languages := &domain.LanguageService{R: repos, Now: now, Sources: sources, Builtin: config.SupportedLocales, Reference: "en",
		Enabled: func(ctx context.Context) ([]string, error) {
			st, err := catalog.Site(ctx)
			return st.Languages, err
		}}
	loadPacks := func(ctx context.Context) error {
		files, err := languages.BotFiles(ctx)
		if err != nil {
			return err
		}
		if err := tr.SetPacks(files); err != nil {
			return err
		}
		st, err := catalog.Site(ctx)
		if err != nil {
			return err
		}
		tr.SetEnabled(st.Languages, st.DefaultLocale)
		return nil
	}
	if err := loadPacks(ctx); err != nil {
		return fmt.Errorf("language packs: %w", err)
	}
	languages.Changed = loadPacks
	catalog.LanguageReady = languages.Ready
	stock := &domain.StockService{R: repos, Now: now, Data: data}
	catalog.HousesChanged = stock.Refresh
	pages := &domain.PageService{R: repos, Now: now, Secret: cfg.AppSecret}
	// The site's own settings (homelander.json) follow the published version; the pages read them as a data item.
	siteSettings := &domain.SiteSettingsService{R: repos, Now: now, Pages: pages, Data: data}
	pages.OnPublished = siteSettings.Refresh
	modules := &domain.ModuleService{R: repos, Now: now}
	feed := &domain.FeedService{R: repos, Now: now, Modules: modules, Data: data, Notifier: notifier, I18n: tr,
		DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String()}
	penalties := &domain.PenaltyService{R: repos, Now: now, Modules: modules, Notifier: notifier, I18n: tr,
		DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String(), Data: data}
	pagesSvc := &domain.SimplePageService{R: repos, Now: now, Modules: modules, Data: data, Notifier: notifier, I18n: tr,
		Locales: config.SupportedLocales, AllLocales: tr.Supported, DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String()}
	polls := &domain.PollService{R: repos, Now: now, Modules: modules, Data: data, Notifier: notifier, I18n: tr,
		DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String()}
	questionnaires := &domain.QuestionnaireService{R: repos, Now: now, Modules: modules, Region: cfg.DefaultPhoneRegion,
		Notifier: notifier, I18n: tr, DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String()}
	crypt, err := documentsCrypt(cfg.DocumentsKey, cfg.DocumentsKeyPrevious)
	if err != nil {
		return err
	}
	documents := docstore.New(cfg.DocumentsDir)
	exports := docstore.NewExports(filepath.Join(filepath.Dir(cfg.DatabasePath), "exports"))
	documents.Crypt, exports.Crypt = crypt, crypt
	encryption := &domain.DocumentEncryptionService{R: repos, Now: now, Cipher: documents, Log: log}
	if err := encryption.Apply(ctx); err != nil {
		return fmt.Errorf("documents encryption: %w", err)
	}
	questionnaires.Store = documents
	property := &domain.PropertyService{R: repos, Now: now, Modules: modules, Store: documents, Limits: limits, Secret: cfg.AppSecret,
		Notifier: notifier, I18n: tr, DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String(),
		Exports: exports, Log: log}
	users.CloseOwnerships = property.CloseOwnershipsOf
	fields := &domain.FieldService{R: repos, Now: now, Region: cfg.DefaultPhoneRegion, Property: property}
	// Exports a restart cut short, expired ones and stray files go before anyone can ask for them.
	if err := property.SweepExports(ctx, true); err != nil {
		log.Warn("register exports not cleaned", "err", err)
	}
	projects := &domain.ProjectService{R: repos, Now: now, Modules: modules, Data: data, Catalog: catalog, I18n: tr, DefaultLocale: siteLocale,
		Notifier: notifier, PublicURL: cfg.PublicURL.String(), Limits: limits, Store: documents}
	vehicles := &domain.VehicleService{R: repos, Now: now, Modules: modules, Notifier: notifier, I18n: tr, DefaultLocale: siteLocale,
		Limits: limits, PublicURL: cfg.PublicURL.String(), Secret: cfg.AppSecret}
	doors := &domain.DoorService{R: repos, Now: now, Modules: modules, Notifier: notifier, I18n: tr, DefaultLocale: siteLocale,
		Limits: limits, PublicURL: cfg.PublicURL.String(), Secret: cfg.AppSecret}
	fileStore := &domain.FileService{R: repos, Now: now, Store: documents, Secret: cfg.AppSecret, Log: log}
	pets := &domain.PetService{R: repos, Now: now, Modules: modules, Files: fileStore, Notifier: notifier, I18n: tr, DefaultLocale: siteLocale,
		Limits: limits, PublicURL: cfg.PublicURL.String(), Secret: cfg.AppSecret}
	// One account talks about one thing at a time: a dialog started anywhere ends the others.
	forget := func(others ...interface {
		Forget(messenger, externalID string)
	}) func(string, string) {
		return func(messenger, externalID string) {
			for _, o := range others {
				o.Forget(messenger, externalID)
			}
		}
	}
	vehicles.OnDialog, doors.OnScan, pets.OnDialog = forget(doors, pets), forget(vehicles, pets), forget(vehicles, doors)
	library := &domain.DocumentLibrary{R: repos, Now: now, Modules: modules, Data: data, Files: fileStore, PublicURL: cfg.PublicURL.String()}
	requests := &domain.RequestService{R: repos, Now: now, Modules: modules, Notifier: notifier, I18n: tr, DefaultLocale: siteLocale,
		Region: cfg.DefaultPhoneRegion, PublicURL: cfg.PublicURL.String(), Store: documents}
	users.EraseHooks = append(users.EraseHooks, requests.EraseAuthor)
	projects.Requests = requests // a project leads the requests linked to it (#459)
	// Qualified e-signatures (#464): the engine starts on the first check, so it costs nothing while the module is off.
	signatures := &domain.SignatureService{R: repos, Now: now, Modules: modules, Notifier: notifier, I18n: tr,
		DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String(), Store: documents, Secret: cfg.AppSecret,
		Verifier: kep.NewLazy(ctx, kep.Options{TrustListURL: cfg.KEPTrustListURL, Log: log,
			CacheDir: filepath.Join(filepath.Dir(cfg.DocumentsDir), "kep-cache")})}
	meetings := &domain.MeetingService{R: repos, Now: now, Modules: modules, I18n: tr, DefaultLocale: siteLocale,
		Signatures: signatures, Notifier: notifier, PublicURL: cfg.PublicURL.String()}
	signatures.Sources = map[string]domain.SignSource{domain.SignSourceMeeting: meetings.SignSource()}
	modules.Defs = []domain.ModuleDef{feed.Def(), pagesSvc.Def(), penalties.Def(), polls.Def(), property.Def(), projects.Def(),
		vehicles.Def(), pets.Def(), doors.Def(), requests.Def(), signatures.Def(), meetings.Def(), library.Def(), domain.JoinGuardDef(), domain.GuestPassesDef()}
	users.EraseHooks = append(users.EraseHooks, signatures.EraseSigner, pets.EraseUser)
	data.Modules = modules
	if err := modules.EnsureAll(ctx); err != nil {
		return fmt.Errorf("module data: %w", err)
	}
	// Modules a model builds run as JavaScript in a sandbox (ADR-0003); the
	// engine compiles on the first module it loads.
	engine, err := modrt.New()
	if err != nil {
		return fmt.Errorf("module engine: %w", err)
	}
	defer func() { _ = engine.Close() }()
	// The one file store (#499): modules' files first.
	meetings.Files = fileStore
	moduleRuntime := &domain.ModuleRuntime{R: repos, Now: now, Engine: engine, Data: data, Modules: modules, Notifier: notifier,
		I18n: tr, DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String(), Files: fileStore, Log: log}
	moduleRuntime.Instrument(tel.Meter("homelander/modules"))
	modules.Installed = moduleRuntime.Reserved
	modules.InstalledOff = moduleRuntime.DisabledOwners
	if err := moduleRuntime.Refresh(ctx); err != nil {
		return fmt.Errorf("installed modules: %w", err)
	}
	bus.Subscribe(events, "modules-data", moduleRuntime.OnDataChanged)
	bus.Subscribe(events, "modules-group", moduleRuntime.OnGroupEvent)
	// Topics residents may follow go out at /api/v1/ext/events.
	extEvents := &domain.EventHub{}
	moduleRuntime.Bus = events
	questionnaires.Events = moduleRuntime.OnCoreEvent
	users.Events = moduleRuntime.OnCoreEvent
	fields.Events, moduleRuntime.Fields = moduleRuntime.OnCoreEvent, fields
	vehicles.Events, moduleRuntime.Vehicles = moduleRuntime.OnCoreEvent, vehicles
	requests.Events, moduleRuntime.Requests = moduleRuntime.OnCoreEvent, requests
	moduleRuntime.OnTopic, requests.Topics = requests.OnTopic, moduleRuntime.PublishedTopics
	bus.Subscribe(events, "ext-events", extEvents.Publish)
	packs, err := privacy.Builtin()
	if err != nil {
		return fmt.Errorf("privacy packs: %w", err)
	}
	privacySvc := &domain.PrivacyService{R: repos, Now: now, Modules: modules, I18n: tr, Packs: packs,
		DefaultPack: strings.ToLower(cfg.DefaultPhoneRegion), Core: domain.CorePurposes(), Locales: config.SupportedLocales,
		PublicURL: cfg.PublicURL.String(), DefaultLocale: siteLocale, Notifier: notifier}
	users.Privacy, projects.Privacy, property.Privacy, polls.Privacy = privacySvc, privacySvc, privacySvc, privacySvc
	signatures.Privacy = privacySvc
	vehicles.Privacy, pets.Privacy = privacySvc, privacySvc
	if err := privacySvc.Ensure(ctx); err != nil {
		return fmt.Errorf("privacy rules: %w", err)
	}
	if err := repos.Tx.InTx(ctx, stock.Ensure); err != nil {
		return fmt.Errorf("housing stock data: %w", err)
	}
	// Labels by residency status follow the statuses, residencies and powers of attorney (also after an upgrade
	// or a restore); powers of attorney start and end by date, so the hourly cleanup syncs them again.
	syncStatusLabels := func(ctx context.Context) error {
		return repos.Tx.InTx(ctx, func(ctx context.Context) error {
			return domain.SyncStatusLabels(ctx, repos, now, cfg.DefaultLocale, domain.Actor{})
		})
	}
	if err := syncStatusLabels(ctx); err != nil {
		return fmt.Errorf("labels by residency status: %w", err)
	}
	// Labels by role follow the roles and their holders (also after the roles migration, an upgrade or a restore).
	if err := repos.Tx.InTx(ctx, func(ctx context.Context) error {
		return domain.SyncRoleLabels(ctx, repos, now, cfg.DefaultLocale, domain.Actor{})
	}); err != nil {
		return fmt.Errorf("labels by role: %w", err)
	}
	if err := siteSettings.Refresh(ctx); err != nil {
		return fmt.Errorf("site settings: %w", err)
	}
	auth := &domain.AuthService{R: repos, Now: now, Limits: limits, Secret: cfg.AppSecret, Region: cfg.DefaultPhoneRegion,
		I18n: tr, BootstrapPhone: cfg.BootstrapAdminPhone, CodeTTL: codeTTL, MaxAttempts: maxCodeAttempts,
		IdleTTL: cfg.SessionIdleTTL, MaxTTL: cfg.SessionMaxTTL, Log: log,
		PublicURL: cfg.PublicURL.String(), TokenTTL: registrationTokenTTL, Events: moduleRuntime.OnCoreEvent,
		AutoApprove: users.AutoApproveLinked, DefaultLocale: siteLocale,
		OnActivated: func(ctx context.Context, u domain.User) error {
			_, err := privacySvc.AskInBot(ctx, u.ID, domain.PurposeAccount)
			return err
		}}

	tgAPI, err := connectTelegram(ctx, newAPI, cfg.TelegramBotToken, log, telegramConnectWaits)
	if err != nil {
		return fmt.Errorf("telegram client: %w", err)
	}
	messengers := domain.Messengers{}
	chats := &domain.ChatService{R: repos, Now: now, Messengers: messengers, Log: log, LeaveGrace: leaveGrace, Modules: modules}
	invitations := &domain.InvitationService{R: repos, Now: now, Secret: cfg.AppSecret, Region: cfg.DefaultPhoneRegion,
		Limits: limits, Notifier: notifier, Messengers: messengers, I18n: tr, PublicURL: cfg.PublicURL.String(),
		DefaultLocale: siteLocale, Alerts: alerts, Events: moduleRuntime.OnCoreEvent, Log: log}
	penaltySink := &domain.PenaltySink{S: penalties, Log: log}
	bus.Subscribe(events, "penalties", penaltySink.OnGroupEvent)
	bus.Subscribe(events, "chat-activity", (&domain.ChatActivitySink{R: repos, Log: log}).OnGroupEvent)
	bot, err := telegram.NewWithLocales(tgAPI, auth, chats, telegram.EventSink{Sink: domain.GroupPublisher{Bus: events}}, tr,
		config.SupportedLocales, cfg.PublicURL.String(), log)
	if err != nil {
		return err
	}
	messengers[telegram.Type] = bot
	bot.Instrument(tel.Meter("homelander/telegram"))
	moderators := map[string]domain.Moderator{telegram.Type: bot}
	penaltySink.Moderators, penaltySink.BotUsername = moderators, bot.Username()
	penalties.Pages, penalties.Moderators = pagesSvc, moderators
	bot.SetCallbacks(penalties)
	bot.SetMembers(penalties)
	// Modules may let people into groups: they hear join requests and approve them or send invite links (#328).
	moduleRuntime.Admitters = map[string]domain.ChatAdmitter{telegram.Type: bot}
	chats.Admitters = moduleRuntime.Admitters
	// A rejected application also declines the person's pending requests to join the groups (#407).
	users.DeclineJoinRequests = chats.DeclineJoinRequestsOf
	bot.SetJoinRequests(moduleRuntime)
	// Guard Mode (#334): join request queries are queued for the admins, strangers first get the registration form.
	joinGuard := &domain.JoinGuard{R: repos, Modules: modules, Queries: bot, PublicURL: cfg.PublicURL.String(), Log: log,
		Notifier: notifier, I18n: tr, DefaultLocale: siteLocale}
	bot.SetJoinGuard(joinGuard)
	polls.BotURL = bot.BotURL
	bot.HandleButtons("poll:", polls, "bot.busy.vote")
	bot.HandleStart("poll_", polls)
	bot.HandleCommand("polls", polls)
	bot.HandleButtons("prc:", projects, "")
	bot.HandleButtons("prv:", privacySvc, "")
	bot.HandleCommand("privacy", privacySvc)
	bot.SetStartNotice(privacySvc.BotNotice)
	bot.HandleButtons("prj:", projects, "")
	bot.HandleText(projects)
	bot.HandleFile(projects)
	bot.HandleStart("project_", projects)
	bot.HandleCommand("projects", projects)
	bot.HandleButtons(domain.RequestButtonPrefix, requests, "")
	bot.HandleCommand("request", requests)
	bot.HandleText(requests)
	bot.HandleButtons("veh:", vehicles, "")
	bot.HandleCommand("car", vehicles)
	bot.HandleText(vehicles)
	bot.HandleStart(domain.VehicleQRStartPrefix, vehicles)
	bot.HandleButtons(domain.PetButtonPrefix, pets, "")
	bot.HandleCommand("pet", pets)
	bot.HandleText(pets)
	bot.HandleFile(pets)
	bot.HandleLocation(pets)
	bot.HandleStart(domain.PetQRStartPrefix, pets)
	bot.HandleButtons(domain.DoorButtonPrefix, doors, "")
	bot.HandleText(doors)
	bot.HandleStart(domain.DoorStartPrefix, doors)
	bot.HandleCommand("metrics", &domain.HealthBot{R: repos, Now: now, Notifier: notifier, I18n: tr, DefaultLocale: siteLocale,
		Draw:         func(ctx context.Context, w io.Writer) error { return tel.PNG(ctx, w, telemetry.RenderOptions{}) },
		DashboardURL: strings.TrimRight(cfg.PublicURL.String(), "/") + httpapi.MetricsDashboardPath})
	switch api := tgAPI.(type) {
	case *gotgbot.Bot:
		bot.SetFiles(telegram.BotFiles{Bot: api})
	case telegram.Files:
		bot.SetFiles(api)
	}
	projects.BotURL, projects.LoginLink, projects.Messengers, projects.Feed = bot.BotURL, auth.CreateLoginLink, messengers, feed
	vehicles.Messengers, doors.Messengers, pets.Messengers = messengers, messengers, messengers
	pets.LoginLink = auth.CreateLoginLink
	requests.LoginLink, requests.Messengers = auth.CreateLoginLink, messengers
	questionnaires.BotURL, questionnaires.LoginLink, questionnaires.Messengers = bot.BotURL, auth.CreateLoginLink, messengers
	bot.HandleStart("q_", questionnaires)
	renderer := report.New(tr)
	renderer.Logo = catalog.SiteIconImage
	meetings.Draw, meetings.Cards = renderer, renderer
	signatures.Copies = renderer // copies of signed documents with stamps
	communityReports := &domain.CommunityReportService{R: repos, Now: now, Modules: modules, I18n: tr, DefaultLocale: siteLocale}
	life := &domain.CommunityLifeService{R: repos, Now: now, Modules: modules, Reports: communityReports, Vehicles: vehicles, Requests: requests}
	reportCards := &domain.ReportCards{R: repos, Now: now, I18n: tr, Notifier: notifier, Draw: renderer, Polls: polls, Projects: projects,
		Community: communityReports, Questionnaires: questionnaires, Messengers: messengers, DefaultLocale: siteLocale, BotURL: bot.BotURL, LoginLink: auth.CreateLoginLink}
	invites := &domain.InviteService{R: repos, Now: now, I18n: tr, Notifier: notifier, DefaultLocale: siteLocale, BotURL: bot.BotURL}
	polls.ReportButtons, projects.ReportButtons = true, true
	bot.HandleButtons("rep:", reportCards, "")
	bot.HandleButtons(domain.ModuleButtonPrefix, moduleRuntime, "")
	// Module actions residents may use (#237): /services and its menu.
	moduleActions := &domain.ModuleActionsBot{RT: moduleRuntime, Messengers: messengers, PublicURL: cfg.PublicURL.String()}
	bot.HandleButtons(domain.ActionButtonPrefix, moduleActions, "")
	bot.HandleButtons(domain.PageButtonPrefix, moduleActions.Pages(), "")
	bot.HandleCommand("services", moduleActions)
	bot.HandleDynamicCommands(moduleActions)
	// Messages people hand to modules: forwarded to the bot, or by a command in reply to one in a chat.
	moduleMessages := &domain.ModuleMessagesBot{ModuleActionsBot: moduleActions, BotUsername: bot.Username()}
	bot.HandleMessages(moduleMessages)
	bot.HandleButtons(domain.MessageButtonPrefix, moduleMessages, "")
	bus.Subscribe(events, "modules-message", moduleMessages.OnGroupEvent)
	bot.HandleStart("home", reportCards)
	// Invitations (roles and access §6): the link claims the invitation, the shared phone accepts it.
	bot.HandleStart(domain.InvitationStartPrefix, invitations)
	auth.Invitations = invitations
	// Guest passes (#412): temporary use of modules' actions in the bot, issued by residents and admins.
	guests := &domain.GuestPassService{R: repos, Now: now, Secret: cfg.AppSecret, Region: cfg.DefaultPhoneRegion, Limits: limits,
		Notifier: notifier, Messengers: messengers, I18n: tr, DefaultLocale: siteLocale, BotURL: bot.BotURL, Alerts: alerts, Log: log}
	auth.Guests, auth.Vehicles, auth.Doors, auth.Pets = guests, vehicles, doors, pets
	doors.Runtime, doors.Guests = moduleRuntime, guests
	bot.HandleStart(domain.GuestPassStartPrefix, guests)
	bot.HandleButtons(domain.GuestButtonPrefix, guests, "")
	bot.HandleCommand("guest", guests)
	bot.SetNoCabinet(func(ctx context.Context, u domain.User) bool {
		only, err := auth.OnlyGuest(ctx, u)
		return err == nil && only
	})
	worker := domain.NewOutboxWorker(repos, now, messengers, chats, log)
	worker.Files = fileStore
	worker.Instrument(tel.Meter("homelander/outbox"))
	// The spacing between sends keeps a real bot under Telegram's flood limits; the offline one (the demo, tests)
	// has none, so it gets each message as soon as it is queued instead of seconds later.
	if _, ok := tgAPI.(interface{ NoFloodLimits() }); ok {
		worker.Tick, worker.Spacing = 100*time.Millisecond, 0
	}
	worker.OnSent("report:", reportCards.Sent)
	worker.OnSent("poll:", polls.Sent)
	worker.OnSent("contribution:", projects.ContributionSent)
	worker.OnSent("project:", projects.StatusSent)
	worker.OnSent("vcall:", vehicles.CallSent)
	worker.OnSent("vcalla:", vehicles.AnnounceSent)
	worker.OnSent(domain.PetCallOrigin, pets.Sent)
	worker.OnSent(domain.PetAnnounceOrigin, pets.Sent)
	worker.OnSent("door:", doors.CallSent)
	notifier.Wake = worker.Wake
	penaltyWorker := domain.NewPenaltyWorker(repos, now, moderators, notifier, log)
	penaltyWorker.Pages = pagesSvc
	penaltyWorker.OnFailed = penalties.RefreshStats
	penalties.Wake = penaltyWorker.Wake
	bot.SetRules(pagesSvc)
	if err := bot.SetCommands(ctx); err != nil {
		log.Warn("telegram command menu not set", "err", err)
	}
	// Each person's own menu (roles and access §7): the worker trickles the queue out, MenuPerSecond a second.
	// Everyone's is queued once at start, so people get theirs after an upgrade too.
	menuWorker := &domain.MenuWorker{R: repos, Now: now, Menus: bot, Log: log}
	queueAllMenus := func(ctx context.Context) {
		if _, err := repos.Menus.EnqueueAll(ctx); err != nil {
			log.Warn("bot menus not queued", "err", err)
		}
	}
	queueAllMenus(ctx)
	// What the menus offer changed (rules, languages, modules): refresh the default and group menus, then
	// everyone's own (in the background).
	refreshMenu := func() {
		go func() {
			if err := bot.SetCommands(context.Background()); err != nil {
				log.Warn("telegram command menu not refreshed", "err", err)
			}
			queueAllMenus(context.Background())
		}()
	}
	pagesSvc.OnRulesChanged = refreshMenu
	moduleRuntime.MenuChanged = refreshMenu
	catalog.SiteSaved = func(st domain.SiteSettings) {
		tr.SetEnabled(st.Languages, st.DefaultLocale)
		refreshMenu()
	}
	languages.Changed = func(ctx context.Context) error {
		if err := loadPacks(ctx); err != nil {
			return err
		}
		refreshMenu()
		return nil
	}
	// A module with commands queues everyone's menu in its own transaction; /rules also sits in the group menu.
	modules.Changed = func(code string) {
		if code == domain.PagesCode {
			refreshMenu()
		}
	}
	auth.Messenger = bot

	backups := &backup.Engine{DB: rawDB, R: repos, Dir: cfg.BackupDir, Now: now, Log: log, Scheduled: !cfg.BackupDisabled}
	backupSvc := &domain.BackupService{R: repos, Now: now, Runner: backups, Dir: cfg.BackupDir, DisabledByEnv: cfg.BackupDisabled,
		Encryption: encryption}
	files := &domain.BackupFiles{N: notifier, Messengers: messengers, RetryWait: 30 * time.Second}
	backups.Files, backupSvc.Files = files, files
	docBackup := &backup.DocumentBackup{R: repos, Store: documents, Files: files, Now: now, Log: log}
	if cfg.BackupS3.Configured() {
		s3, err := backup.NewS3(backup.S3Config(cfg.BackupS3), nil)
		if err != nil {
			return err
		}
		backups.S3, backupSvc.S3Tester, backupSvc.S3, docBackup.S3 = s3, s3, s3Info(cfg.BackupS3), s3
		documents.SetRemote(s3)
	}
	place := &domain.FilePlaceService{R: repos, Placer: documents, HasS3: cfg.BackupS3.Configured(), Log: log}
	if err := place.Apply(ctx); err != nil {
		return fmt.Errorf("file place: %w", err)
	}
	backupSvc.Place = place
	property.WakeBackup, property.RemoveBackup = docBackup.Wake, docBackup.Remove
	projects.WakeBackup, projects.RemoveBackup = docBackup.Wake, docBackup.Remove
	questionnaires.FileAdded, questionnaires.RemoveBackup = docBackup.Wake, docBackup.Remove
	requests.FileAdded = docBackup.Wake
	signatures.FileAdded = docBackup.Wake
	fileStore.FileAdded, fileStore.RemoveBackup = docBackup.Wake, docBackup.Remove

	server := httpapi.New(cfg, httpapi.Deps{DB: rawDB, I18n: tr, Log: log, Static: web.Dist()})
	server.Instrument(tel.Meter("homelander/http"))
	server.WithSession(auth)
	mcpAuth := &domain.McpAuthService{R: repos, Now: now, Allowed: domain.RedirectPolicy(cfg.MCPRedirectURIs),
		Resource: strings.TrimRight(cfg.PublicURL.String(), "/") + httpapi.MCPPath, Alerts: alerts}
	var updates *updatecheck.Checker
	if !cfg.UpdateCheckDisabled {
		updates = updatecheck.New(buildinfo.Version, buildinfo.RepoURL, log)
	}
	// One role service for the panel, role proposals and the MCP role tools; Secret keys role.assign targets (D3).
	roles := &domain.RoleService{R: repos, Now: now, Alerts: alerts, DefaultLocale: siteLocale, Region: cfg.DefaultPhoneRegion,
		Secret: cfg.AppSecret, Notifier: notifier, I18n: tr}
	permissionTexts, err := domain.LoadPermissionTexts(web.Locales(), "en")
	if err != nil {
		return err
	}
	proposals := &domain.ProposalService{R: repos, Now: now, Kinds: domain.MergeKinds(domain.DataProposalKinds(data, tr), domain.StockProposalKinds(stock, tr),
		domain.ModuleProposalKinds(modules, tr), domain.ChatProposalKinds(chats, labels, tr),
		domain.InstalledModuleProposalKinds(moduleRuntime, tr), domain.LanguageProposalKinds(languages, tr),
		domain.QuestionnaireProposalKinds(questionnaires, tr), domain.RoleProposalKinds(roles, tr), domain.GuestPassProposalKinds(guests, tr), domain.QRPointProposalKinds(doors, tr), domain.DocumentProposalKinds(library, tr),
		domain.RequestProposalKinds(requests, tr), domain.PersonProposalKinds(users, tr),
		domain.MeetingProposalKinds(meetings, tr)), Notifier: notifier,
		I18n: tr, DefaultLocale: siteLocale, PublicURL: cfg.PublicURL.String()}
	api := httpapi.API{Updates: updates, Users: users, Roles: roles, Catalog: catalog, Languages: languages, Data: data, Pages: pages, SiteSettings: siteSettings, Auth: auth, Chats: chats, Labels: labels,
		Notifier: notifier, Modules: modules, Feed: feed, SimplePages: pagesSvc, Penalties: penalties, Polls: polls, Questionnaires: questionnaires, Stock: stock, Property: property, Fields: fields, Projects: projects, Vehicles: vehicles, Pets: pets, Doors: doors, Documents: library, Requests: requests, Signatures: signatures, Meetings: meetings,
		CommunityReports: communityReports, Life: life, ReportCards: reportCards, Invites: invites, Invitations: invitations, Guests: guests,
		Privacy: privacySvc, Backups: backupSvc, Reports: renderer, Messenger: bot, Cfg: cfg, MCPAuth: mcpAuth, Limits: limits, Proposals: proposals,
		Runtime: moduleRuntime, Health: tel, Dashboard: tel.Dashboard(),
		ServiceAccounts: &domain.ServiceAccountService{R: repos, Now: now, Data: data, Alerts: alerts}, Events: extEvents,
		JoinGuard: joinGuard, ModuleBot: moduleActions,
		MiniApp: func(initData string) (domain.MessengerAccount, error) {
			id, err := telegram.VerifyInitData(cfg.TelegramBotToken, initData, now(), telegram.InitDataMaxAge)
			return domain.MessengerAccount{Type: telegram.Type, ExternalID: id}, err
		}}
	httpapi.RegisterPublic(server, api)
	server.SetSPAMeta(httpapi.SimplePageMeta(pagesSvc, siteLocale))
	httpapi.RegisterAdmin(server, api)
	httpapi.RegisterOAuth(server, api)
	httpapi.RegisterCabinet(server, api)
	reportLibrary := &domain.ReportLibrary{R: repos, Now: now, Polls: polls, Projects: projects, Community: communityReports,
		Questionnaires: questionnaires, Meetings: meetings, DefaultLocale: siteLocale}
	server.Mount(httpapi.MCPPath, mcpserver.New(mcpserver.Deps{Auth: mcpAuth, Data: data, Proposals: proposals, Stock: stock, Fields: fields, Modules: modules, Runtime: moduleRuntime,
		Audit: repos.Audit, Labels: labels, Chats: chats, Feed: feed, Questionnaires: questionnaires, Penalties: penalties, Projects: projects, Vehicles: vehicles, Pets: pets, Doors: doors, Documents: library, Life: life, Requests: requests, Meetings: meetings, Pages: pages, SiteSettings: siteSettings, SimplePages: pagesSvc, Catalog: catalog, Languages: languages,
		Reports: reportLibrary, Render: renderer, Limits: limits, PublicURL: cfg.PublicURL.String(), Now: now, Log: log,
		Health: tel, Meter: tel.Meter("homelander/mcp"), Roles: roles, PermissionTexts: permissionTexts, Guests: guests, Users: users}))
	server.MountPrefix("/site/", httpapi.SiteHandler(api))
	webhookPath := telegram.WebhookPath(cfg.AppSecret)
	if cfg.TelegramUpdates == config.UpdatesWebhook {
		server.Mount(webhookPath, bot.WebhookHandler(cfg.TelegramWebhookSecret))
	}

	ln, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.HTTPAddr, err)
	}
	srv := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second}
	// Open dashboard tabs keep an event stream; end them so Shutdown need not wait.
	srv.RegisterOnShutdown(tel.CloseDashboard)
	errc := make(chan error, 2)
	metricsSrv, err := serveMetrics(cfg.MetricsAddr, tel.Handler(), log, errc)
	if err != nil {
		_ = ln.Close()
		return err
	}
	go func() {
		log.Info("listening", "addr", ln.Addr().String(), "version", buildinfo.Display())
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			errc <- err
		}
	}()

	switch cfg.TelegramUpdates {
	case config.UpdatesWebhook:
		if err := bot.StartWebhook(ctx, cfg.PublicURL.String()+webhookPath, cfg.TelegramWebhookSecret); err != nil {
			log.Error("telegram setWebhook failed; the bot will not receive updates", "err", err)
		}
	default:
		go func() {
			if err := bot.RunPolling(ctx); err != nil {
				log.Error("telegram polling stopped", "err", err)
			}
		}()
	}
	go cleanup(ctx, auth, users, invitations, notifier, syncStatusLabels, moduleRuntime.PrunePageKeys, log)
	go worker.Run(ctx)
	go menuWorker.Run(ctx)
	go penaltyWorker.Run(ctx)
	go moduleRuntime.Run(ctx)
	go siteSettings.Run(ctx, func(err error) { log.Warn("site settings not refreshed", "err", err) })
	go domain.NewFeedPinTimer(feed, log).Run(ctx)
	go domain.NewPollTimer(polls, log).Run(ctx)
	go domain.RunQuestionnaireTimer(ctx, questionnaires, log)
	go domain.NewProjectStatusTimer(projects, log).Run(ctx)
	go domain.NewVehicleCallTimer(vehicles, log).Run(ctx)
	go doors.RunTimer(ctx, log)
	go pets.RunTimer(ctx, log)
	go domain.RunRequestDeadlines(ctx, requests, log)
	go domain.RunFileUploadsCleaner(ctx, fileStore, log)
	go signatures.RunChecks(ctx)
	go meetings.RunTimer(ctx, log)
	go leaveDue(ctx, chats, log)
	go eraseRejectedDue(ctx, users, log)
	go endRolesDue(ctx, roles, guests, log)
	if cfg.BackupDisabled {
		log.Warn("scheduled database backups are off (BACKUP_DISABLED)")
	}
	go backups.Run(ctx)
	go docBackup.Run(ctx)
	go encryption.Run(ctx)
	go place.Run(ctx)
	go property.RunExportSweeper(ctx, log)
	go privacySvc.RunSweeper(ctx, log)
	if updates != nil {
		go updates.Run(ctx)
	}

	select {
	case err := <-errc:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if metricsSrv != nil {
		_ = metricsSrv.Shutdown(shutdownCtx)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	log.Info("stopped")
	return nil
}

// serveMetrics serves /metrics on addr, a listener of its own for the
// internal network; nil when addr is empty (off).
func serveMetrics(addr string, h http.Handler, log *slog.Logger, errc chan<- error) (*http.Server, error) {
	if addr == "" {
		return nil, nil
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen %s (METRICS_ADDR): %w", addr, err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", h)
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second}
	go func() {
		log.Info("serving metrics", "addr", ln.Addr().String(), "path", "/metrics")
		if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
			errc <- fmt.Errorf("metrics: %w", err)
		}
	}()
	return srv, nil
}

// cleanup deletes expired sessions, registration and login links, and old outbox rows every hour, expires the
// invitations whose lifetime is over, and syncs the labels by residency status (powers of attorney start and end
// by date).
func cleanup(ctx context.Context, auth *domain.AuthService, users *domain.UserService,
	invitations *domain.InvitationService, notifier *domain.Notifier, syncLabels func(context.Context) error,
	pruneKeys func(context.Context) error, log *slog.Logger) {
	t := time.NewTicker(cleanupEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := auth.CleanExpired(ctx); err != nil {
				log.Warn("session cleanup failed", "err", err)
			} else if n > 0 {
				log.Info("expired sessions removed", "count", n)
			}
			if _, err := users.CleanRegistrationTokens(ctx); err != nil {
				log.Warn("registration link cleanup failed", "err", err)
			}
			if n, err := invitations.ExpireDue(ctx); err != nil {
				log.Warn("invitation expiry failed", "err", err)
			} else if n > 0 {
				log.Info("invitations expired", "count", n)
			}
			if _, err := auth.CleanLoginLinks(ctx); err != nil {
				log.Warn("login link cleanup failed", "err", err)
			}
			if n, err := notifier.Clean(ctx); err != nil {
				log.Warn("outbox cleanup failed", "err", err)
			} else if n > 0 {
				log.Info("old outbox messages removed", "count", n)
			}
			if err := syncLabels(ctx); err != nil {
				log.Warn("labels by residency status not synced", "err", err)
			}
			if err := pruneKeys(ctx); err != nil {
				log.Warn("module page keys not pruned", "err", err)
			}
		}
	}
}

// eraseRejectedEvery is how often the data of long-rejected applicants is looked for (#407).
const eraseRejectedEvery = time.Hour

// endRolesEvery is how often the roles whose time is over are taken out (#412). Nobody holds one past its end
// whatever this is: it only sets when the person hears of it.
const endRolesEvery = time.Minute

// endRolesDue takes out the roles and guest passes whose time is over and tells the people.
func endRolesDue(ctx context.Context, roles *domain.RoleService, guests *domain.GuestPassService, log *slog.Logger) {
	t := time.NewTicker(endRolesEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := roles.EndDue(ctx); err != nil {
				log.Warn("ending temporary roles failed", "err", err)
			} else if n > 0 {
				log.Info("temporary roles ended", "count", n)
			}
			if n, err := guests.Sweep(ctx); err != nil {
				log.Warn("ending guest passes failed", "err", err)
			} else if n > 0 {
				log.Info("guest passes ended", "count", n)
			}
		}
	}
}

// eraseRejectedDue erases the data of applicants still rejected after the time the application settings keep it, and
// of people whose temporary access ended long enough ago (#412).
func eraseRejectedDue(ctx context.Context, users *domain.UserService, log *slog.Logger) {
	t := time.NewTicker(eraseRejectedEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := users.EraseRejected(ctx); err != nil {
				log.Warn("erasing rejected applicants failed", "err", err)
			} else if n > 0 {
				log.Info("erased rejected applicants", "count", n)
			}
			if n, err := users.EraseAccessEnded(ctx); err != nil {
				log.Warn("erasing people whose temporary access ended failed", "err", err)
			} else if n > 0 {
				log.Info("erased people whose temporary access ended", "count", n)
			}
		}
	}
}

// leaveDue makes the bot leave chats added by strangers once their grace is over.
func leaveDue(ctx context.Context, chats *domain.ChatService, log *slog.Logger) {
	t := time.NewTicker(leaveCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if n, err := chats.LeaveDue(ctx); err != nil {
				log.Warn("leaving chats failed", "err", err)
			} else if n > 0 {
				log.Info("left chats added by strangers", "count", n)
			}
			// Join requests whose registration form was not sent in time are declined (#391).
			if n, err := chats.ExpireJoinForms(ctx); err != nil {
				log.Warn("declining expired join requests failed", "err", err)
			} else if n > 0 {
				log.Info("declined join requests whose form was not sent", "count", n)
			}
		}
	}
}

// documentsCrypt is the documents' encryption from DOCUMENTS_KEY and DOCUMENTS_KEY_PREVIOUS (both may be "").
func documentsCrypt(current, previous string) (*docstore.Crypt, error) {
	var cur, prev *docstore.Key
	var err error
	if current != "" {
		if cur, err = docstore.ParseKey(current); err != nil {
			return nil, fmt.Errorf("DOCUMENTS_KEY: %w", err)
		}
	}
	if previous != "" {
		if prev, err = docstore.ParseKey(previous); err != nil {
			return nil, fmt.Errorf("DOCUMENTS_KEY_PREVIOUS: %w", err)
		}
	}
	return docstore.NewCrypt(cur, prev), nil
}
