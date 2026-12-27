# Development

## Prerequisites

- Go 1.27
- Node.js 26 and npm
- golangci-lint 2.15 (for `make lint`)
- Docker (optional, for the image)

## Setup

```bash
cp .env.example .env   # placeholders only; put a real test bot token here, never commit it
make build             # builds the web app and the binary
make run               # runs with the variables from .env
```

Open http://localhost:8080. The health check is `/healthz`.

## Day-to-day

| Command | What it does |
|---|---|
| `make test` | Go tests with the race detector, then web tests |
| `make lint` | `go vet`, golangci-lint, oxlint and the TypeScript check |
| `make web` | Builds the web app into `web/dist` |
| `make build` | Web app + binary with the web app embedded |
| `make docker` | Builds the container image |

For fast front-end work run the Go server (`make run`) and, in another terminal, `cd web && npm run dev`.
The Vite dev server proxies `/api` and `/healthz` to `localhost:8080`. The session cookie
(`__Host-session`, `Secure`) works on `http://localhost` in current browsers; use `localhost`, not
`127.0.0.1` or a LAN address.

## First run

1. Set `BOOTSTRAP_ADMIN_PHONE`, open the bot, send `/start` and share your contact: you become the
   first admin.
2. Log in at `/login` (the code arrives in Telegram) and fill in your name on your user card.
3. Add the houses (Admin → Houses) and, if needed, residency statuses; registration opens once at
   least one house and one status exist.
4. Set the community name and welcome text (Admin → Site). The admin home page (Admin →
   Overview) lists what is still missing and shows the registration link with its QR code: pin it
   in the community chat.

## Web app

- `web/src/api/` — DTO types (`types.ts`) and one TanStack Query hook per endpoint (`public.ts`,
  `admin.ts`). All calls go through `api()` in `client.ts`.
- `web/src/pages/` — one file per screen; `web/src/pages/admin/` for the admin panel.
- The API answers with error codes only. `lib/errors.ts` turns them into texts:
  `errors.<code>` for the request and `validation.<reason>` for each field.
- Admin-entered texts are per locale; `lib/localized.ts` picks the current language, then the
  site's default language, then any filled value.
- Tests render the whole app with `renderApp(path)` (`src/test/render.tsx`) over a fake API from
  `mockApi(routes)` (`src/test/api.ts`), with synthetic fixtures from `src/test/fixtures.ts`.

## The Telegram bot

- Create a bot with @BotFather and put its token in `TELEGRAM_BOT_TOKEN` (use a separate test bot locally).
- The bot reads the community chats it is added to. To receive every group message, turn
  **privacy mode off** in @BotFather (`/setprivacy` → Disable) or make the bot an admin of the group;
  with privacy mode on, Telegram delivers only commands and replies to the bot. The bot never
  answers in groups; reactions come later as flows.
- Chats and labels: add your test bot to a test group from the Telegram account linked to your local
  admin; the group appears in **Chats** as accepted. See [Telegram bot setup](telegram-bot-setup.md).
  With `PUBLIC_URL=http://localhost:…` the bot puts links into the message text instead of buttons
  (Telegram refuses non-https buttons).
- Locally the bot uses long polling (`TELEGRAM_UPDATES=polling`); on Railway use `webhook`. The
  webhook path is derived from `APP_SECRET`, and Telegram's calls must carry `TELEGRAM_WEBHOOK_SECRET`.

### Trying polls with a test bot

`scripts/try-polls.sh` runs everything a poll needs against your test bot in one command: it
builds, starts Homelander on `http://localhost:8088` with long polling, signs you in (your phone and
a code from the bot), makes you an owner of apartment 1 of a test house, puts the label
`test-polls` on the test group you add the bot to (optional: without one the poll goes only to the
bot), publishes a 15-minute poll, and prints what to check. It asks for the token without showing it (Enter alone takes it from the clipboard; a pasted
BotFather message works too) and never stores it; the data stays in
`~/.cache/homelander-try-polls` between runs (`--fresh` starts over). Needs `curl` and `jq`.

### Trying projects in the bot

`scripts/try-projects.sh` does the same for the [projects in the bot](guide/projects.md#in-the-bot): it
makes you an owner of apartment 1, puts the label `test-projects` on the test group (optional), and
publishes a project with a collection, expenses and two stages, the first one collecting. You are the
admin, so the card gives you every team button and the Confirm / Reject messages; the script prints the
path to try for each role. Data in `~/.cache/homelander-try-projects`, `--fresh` starts over.

## Resident cabinet and PWA

- `/my` is the resident cabinet (`web/src/pages/cabinet/`). Its navigation comes from
  `web/src/cabinet/sections.ts` and its home page from the card list in `web/src/cabinet/homeCards.ts`:
  a module adds a section or a card there, not in the layout.
- `/cabinet` in the bot sends a one-time login link (`/login/link?t=…`, 5 minutes). Opening the page
  spends nothing; the page's `POST /api/v1/auth/link` does. Other code can mint a link for one user with
  `AuthService.CreateLoginLink(ctx, userID, "/my/…")`; never put such links into group chats.
- The manifest is generated by the server at `/site.webmanifest` (community name, `start_url` `/my`).
- `web/public/sw.js` is a hand-written service worker: it only serves `offline.html` when a page load
  fails, `updating.html` when a proxy answers 502 for a restarting service, and never touches `/api/`,
  `/site/`, `/mcp`, `/oauth`. It is registered in production builds only, so `npm run dev` runs without it; check it with `make build && make run`.
- During an update the service is away for some seconds. A gateway status (502 and the like) without our error code
  makes an open page look at `/healthz` (`web/src/lib/outage.ts`); while the service is away `ServiceOutage` covers the
  page. Afterwards the page reloads if the version changed, or only refetches its data when something was typed on it.

## Modules and the information feed

- Built-in modules are Go code registered in `cmd/homelander/main.go` (`ModuleService.Defs`); the
  `modules` table only keeps an admin's on/off choice and settings (a missing row is the module's
  default). `GET /api/v1/modules` gives the cabinet the navigation of the modules that are on.
- A module owns the data keys under its code (`feed.`): its items have `owner = module:<code>`, admins
  and MCP can change only their visibility, and they are not served while the module is off.
  `ModuleDef.Ensure` creates them when the module is turned on and at startup.
- Metrics (`internal/telemetry`; design in the modules spec, section 8): an OpenTelemetry
  MeterProvider with the Prometheus exporter on a private registry, plus the Go and process collectors.
  Components take a `metric.Meter` through `Instrument(m)` (`internal/obs` gives a no-op one and shared
  histogram bounds), so tests build them without telemetry. Labels are bounded: HTTP uses the route
  pattern, never the raw path. The PromTop dashboard reads the same handler in-process every 5 s and
  keeps the history the panel, the bot's `/metrics` (`domain.HealthBot`) and MCP `system_health` use.
- The core event bus (`internal/bus`, on [go-vein](https://github.com/igorrius/go-vein)): what happens is
  published once and every subscriber gets it. Messenger adapters publish group messages
  (`domain.GroupEvent`, subject `group.message.<messenger>.<chat>`) through `domain.GroupPublisher`;
  `DataService` publishes `domain.DataChanged` (`data.changed.<key>`) after the transaction commits
  (`storage.AfterCommit`). Subscribe in `cmd/homelander/main.go` with `bus.Subscribe(events, "<name>", handler)`:
  each subscriber gets its events one at a time, in order, on its own goroutine, so a slow one holds up
  nobody. Its queue holds 64 events; beyond that events are dropped and logged, and nothing survives a
  restart, so what must not be lost needs its own durable queue fed by a subscriber.
- Modules a model builds (`internal/modrt`, `internal/domain/module_*.go`; design in the modules spec,
  engine in ADR-0003): JavaScript run by QuickJS compiled to WASM on wazero, through `fastschema/qjs`.
  `modrt` is the sandbox: every instance mounts an empty directory, gets host API v1 from
  `internal/modrt/prelude.js` (the global `homelander`, `console` going to the module log), runs each
  call under a time limit (2 s; a timed-out instance is dead and is loaded again) and a QuickJS memory
  limit, and is dropped after a call that grew its WASM memory past four times that limit. The engine
  compiles once, on the first module it loads. `ModuleManifest` declares a module's events, the data it
  owns (`<code>.*`) and reads, the topics it publishes with their schemas, and its settings schema; every
  host call is checked against it (`internal/domain/module_host.go`). `ModuleRuntime` installs modules
  (table `installed_modules`), queues their events in `module_events` (fed by bus subscribers for
  `data.changed` and `group.message`, and by `bus.publish` and installs, upgrades and settings) and
  delivers them one at a time: one run is one transaction, so the event leaves the queue together with
  what the module wrote. A failed run is retried three times (5 s, 30 s, 2 min) and then fails for good;
  ten failed runs in a row pause the module and admins are told in the bot. Every event carries a hop
  count; past 8 it is dropped, which stops loops between modules. A module may also call another one's declared
  method (`modules.call`, `module_calls.go`): the method runs inside the caller's run, in a savepoint of its
  transaction (`storage.Nester`), so a failure undoes only the method and a failed caller undoes both. The module log (`module_log`, the
  newest 10 000 lines per module for up to 7 days) is masked (secret settings, e-mails, phones, tokens)
  before it is written; stdout gets only the module, event kind, duration and an error code. Module
  metrics are `homelander_module_*`, and a module's own `metric(name, …)` becomes `module_<code>_<name>`
  (a name ending in `_total` is a counter, others are gauges; at most 20 names and 50 label sets each).
  A model builds modules through MCP (`internal/mcpserver/module_tools.go`, guide `module_guide.md`):
  drafts live in `module_drafts`; `ModuleRuntime.TestDraft` (`module_sandbox.go`) runs one on a
  scenario with a fake clock, each event in a transaction that is rolled back after replaying the data
  writes of the events before it, with `kv` in memory and `bus.publish` only recorded. The proposal
  kind `module.install` installs the draft whose hash passed its last test; for an update its preview
  adds the permissions the new version gains and a line diff of the code (`module_diff.go`). Every
  installed version is kept in `module_versions` for `ModuleRuntime.Rollback`; an upgrade keeps the
  settings the new schema still accepts (`ModuleSettingsSchema.Keep`), on/off and `shadow` (new
  installs start with it on; `msg.send` then writes to every admin privately). Host API v1 also has
  `msg.send` (only to a destination setting's chat or topic, or a label setting's chats and topics, through the
  outbox, origin `module:<code>`; it returns a ref of its outbox rows, `o<id>.<id>…`, and `msg.delete(ref)` cancels
  the rows still pending and queues for each sent one a row with `OutMessage.DeleteOf`, which the worker turns into
  `SentDeleter.DeleteSent` with the `message_id` the sent row recorded; `msg.edit(ref, text)` rewrites the rows still
  pending (`OutboxRepo.ReplaceMsg`) and queues for each sent one a row with `OutMessage.Edit`; `msg.send`'s `silent`
  sets `OutMessage.Silent` (Telegram `disable_notification`) and `pin` sets `OutMessage.Pin` in chats; `msg.pin(ref)` queues
  an `OutMessage.Edit` row with `Pin` and no text (pin only), `msg.unpin(ref)` an `OutMessage.Unpin` row for the module's origin;
  the Telegram adapter deletes the "pinned a message" notice of the bot's own pins (`dropPinNotice`) when it gets one; `msg.delete_group(chat, message)` (manifest
  `messages.delete`) queues a row with `OutMessage.DeleteMessage` for anyone's message in an accepted group, such as
  a join notice (`group.message` kinds `member_joined`, `member_left`), refused in shadow mode and logged when the
  chat's recorded `CanDelete` is false; with manifest `members.admit` (`module_members.go`, #328) a module hears
  `chat.join_request` (the Telegram adapter asks for `chat_join_request` updates and calls `ModuleRuntime.OnJoinRequest`;
  the payload has the Homelander user id, never a messenger id; the request is kept in `chat_join_requests` until the person joins or a module decides it, and `OnCoreEvent(user.activated)` delivers it again with `again: true`, #389) and calls `chat.approve` / `chat.decline` / `chat.invite`
  through `ModuleRuntime.Admitters` (`domain.ChatAdmitter`, the Telegram `Bot`); `chat.invite` makes a one-person
  link for 7 days and queues the core's own private message with it; `UserService` and `AuthService` publish the core
  events `user.activated`, after an admin changes a person's residencies `user.premises_changed` (#336) and, when
  an account is disabled, marked moved out or erased (`UserService.MoveOut`, `Erase`, #394), `user.deactivated`, and when a
  duplicate account is merged into another (`UserService.Merge`, #497: `Users.MergeRecords` moves the person's rows,
  `TestMergeCoversUserColumns` makes every new column that names a user take a side; the preview is the same merge in
  `DB.DryRun`, a rolled-back savepoint) `user.merged` through
  `OnCoreEvent` (with `storage.AfterCommitCtx`: a hook that writes must not use the spent transaction's ctx);
  `chat.remove` (manifest `members.remove`, #394) takes a non-staff person out of a group through the admitter when it
  is also a `domain.ChatRemover` (Telegram `Bot.Kick`: a ban lifted at once), audited `module.member_removed`; an
  erased person's channels stay `ErasedAccountGrace` (24 h) so it still finds them, then `PrivacyService.Sweep`
  deletes them (`Channels.DeleteOfErasedBefore`); until then such a channel belongs to nobody for registration and
  the group join flow (`User.FreesAccount`, `knownAccount`): the person registers as new and the channel moves to them;
  `msg.tag_members(chat, message, templates, opts)` and `msg.tag_user(chat, user, templates, opts)` (manifest `messages.tag`, #329, #336)
  (`tag_members` takes whom to tag from the queued event's `Private` column (`groupEventPrivate`: the author with the `sender_tag`
  the message showed, or the members who joined), which `OnGroupEvent` fills only for modules with that permission and
  the module never sees; it resolves the resident and residency and queues a row with `OutMessage.TagMember`, which the
  worker turns into `MemberTagger.TagMember` (Telegram: `getChatMember` first, `setChatMemberTag` only for a member
  without a tag, or whose tag is `OutMessage.TagReplace`: the tag the core set for that module before, kept in
  `module_member_tags`)); with manifest `vehicles` (`vehicle_module.go`, #344) `vehicles.lookup` (`read`: owners as user
  and premise ids, audited) and `vehicles.call` (`call`: `VehicleService.CallFromModule`, the caller stored as
  `caller_module`, limits counted per module) through `ModuleRuntime.Vehicles`, `vehicles.normalize` for anyone, and
  `VehicleService` publishes `vehicle.added` / `changed` / `removed` / `call` through `OnCoreEvent` (listening to
  `bus:vehicle.*` needs `vehicles.read`); with manifest `requests` (`request_module.go`, #445) `requests.create`,
  `requests.comment`, `requests.transition` and `requests.get` work on the Requests module through `ModuleRuntime.Requests`,
  and `RequestService` publishes `request.*` through `OnCoreEvent` (a module does not hear what it caused: `actingModule`); with manifest `messages.private` (`module_private.go`, #312) `msg.send_premise` (the core resolves a premise's
  active residents with a messenger account, optionally by status code with powers of attorney, audits
  `module.premise_message` as module → premise, own limits 200 a run and 1000 an hour, shadow mode shows the first 10 of a run)
  and `msg.reply` (button events only: the presser's messenger and chat id sit in the queued event's `Private`,
  `buttonEventPrivate`); with manifest `stock.read` (`module_stock.go`, #313) `stock.houses`, `stock.premise` and `stock.premises` read the
  housing stock without people, and the `button` event carries the presser's premises and status codes (`callerPremises`, with
  powers of attorney); buttons with data come back as the `button` event through `ModuleRuntime.OnButton`,
  prefix `mod:`), `http.fetch` (`module_http.go`: https to the manifest's hosts, a direct client that
  dials public addresses only, the request's time paused out of the run's limit in `modrt`), `http.send`
  (`module_send.go`: an outgoing webhook saved in `module_sends` within the run's transaction and delivered
  by `runSends` beside `Run`, with retries, an optional HMAC signature and the attempts in the module's log), local network addresses
  (`module_local.go`: an admin's list in `settings` key `modules.local_network`; a URL whose host:port both it
  and the manifest list goes through a client that dials private addresses only, never loopback or link-local) and
  `schedule:<cron>` / `schedule:$<setting>` events (`module_schedule.go`, fired by `Run` once a minute,
  last minute kept in `module_schedules`). `msg.dm` writes only to holders of the module's own permissions (through a role); before that it was refused until modules could declare a
  personal-data purpose. `ModuleRuntime.Remove` (`module_remove.go`, also the proposal kind
  `module.remove`) deletes the module's row, which cascades to its kv, queue, log, versions and
  schedules; if it owned data, a `module_removals` row keeps that data hidden and its prefix reserved
  for `ModuleDataGrace` (30 days), after which `Prune` deletes it, unless `KeepData` makes it ownerless
  or a new install of the same code takes it back. The acceptance test of the whole flow is `TestMCPWeatherModule` with the sample
  weather module in `internal/samples` (Open-Meteo); the demo's agent builds and proposes the same module
  over MCP (`cmd/homelander/demo_agent.go`). Samples are never installed in a community. The panel's module page is
  `internal/httpapi/installed_modules.go` and `web/src/pages/admin/InstalledModulePage.tsx`; the data
  of an installed module that is off is hidden like a built-in module's (`ModuleService.InstalledOff`).
  Outside systems reach a module through `POST /api/v1/hooks/<module>/<hook>`
  (`internal/httpapi/service_accounts.go`, no session and no CSRF header): a service account's token
  (`hl_svc_…`, stored as a SHA-256 in `service_accounts`, `internal/domain/service_accounts.go`) with the
  scope `hook:<module>.<hook>`, a body checked against the manifest's webhook schema, then
  `ModuleRuntime.Webhook` queues `webhook:<hook>` with `{body, service}`. Admins manage the accounts in
  `web/src/pages/admin/ServiceAccountsPage.tsx`. The same tokens read `GET /api/v1/ext/data[/<key>]` and
  stream `GET /api/v1/ext/events` (`internal/httpapi/ext_api.go`, `internal/domain/ext_api.go`): a
  resident's personal token (`hl_usr_…`, a `service_accounts` row with `user_id`) reads public and
  residents items while `CanReadResidents` holds; a service account only its `read:<key>` and
  `topic:<topic>` scopes. Module topics with `"visibility": "residents"` go on the bus as
  `ModuleTopicEvent` after the run commits, into `EventHub`, which drops events for a slow stream.
- The feed (`internal/domain/feed_service.go`): a published post goes once to every chat or topic its
  labels reach (`Notifier.SendToLabels`, outbox origin `feed:<id>`), as a photo when it has an image
  (the outbox worker loads the asset at send time). The fake Telegram in `cmd/homelander` records
  photos as `[photo] <caption>`.
- Pinned messages (`internal/domain/pin.go`, table `pinned_messages`): when the outbox worker sends
  a row with `Pin` and the pin succeeds (or its answer never came), it records the message id under
  the row's origin. Only pinned messages are recorded. `Notifier.Unpin(origin)` queues one outbox row
  per place with `Msg.Unpin = origin`; the worker unpins that origin's pins in the row's place (not
  skipped in muted chats). Per-chat order in the outbox means an unpin queued behind a pending pin
  runs after it. Unpinned pins are removed 30 days later with the outbox clean-up.
- Important feed posts (`internal/domain/feed_pins.go`): an important post's copies start with ⚠️
  and are sent with `Pin`; `FeedPinTimer` (every minute) unpins posts whose `relevant_until` has
  come, as `ModuleActor("feed")`, and does nothing while the module is off.

## Personal data

- A module that collects personal data declares it in `ModuleDef.Purposes` (code, category, title,
  data kinds), calls `PrivacyService.Require(ctx, userID, purpose, locale)` where the data is first
  collected (it returns `*ConsentRequiredError`, a 409 `consent_required` with the purpose and the
  text's id), and sets `Purpose.OnWithdraw` to delete or anonymize its data.
- The rules are data (`internal/privacy`: packs in `internal/privacy/packs/<country>`, JSON rules
  and `text/template` Markdown texts). `privacy_rulesets`, `privacy_documents` and `consent_events`
  are versioned and append-only; a consent keeps its text's id and a copy of the rule.
- `RunSweeper` (hourly) expires consents and, after a rule's retention, runs `OnWithdraw` once for
  each withdrawn or expired consent (`consent_handled`).
- See [Personal data and consents](guide/privacy.md) for what admins and residents see.

## Reports

Reports (#132) are drawn on the server in pure Go, without a browser, so they fit a 0.5 GB service.

- **The model** is `domain.Report` (`internal/domain/report.go`): header data, KPIs, a donut, a ranking
  of sections, bars, grids of premises, a per-flat table and notes. Colours are not in it: cells and
  bars carry a **tone** (`done`, `pending`, `partial`, `none`, `accent`, `option-1`…`option-8`). There
  is no field for a name or a phone; a report is about premises. `domain.BuildGrid` lays premises out
  as the admin floor grid does (entrances left to right, floors top-down, a "no floor" row) and counts
  the legend; `domain.SortRanking` orders sections by share, then count.
- **The renderer** is `internal/report` (`github.com/tdewolff/canvas`, font Noto Sans in
  `internal/report/fonts`, OFL). `Renderer.PDF` draws A4 pages (summary, bars, grids, the table),
  `Renderer.PNG` the 1280 × 1280 card for chats (the grid of flats when the report has one of at most 120
  premises that fits readably — one block per house, side by side or stacked, floors without premises skipped — then
  the results bars and, with room, the ranking; otherwise the ranking and the bars) and `Renderer.SVG` the same card for pages, with text
  as outlines. Its own words (footer, page numbers, level, floor labels) are `report.*` in
  `locales/*.json`. One `Renderer` per server draws one report at a time: a render waits 3 s for the
  running one, then fails with `report.ErrBusy` (text `report.busy`); it stops after 20 s with
  `report.ErrTimeout`. `domain.WriteReportCSV` writes the table (BOM, CRLF, `;` and a decimal comma in
  Ukrainian, as every CSV through `domain.NewCSV`).
- **A module plugs in** with one function per report that turns its state into a `domain.Report` at a
  level (`domain.ReportOpen` for residents and chats, `domain.ReportClosed` for admins and the team).
  Everything a level may not show is left out there, and that function is tested field by field: the
  renderer draws whatever it is given. Texts in the model are already in the report's language
  (`Report.Lang`); amounts stay numbers (`domain.Amount`) so the PDF and the CSV each format them.
- **The poll report** is `PollService.Report` (`internal/domain/poll_report.go`), tested field by field
  in `poll_report_test.go`. Its sections come from `PollService.TurnoutBySection` (entrances where
  premises have one, else houses; community premises last). Closing a poll stores who could vote in
  `poll_eligible` (`PollRepo.KeepEligible`, `polls.eligible_kept`), and `PollService.EligibleAt` reads
  them back, so a closed poll's report does not drift when people move. HTTP:
  `GET /api/v1/admin/polls/{id}/report/{svg|pdf|png|csv}?level=open|closed&lang=` and
  `GET /api/v1/polls/{id}/report/pdf?lang=` for residents in scope (`PollService.InReportScope`).
  Renders go into a buffer, so `report.ErrBusy` / `ErrTimeout` answer 503 `report_busy` /
  `report_timeout`; closed-level downloads are audited as `report.exported`.
- **The project report** is `ProjectService.BuildReport` (`internal/domain/project_report.go`), tested in
  `project_report_test.go`: the collection report from `ProjectService.detail` (the status message's totals, with
  `stagesTarget` shared) plus `ContributionRepo.CountedPremises` / `PremiseMoney`, or the progress report when the
  collection is off. The open level folds small sections, hides a section's sum under three contributors and, while
  the hidden money would be one or two premises' (total − shown sums), the next smallest shown sum too. Who gets
  which level and file is `ProjectAccess.ReportLevels` / `ReportFormats` / `CanReport` (`project_perms.go`). HTTP:
  `GET /{id}/report/{svg|pdf|png|csv}?level=&lang=` under both `/api/v1/admin/projects` and `/api/v1/projects`
  (the cabinet as `CabinetUser`), one handler; the project DTO's `report` lists the levels and files. The web
  panel is the shared `components/ReportPanel.tsx` (polls use it too); `components/projects/ProjectReport.tsx` puts
  it in the admin tab and the cabinet's dialog. The PNG card shows the first four KPIs (`cardKPIs`); percentages in
  every report come from `domain.SharePercent`. `Report.Facts` (label–value lines) sit beside the donut on the card
  (under whatever else the right column has, when they fit) and after the donut in the PDF; `Donut.Plain` writes the
  legend in words only. The progress report uses both (samples `progress`, `progress-team`).
- **The register and coverage reports** are `CommunityReportService.Build(ctx, kind, level, lang)`
  (`internal/domain/community_report.go`, tested in `community_report_test.go`): the whole community's premises
  (`PremiseRepo.List`, active houses) with their counted residents, `PremiseRepo.PendingApplications` /
  `CountedPeople`, and while Property is on `PropertyRepo.PremiseStates` (today) and, for the closed register table,
  `ExportOwnerships` (verified owners and `sumOn`). The register needs Property (`ErrModuleOff` → 404
  `module_disabled`). The open level has counts, the donut and the ranking only; the closed adds grids and the table.
  HTTP: `GET /api/v1/admin/reports/{register|coverage}/{svg|pdf|png|csv}?level=&lang=` (admins only; residents get
  no community reports in the cabinet).
  Closed downloads are audited as `report.exported` on target `premises`. Web: `components/CommunityReports.tsx`
  (Housing stock → Reports tabs, Property → Report).
- **Cards in chats** are `domain.ReportCards` (`internal/domain/report_cards.go`, bot in `report_cards_bot.go`):
  `Post(ctx, kind, id, labels, pin, u, a)` builds the open report in the community's language, draws the PNG through
  `domain.ReportDrawer` (the renderer; busy or slow wraps `domain.ErrReportBusy`) and queues per chat place
  (`Notifier.LabelChatPlaces`, chats and topics only): an update of the report's row still waiting there, a media
  edit of the card recorded in `report_cards` (`OutMessage.Edit` + an image + `Resend`), or a new card. The picture
  is an outbox file (`outbox_files`, `OutMessage.ImageFileID`), shared by the posting's rows and dropped when the
  last pending one is done (`OutboxRepo.DropFileIfUnused`; strays after a day in `Notifier.Clean`). The worker
  sends a media edit through `domain.MediaEditor` (Telegram `editMessageMedia`) and, with `Resend`, a refused one
  (gone, too old) as a new message in the same row; the `OnSent("report:")` hook records the new id. Origins are
  `report:<kind>:<id>` (id 0 for the community reports); who may post is `ProjectAccess.CanPostReport` for
  projects, admins otherwise; audit `report.posted`. Captions: `ReportCards.CardMessage` (title, one line from the
  first KPI with an "of" or the subtitle, the strict leader of the ranking). Bot buttons are `rep:` (PDF, ask, post,
  cancel); `PollService` / `ProjectService.ReportButtons` put the row on the ballots, the poll's card and the
  project's card; `start=home` answers with a login link to My home. HTTP: `GET|POST
  /api/v1/admin/reports/{kind}/{id}/post` and `GET|POST /api/v1/projects/{id}/report/post` (cabinet); web
  `components/PostToChats.tsx`. `homelander demo --telegram-dump <dir>` writes what the offline Telegram is asked to
  send (JSON with the photos and documents beside it); `HOMELANDER_REPORTS_DUMP=<dir> go test ./cmd/homelander -run
  TestReportCardsEndToEnd` does the same for the bot's flow.
- **Reports through MCP** (`internal/mcpserver/report_tools.go`): `domain.ReportLibrary`
  (`internal/domain/report_library.go`) lists the reports there are now for an admin (`List`: open and closed polls,
  published projects, the register while Property is on, coverage; per level its files, `csv` only where the level has
  the per-flat table — `Poll.reportPerFlat` / `Project.reportTable`, which the builders use too) and builds any of them
  (`Build`). Tools: `report_list`, `report_data` (the `domain.Report` JSON; audited as `report.read` at both levels),
  `report_file` (the renderer's PDF as an embedded base64 resource, PNG as image content, SVG and CSV as text
  resources; closed level audited as `report.exported`; `ErrReportBusy` → the tool error `report_busy`), and the
  guide `report_guide.md` (resource `homelander://guide/report`, tool `report_guide`) that requires the "Powered by
  Homelander" credit on whatever the model makes. Tests: `internal/mcpserver/report_tools_test.go`.
- **Try it:** `go run ./cmd/homelander report demo --dir /tmp/reports` draws the samples of
  `internal/report/samples` (a poll, a collection, a 500-premise house, a person-mode poll, a poll over two houses, two progress reports) in UK and
  EN as PDF, PNG, SVG and CSV. The renderer's tests compare the SVG cards with golden files: after an
  intended change run `go test ./internal/report -update` and look at the demo's PNGs.

## Backups

Locally the service backs `./data/homelander.db` up into `./data/backups` once a day, and right
after the first start. `internal/backup` holds the snapshot, encryption, history and the scheduler;
`homelander backup` and `homelander restore` are the command line. To try a restore on a
throwaway copy (the restore needs the service stopped):

```bash
DATABASE_PATH=/tmp/hl/homelander.db ./homelander backup
DATABASE_PATH=/tmp/hl/homelander.db ./homelander restore --from /tmp/hl/backups/<file> --yes
```

S3 lives in `internal/backup/s3.go` (minio-go). Tests never touch the network: `internal/backup/s3fake`
is an in-memory S3 server. To try S3 by hand, run MinIO locally
(`docker run -p 9000:9000 minio/minio server /data`), create a bucket, and set `BACKUP_S3_ENDPOINT=http://localhost:9000`,
`BACKUP_S3_PATH_STYLE=path` and MinIO's keys.

Details: [backups.md](backups.md).

## Deploying on Railway

See [deploy-railway.md](deploy-railway.md): the infrastructure is a local, git-ignored
`.railway/railway.ts` made from `docs/railway.example.ts`; secrets are set in the Railway UI.

## Documentation site

The docs site is [VitePress](https://vitepress.dev) built from `docs/` itself; its config is
`docs/.vitepress/config.mts`. `make docs-dev` serves it with live reload, `make docs` builds it (a
dead link fails the build), and the Docs workflow publishes it to GitHub Pages on every merge to
`main`. `docs/superpowers/` is left out.

The build also writes `sitemap.xml` and gives every page a canonical link and, where an English page
has a Ukrainian copy, `hreflang` links between the two. `DOCS_URL` sets the public address they use
(default `https://igorrius.github.io/homelander-bot/`), together with `DOCS_BASE` for another host.
The Google Search Console verification tag is in the config's `head`.

The project's landing page and its slides are static pages outside VitePress:

- **Landing** (`/presentation/`): `docs/public/presentation/index.html` (English) and
  `docs/public/uk/presentation/index.html` (Ukrainian), with the shared `landing.css` and
  `landing.js` in `docs/public/presentation/`. It is the page to send people who might run
  Homelander. Screenshots follow the light or dark theme the visitor picks.
- **Slides** (`/presentation/slides/`): the deck for showing on a screen at a meeting,
  `docs/public/presentation/slides/index.html` and `docs/public/uk/presentation/slides/index.html`,
  with the shared `deck.css`, `deck.js` and the Railway QR code in `docs/public/presentation/slides/`.

Their screenshots are the docs' own, so `make screenshots` updates them too. A change to one language
goes into the other as well, and a new feature usually goes into both the landing and the slides.
VitePress's dev server does not open a folder's `index.html` by itself: in `make docs-dev`, open
`/homelander-bot/presentation/index.html`.

- User-facing pages have a Ukrainian copy under `docs/uk/` with the same path. Change both in the
  same pull request. Developer pages (this one, releasing, ADRs) are English only.
- Ukrainian headings keep the English anchor as a custom id (`## Відновлення {#restore}`), so
  `#anchor` links work in both languages.
- Bold UI labels match the locale files exactly.
- A new page goes into the sidebar of both languages in the config.
- The **?** button in the panel's and the cabinet's header opens the docs about the current screen.
  Its map is `web/src/lib/help.ts`: a new route there gets a rule, and `help.test.ts` fails until it
  does, or when a rule points at a page or anchor missing in either language. Renaming a heading
  that a rule points at means updating the rule.

### Screenshots

The pictures in the docs and the README come from a made-up community, never from a real one.
`./homelander demo` runs the service on a throwaway database filled with invented houses, people,
chats, posts, rules and penalties, with an offline Telegram, and prints the address and two session
cookies (an admin and a resident). It pretends to live at `https://homes.example.org`
(`--public-url` changes that), so the pictures show a public address and no "works only on this
computer" warning. `make screenshots` builds the binary, runs the demo once per
language and photographs the pages with Playwright in light and dark themes into
`docs/public/screenshots/<lang>/<name>-<theme>.webp`. It uses the installed Google Chrome; set
`PW_CHANNEL=` (empty) to use Playwright's own Chromium after `npx playwright install chromium`.

- Retake them when a pictured page changes. The list of pages is at the top of
  `scripts/screenshots.mjs`; the demo content is in `cmd/homelander/demo.go`, in both languages.
- In a page, a picture is two images, one per theme:
  `![Alt](/screenshots/en/admin-chats-light.webp){.shot .light-only}` and the same with `dark`.
  Add `.phone` for a phone-sized shot.

## Conventions

- Every feature or behaviour change updates the docs in the same pull request: the admin guide,
  configuration, bot commands, setup pages — whatever it touches — in English and in `docs/uk/`,
  and the README when the feature list or quick start changes. Docs are part of "done".
- Documentation, code comments and commit messages are in English, except the Ukrainian copies
  under `docs/uk/` and `README.uk.md`.
- No real addresses, phone numbers or community names anywhere in the repository, tests included.
  Use synthetic values such as `+380000000000`.
- Every user-facing text goes through the locale files: `locales/*.json` for the backend and bot,
  `web/src/locales/*.json` for the web app. Tests fail when the languages have different keys.
- An audit action is an `Act*` constant (`"area.what"`), never a string written in the audit call,
  and has a text under `audit.action` in every `web/src/locales/*.json`.
  `TestAuditActionsTranslated` (`internal/domain`) fails otherwise, and on a text with no constant.
- Database changes are new files in `internal/storage/sqlite/migrations/` named `NNNN_name.sql`;
  migrations only move forward.
- `main` is protected: work on a branch and open a pull request (squash merge).
- Workflow actions are pinned to a commit SHA with the version in a comment
  (`uses: actions/checkout@<sha> # v7.0.1`), never a tag: a tag can be moved to other code that
  then runs with our tokens. Dependabot opens one grouped pull request a week to update the pins.
