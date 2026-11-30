# Polls and Votes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A built-in `polls` module: admins create polls with who votes (houses + residency
statuses) and how votes count (apartment or person); residents vote in a private chat with the bot
through buttons that react and never double-act, or in the cabinet; house chats get a pinned
announcement edited with turnout and, at the end, a formatted results message; the site gets numbers
through `polls.list`.

**Architecture:** A domain `PollService` (lifecycle, eligibility, audit, data item) and a voting core
with a compare-and-set ballot `version`. The bot gets three general mechanisms that live in the core,
not in the module: editing a message (also through the outbox), HTML text with a button keyboard, and
routing of button presses / `/start` payloads / commands to handlers by prefix, with a "busy" edit
before the handler runs. The outbox hands sent message ids back to their origin through a hook, so
the module records its own messages. A one-minute timer closes due polls, sends reminders and does
the batched group edits.

**Tech Stack:** Go (domain services, SQLite STRICT tables, numbered migrations, gotgbot Telegram
adapter), React + Mantine 9 + TanStack Query, i18next (en/uk), VitePress docs (EN/UK), static HTML
presentation.

**Spec:** [`docs/superpowers/specs/2026-11-30-polls-and-votes-design.md`](../specs/2026-11-30-polls-and-votes-design.md)

## Global Constraints

- Module code `polls`, owner `module:polls`, data item `polls.list` (table, `VisResidents`, last 20
  polls with "show on site" on, newest first), on by default.
- Migration **`0017_polls.sql`** (one file for the status and all poll tables).
- New default status: code `registered`, names `{"uk":"Зареєстрований","en":"Registered"}`, sort
  order 3, `INSERT OR IGNORE`.
- Limits: question ≤ 300 chars, description ≤ 2000, own options 2–10 of ≤ 100 chars each,
  `ends_at` in the future and ≤ 90 days after publishing, "at most N" in 1..len(options).
- Standard option set = `["for","against"]` keys rendered through locales (`polls.option.for`,
  `polls.option.against`); **no abstain**.
- Outbox origin `poll:<id>`; callback data prefix `poll:`; deep link payload `poll_<id>`; command
  `/polls`. Callback data ≤ 64 bytes.
- Group announcement edits at most once per **30 s** per poll; reminder once, **24 h** before
  `ends_at`, only for polls longer than **48 h**; timer tick **1 min**.
- Results bars: **15 cells**, `█` filled / `░` empty, inside `<pre>`; percent of votes cast,
  rounded half up; filled cells = `round(15 × count / cast)`.
- Telegram poll texts use HTML parse mode; every admin-written string goes through
  `html.EscapeString`.
- Dates in poll texts are shown in `time.Local` as `02.01.2006 15:04 MST`; `time/tzdata` is embedded
  and `TZ` is documented (call, see Task 6).
- Validation error fields camelCase (`question`, `options`, `endsAt`, `statusIds`, `houseIds`,
  `maxChoices`, `threshold`), codes as elsewhere (`required`, `too_long`, `out_of_range`, `past`,
  `frozen`).
- Audit actions: `poll.created`, `poll.updated`, `poll.published`, `poll.extended`, `poll.closed`,
  `poll.cancelled`, `poll.deleted`, `poll.vote_cast`, `poll.vote_changed`; target `poll:<id>`.
- Every user-facing string in both `web/src/locales/{en,uk}.json` and `locales/{en,uk}.json`.
- Docs EN + UK, README feature list, both presentations, demo content and screenshots at 1280 and
  375 px, light and dark.

## Review Focus

1. **Two people of one flat press at the same moment** → exactly one vote is stored, the other gets
   "the flat's vote was just changed, change it?" with the fresh state. Test in Task 4.
2. **A button pressed on a ballot message after the poll closed, was cancelled, or after `/polls`
   sent a newer ballot** → nothing is written; the message turns into the current state (result
   card / "cancelled" / "old message, see the new one"). Test in Task 7.
3. **A poll option text with `<`, `&` or `</pre>`** → shown literally in every Telegram text, the
   results table still parses. Test in Task 6.
4. **The bot may send but not pin in a chat** → the announcement is still recorded, edited with
   turnout and gets "voting has ended" + results. Test in Task 7.
5. **The module is switched off while a poll runs, then on again after `ends_at`** → no presses act
   while off ("polls are off"), the poll closes on the first tick after it is on, results are posted
   once. Test in Task 8.

---

## File map

| File | Responsibility |
|---|---|
| `internal/storage/sqlite/migrations/0017_polls.sql` | `registered` status, poll tables |
| `internal/domain/poll.go` | Poll, option, ballot, history, message types; `PollRepo` |
| `internal/storage/sqlite/polls.go` | `Polls` repo |
| `internal/domain/messenger.go`, `outbox.go`, `outbox_worker.go`, `notifier.go` | Edit, HTML, keyboard, edit rows, sent-id hook |
| `internal/messenger/telegram/send.go`, `callbacks.go`, `buttons.go` (new), `telegram.go` | HTML, keyboard, Edit, button/start/command routing |
| `internal/domain/poll_service.go` | Def, CRUD, lifecycle, eligibility, data item, audit |
| `internal/domain/poll_vote.go` | ballots, cast with version, history |
| `internal/domain/poll_render.go` | announcement, ballot, results texts and keyboards |
| `internal/domain/poll_bot.go` | deliveries, button handler, `/start poll_<id>`, `/polls` |
| `internal/domain/poll_timer.go` | close due, reminders, batched edits |
| `internal/httpapi/polls.go` | admin + cabinet routes |
| `web/src/api/polls.ts`, `web/src/pages/admin/Poll*.tsx`, `web/src/pages/cabinet/Poll*.tsx` | web |
| `cmd/homelander/main.go`, `demo.go`, `polls_e2e_test.go` | wiring, demo, end-to-end |
| `docs/guide/polls.md`, `docs/uk/guide/polls.md`, presentations, README | docs |

---

### Task 1: Storage — migration, types, repo

**Files:**
- Create: `internal/storage/sqlite/migrations/0017_polls.sql`, `internal/domain/poll.go`,
  `internal/storage/sqlite/polls.go`, `internal/storage/sqlite/polls_test.go`
- Modify: `internal/domain/users_service.go` (`Repos.Polls`), `internal/storage/sqlite/repos.go`

**Interfaces:**
- Produces (domain, `poll.go`):
  - `type PollState string` — `PollDraft="draft"`, `PollOpen="open"`, `PollClosed="closed"`,
    `PollCancelled="cancelled"`.
  - `type CountMode string` — `CountApartment="apartment"`, `CountPerson="person"`.
  - `type RuleBase string` — `RuleOfEligible="eligible"`, `RuleOfCast="cast"`.
  - `type Poll struct { ID int64; Question, Description string; Standard bool; Options []PollOption;
    Multiple bool; MaxChoices int; HouseIDs, StatusIDs, LabelIDs []int64; Count CountMode;
    EndsAt time.Time; LiveResults, OpenVote, ShowOnSite bool; RuleOption *int; RulePercent int;
    RuleBase RuleBase; State PollState; PublishedAt, ClosedAt *time.Time; CancelReason string;
    Result *PollResult; Dirty bool; RemindedAt, EditedAt *time.Time; CreatedBy, UpdatedBy *int64;
    CreatedAt, UpdatedAt time.Time }` (`HouseIDs` empty = all houses).
  - `type PollOption struct { Index int; Text string }` (Index 0..9; standard options carry the key
    `for`/`against` in Text).
  - `type PollUnit struct { HouseID int64; Apartment int; UserID int64 }` — apartment mode sets
    House+Apartment, person mode sets UserID; `func (u PollUnit) Key() string` → `h<house>a<apt>` or
    `u<user>`; `ParsePollUnit(string) (PollUnit, error)`.
  - `type Ballot struct { PollID int64; Unit PollUnit; Mask uint16; CastBy int64; Via string;
    Version int; CastAt time.Time }` (Mask bit i = option i).
  - `type BallotChange struct { ID, PollID int64; Unit PollUnit; From, To uint16; By int64;
    Via string; At time.Time }`.
  - `type PollResult struct { Counts []int; Cast, Eligible int; Passed *bool }` (stored as JSON).
  - `type PollMessage struct { ID, PollID int64; Kind string /* "ballot"|"announcement" */;
    UserID *int64; Unit string; Messenger string; To Destination; MessageID string;
    Superseded bool; CreatedAt time.Time }`.
  - `type PollRepo interface { Create(ctx, *Poll) error; Update(ctx, *Poll) error;
    Get(ctx, id) (Poll, error); List(ctx, states []PollState, limit, offset int) ([]Poll, int, error);
    Due(ctx, now) ([]Poll, error) /* open, ends_at <= now */; Open(ctx) ([]Poll, error);
    Delete(ctx, id) error; Ballot(ctx, pollID int64, unit string) (Ballot, error);
    Ballots(ctx, pollID) ([]Ballot, error); PutBallot(ctx, b *Ballot, seenVersion int) error
    /* ErrConflict when the stored version != seenVersion; insert when seenVersion == 0 */;
    AddChange(ctx, *BallotChange) error; Changes(ctx, pollID int64, unit string) ([]BallotChange, error);
    AddMessage(ctx, *PollMessage) error; Messages(ctx, pollID int64, kind string) ([]PollMessage, error);
    SupersedeBallots(ctx, pollID, userID int64) error }`.
- Tables: `polls` (scalar fields + `options`, `houses`, `statuses`, `labels`, `result` as JSON TEXT
  with `json_valid` checks, like `feed_posts.labels`), `poll_ballots` (PK `poll_id, unit`),
  `poll_changes`, `poll_messages`. STRICT, `ON DELETE CASCADE` from `polls`.

- [ ] **Step 1: Write failing storage tests** in `polls_test.go`:
  `TestPollsRoundTrip` (create with options/houses/statuses/labels, get back equal),
  `TestPollsDue` (only open polls with `ends_at <= now`), `TestBallotVersion`
  (`PutBallot(seen=0)` inserts version 1; second `PutBallot(seen=0)` → `ErrConflict`;
  `PutBallot(seen=1)` → version 2), `TestRegisteredStatusSeeded` (exactly one `registered` status
  with the spec's names; executing the migration's status `INSERT OR IGNORE` statement a second
  time leaves one row and does not overwrite renamed names).
- [ ] **Step 2: Run** `go test ./internal/storage/sqlite -run 'Polls|Ballot|Registered'` — FAIL.
- [ ] **Step 3: Write the migration, the domain types and the repo** following `feed.go`
  (`Feed{DB}` + `var _ domain.PollRepo = Polls{}`, `mapErr`, `fmtTime`/`parseTime`). Add
  `Polls PollRepo` to `Repos` and `Polls: Polls{DB: db}` to `NewRepos`. `PollUnit.Key/Parse` tests
  go in `internal/domain/poll_test.go`.
- [ ] **Step 4: Run** `go test ./internal/storage/sqlite ./internal/domain -run 'Poll|Ballot|Registered'` — PASS.
- [ ] **Step 5: Commit** `Storage: polls tables and the Registered status`.

### Task 2: Messenger and outbox — edit, HTML, keyboard, sent-id hook

**Files:**
- Modify: `internal/domain/messenger.go`, `internal/domain/outbox.go`,
  `internal/domain/outbox_worker.go`, `internal/domain/notifier.go`,
  `internal/domain/fakemessenger_test.go`, `internal/domain/outbox_worker_test.go`

**Interfaces:**
- Produces:
  - `OutMessage.HTML bool` (text is Telegram-HTML), `OutMessage.Keyboard [][]LinkButton`
    (when non-nil it replaces `Buttons`; rows as given), `OutMessage.Edit string` (when set, the row
    edits that message id at `To` instead of sending).
  - `Messenger.Edit(ctx, to Destination, messageID string, m OutMessage) error` — `nil` also when
    the message is unchanged; `*SendError` otherwise (`SendPermanent` when the message is gone).
  - `OutboxWorker.OnSent(prefix string, fn func(ctx context.Context, it OutboxItem, sent SentMessage) error)`
    — called after a successful send (also a `SendSentWarning`) of a row whose origin starts with
    `prefix`, in the same place pins are recorded; an error is logged, not retried.
  - `Notifier.Edit(ctx, messenger string, to Destination, messageID string, m OutMessage, origin string) error`
    — queues an edit row (muted chats are **not** skipped, like unpin rows).

- [ ] **Step 1: Failing tests** in `outbox_worker_test.go`: `TestOutboxEditRow` (an `Edit` row calls
  `Messenger.Edit` with that id and the message, never `Send`), `TestOutboxOnSent` (hook gets the
  item and `SentMessage.ID` for `poll:1`, not for `feed:1`; also called on `SendSentWarning` from a
  failed pin), `TestOutboxEditGone` (permanent edit error → row failed, no retry loop).
- [ ] **Step 2: Run** `go test ./internal/domain -run Outbox` — FAIL.
- [ ] **Step 3: Implement**; extend `fakeMessenger` with `edits []edit` and a settable error.
- [ ] **Step 4: Run** `go test ./internal/domain` — PASS.
- [ ] **Step 5: Commit** `Outbox: edit rows, HTML and keyboards, sent-id hook`.

### Task 3: Telegram adapter — HTML, keyboard, Edit, routing of buttons, start payloads, commands

**Files:**
- Create: `internal/messenger/telegram/buttons.go`, `buttons_test.go`
- Modify: `send.go`, `send_test.go`, `callbacks.go`, `telegram.go` (`handlePrivate`, `SetCommands`
  menu), `telegram_test.go` (`fakeAPI`), `cmd/homelander/offline_telegram.go`

**Interfaces:**
- Consumes: Task 2's `OutMessage.HTML/Keyboard`, `Messenger.Edit`.
- Produces (domain, put in `internal/domain/messenger.go`):
  - `type ButtonReply struct { Toast string; Text string; HTML bool; Keyboard [][]LinkButton; Keep bool }`
    — `Keep` leaves the message as it is; otherwise the message becomes Text + Keyboard.
  - `type ButtonHandler interface { OnButton(ctx, messenger, fromExternalID, data string) (ButtonReply, error) }`
    — `ErrNotFound` = not mine.
  - `type StartHandler interface { OnStart(ctx, messenger, fromExternalID, chatID, payload string) (bool, error) }`
  - `type CommandHandler interface { OnCommand(ctx, messenger, fromExternalID, chatID string) (bool, error); InMenu(ctx) bool }`
- Produces (telegram): `(*Bot).HandleButtons(prefix string, h domain.ButtonHandler, busyKey string)`
  (busyKey: bot locale key shown while the handler runs, `""` = none),
  `(*Bot).HandleStart(prefix string, h domain.StartHandler)`,
  `(*Bot).HandleCommand(name string, h domain.CommandHandler)`, `(*Bot).Edit(...)` implementing
  `Messenger.Edit`.

- [ ] **Step 1: Failing tests**:
  - `send_test.go`: `TestSendHTML` (`ParseMode: "HTML"` only when `m.HTML`; the existing plain-text
    assertion stays for others), `TestSendKeyboardRows` (`Keyboard` 2×2 → two inline rows of two).
  - `buttons_test.go`: `TestButtonRouteBusyThenReply` (press `poll:x` → `EditMessageText` to the busy
    text with no markup, then `AnswerCallbackQuery`, then `EditMessageText` to the reply text with
    the reply keyboard, `ParseMode` HTML when `reply.HTML`); `TestButtonRouteKeep` (Keep → only the
    busy edit is reverted to the original text and keyboard); `TestButtonFallbackPenalties`
    (`pen:ban:1` still reaches `Callbacks.OnCallback` with today's behaviour);
    `TestStartPayloadRouted` (`/start poll_5` from a user → `OnStart(..., "poll_5")`; when it returns
    false or there is no handler → `askContact` as today); `TestCommandRouted` (`/polls` → handler;
    handler returns false → `bot.help`); `TestMenuIncludesHandledCommand` (`InMenu` true → `polls` in
    the private menu with `bot.commands.polls`).
  - `TestEditMessage`: `Edit` → `EditMessageText` with chat, id, text, markup, parse mode;
    "message is not modified" → nil; "message to edit not found" → `SendPermanent`.
- [ ] **Step 2: Run** `go test ./internal/messenger/telegram` — FAIL.
- [ ] **Step 3: Implement**; the routing lives in `buttons.go`; `handleCallback` tries prefix
  handlers first, then the old `Callbacks`. Add `bot.commands.polls`, `bot.busy.vote`
  ("⏳ Приймаю голос…" / "⏳ Accepting your vote…") to `locales/{uk,en}.json`.
- [ ] **Step 4: Run** `go test ./internal/messenger/telegram ./cmd/homelander` — PASS.
- [ ] **Step 5: Commit** `Telegram: HTML, keyboards, edits, routed buttons, start payloads and commands`.

### Task 4: Polls domain — module, lifecycle, eligibility, voting

**Files:**
- Create: `internal/domain/poll_service.go`, `internal/domain/poll_vote.go`,
  `internal/domain/poll_service_test.go`, `internal/domain/poll_vote_test.go`
- Modify: `internal/domain/audit.go` (`ActPoll*`, `PollTarget(id) = "poll:<id>"`)

**Interfaces:**
- Consumes: Task 1 repo and types.
- Produces:
  - `const PollsCode = "polls"; PollsListKey = "polls.list"; PollsListRows = 20`.
  - `type PollService struct { R Repos; Now Clock; Modules *ModuleService; Data *DataService;
    Notifier *Notifier; I18n Translator; DefaultLocale func(context.Context) string; PublicURL string;
    BotURL func() string }`.
  - `Def() ModuleDef` (DefaultEnabled true, Nav `{Key:"polls", Path:"/my/polls",
    LabelKey:"cabinet.nav.polls", Icon:"poll"}`, Ensure creates `polls.list`).
  - `type PollInput struct { Question, Description *string; Standard *bool; Options *[]string;
    Multiple *bool; MaxChoices *int; HouseIDs, StatusIDs, LabelIDs *[]int64; Count *CountMode;
    EndsAt *time.Time; LiveResults, OpenVote, ShowOnSite *bool; RuleOption, RulePercent *int;
    RuleBase *RuleBase }`.
  - `Create(ctx, PollInput, Actor) (Poll, error)`, `Update(ctx, id, PollInput, Actor) (Poll, error)`
    (draft: anything; open: `Description`, later `EndsAt`, and false→true of LiveResults/OpenVote/
    ShowOnSite only, else `ValidationError{field: "frozen"}`; extending audits `poll.extended`),
    `Publish(ctx, id, Actor) error`, `Close(ctx, id, Actor) error`, `Cancel(ctx, id, reason string, Actor) error`,
    `Delete(ctx, id, Actor) error` (drafts only), `Get`, `List(ctx, tab string, limit, offset)`.
  - `Eligible(ctx, p Poll, userID int64) ([]PollUnit, error)` — the units this user may vote for
    (none when not an active resident, or no residency in the poll's houses with the poll's statuses).
  - `EligibleUnits(ctx, p Poll) (int, error)` — denominator.
  - `Tally(ctx, p Poll) (PollResult, error)`; `Passed` only when a rule is set:
    `count[ruleOption]*100 >= rulePercent*base`, base = Eligible or Cast.
  - `type CastResult struct { Ballot Ballot; Changed bool; Conflict *Ballot }`.
  - `Cast(ctx, pollID int64, userID int64, unit PollUnit, mask uint16, seenVersion int, via string) (CastResult, error)`
    — checks module on, poll open, eligibility now, mask valid (single: one bit; multiple: 1..MaxChoices
    bits within options); same mask as stored → `Changed false`, nothing written; stored version ≠
    seenVersion → `Conflict` with the stored ballot, nothing written; otherwise `PutBallot`, history,
    audit `poll.vote_cast` (first) or `poll.vote_changed` (with from/to), `Dirty = true`. All in one
    `InTx`.
  - `MyBallots(ctx, pollID, userID int64) ([]UnitBallot, error)` with
    `type UnitBallot struct { Unit PollUnit; Label string /* "Flat 12, House A" */; Ballot *Ballot; CastByName string }`.
  - `Validation` on publish: houses/statuses/labels exist, options, endsAt future and ≤ 90 days,
    `RuleOption` only with single choice.
  - `refresh(ctx) error` rewrites `polls.list`: columns `id` (number), `question`, `state`,
    `ends_at`, `closed_at`, `count_mode` (text), `voted`, `eligible` (number), `results` (text: JSON
    array `[{"option","count","percent"}]`, empty unless closed or live). Called on publish, close,
    cancel and by the timer.
- [ ] **Step 1: Failing tests** (copy `feedEnv` into `pollEnv` with two houses, statuses owner /
  tenant / registered, users in flats):
  `TestPollDraftValidation`, `TestPollPublishFreezes` (open poll: options change → `frozen`;
  description and later `endsAt` ok; earlier `endsAt` → `out_of_range`; LiveResults true→false →
  `frozen`), `TestEligibleByHouseAndStatus` (tenant excluded when only owner ticked; other house
  excluded; inactive user excluded), `TestCastApartmentMode` (A casts For; B of the same flat with
  seenVersion 0 gets `Conflict{For by A}`; B with seenVersion 1 → changed, history has both,
  audit `poll.vote_changed`), `TestCastSameMaskNoop`, `TestCastPersonMode` (one vote per user even
  with two flats), `TestCastTwoFlats` (apartment mode: two units, two ballots),
  `TestCastClosedOrModuleOff` (→ `ErrConflict` / module-off error, nothing written),
  `TestCastMultipleMaxChoices`, `TestOpenVoteApartmentOnly` (open vote with person mode →
  `openVote: out_of_range`), `TestEligibilityAtVoteTime` (resident approved after publish can
  vote; residency removed → `ErrForbidden`, earlier ballot kept), `TestTallyRules` (eligible vs cast
  base, exact threshold passes), `TestPollsListRows` (no apartment or name in any cell; results
  empty while open without live results), `TestConcurrentCast` (two goroutines with seenVersion 0
  → exactly one stored, one `Conflict`).
- [ ] **Step 2: Run** `go test ./internal/domain -run 'Poll|Cast|Eligib|Tally'` — FAIL.
- [ ] **Step 3: Implement.** Every public method starts with `s.Modules.Require(ctx, PollsCode)`.
  Publishing only changes state here; deliveries come in Task 7 through a hook
  `s.onPublished func(ctx, Poll) error` set by the bot part (nil-safe).
- [ ] **Step 4: Run** `go test ./internal/domain` — PASS.
- [ ] **Step 5: Commit** `Polls: module, lifecycle, eligibility and voting`.

### Task 5: HTTP API — admin and cabinet

**Files:**
- Create: `internal/httpapi/polls.go`, `internal/httpapi/polls_test.go`
- Modify: `internal/httpapi/modules.go` (`registerPollsAdmin`), `cabinet.go` (`registerPollsCabinet`),
  `public.go` (`API.Polls *domain.PollService`).

**Interfaces:**
- Admin (all `RequireAdmin`): `GET|POST /api/v1/admin/polls` (`?tab=drafts|open|finished`),
  `GET|PATCH|DELETE /api/v1/admin/polls/{id}`, `POST /api/v1/admin/polls/{id}/publish`,
  `POST …/{id}/close`, `POST …/{id}/cancel` (`{"reason"}`), `GET …/{id}/ballots`
  (units, mask, who, when, history), `GET …/{id}/deliveries`, `GET …/{id}/export.csv`
  (`unit,vote,by,at`; option texts, not masks).
- Cabinet (`RequireUser`, residents): `GET /api/v1/polls` (`?tab=open|finished`, every published
  poll — spec §4 "who sees"), `GET /api/v1/polls/{id}` (rules, turnout, results only when allowed,
  `mine: UnitBallot[]`, `apartments: [{label, vote}]` only for an open vote), `POST /api/v1/polls/{id}/vote`
  (`{"unit":"h1a12","options":[0],"version":1}` → 200 with the new `UnitBallot`, 409 with
  `{"conflict": UnitBallot}`).
- JSON uses camelCase like the feed handlers; times RFC 3339 UTC.

- [ ] **Step 1: Failing tests**: admin CRUD + publish + frozen error shape; non-admin → 403;
  cabinet list for a tenant of another house includes the poll (everyone sees); results hidden while
  open without live results; `apartments` absent unless open vote; vote 409 body; module off → 404
  like the feed.
- [ ] **Step 2: Run** `go test ./internal/httpapi -run Poll` — FAIL.
- [ ] **Step 3: Implement** with `handlerCtx` helpers (`h.actor`, `h.fail`, `pathID`).
- [ ] **Step 4: Run** `go test ./internal/httpapi` — PASS.
- [ ] **Step 5: Commit** `API: polls for admins and the cabinet`.

### Task 6: Rendering — announcement, ballot, results

**Files:**
- Create: `internal/domain/poll_render.go`, `internal/domain/poll_render_test.go`
- Modify: `locales/{uk,en}.json` (`polls.*`), `cmd/homelander/main.go` (`import _ "time/tzdata"`)

**Interfaces:**
- Produces (pure functions, locale + `Translator` in):
  - `renderAnnouncement(tr, loc string, p Poll, voted, eligible int, res *PollResult, botURL string) OutMessage`
    — HTML, one URL button `🗳 <polls.vote>` → `<botURL>?start=poll_<id>`; after close/cancel the
    final text without buttons.
  - `renderBallot(tr, loc, p Poll, ub UnitBallot, mask uint16, step ballotStep) OutMessage` with
    `ballotStep` = `stepChoose|stepToggle|stepConfirm|stepAccepted|stepClosed|stepCancelled|stepStale`.
  - `renderResults(tr, loc, p Poll, r PollResult) OutMessage`.
  - `pollButton(op string, pollID int64, unit string, mask uint16, version int) string` →
    `poll:<op>:<id>:<unit>:<mask>:<version>`; ops `v` vote (single), `t` toggle, `d` done,
    `c` confirm change, `n` no, `u` choose unit, `e` change vote, `o` open a fresh ballot (from
    `/polls`). `parsePollButton`.
  - `pollTime(t time.Time) string` → `t.In(time.Local).Format("02.01.2006 15:04 MST")`.
- Locale keys under `polls.`: `option.for` ("За"/"For"), `option.against` ("Проти"/"Against"),
  `vote`, `who.<count mode>`, `until`, `turnout`, `ended`, `cancelled`, `results.title`,
  `results.decision.passed/failed`, `ballot.flat`, `ballot.accepted`, `ballot.change`,
  `ballot.alreadyVoted`, `ballot.confirm`, `ballot.yes`, `ballot.no`, `ballot.done`,
  `ballot.otherFlat`, `ballot.stale`, `ballot.closed`, `ballot.off`, `reminder`, `list.empty`,
  `list.title`.

- [ ] **Step 1: Failing golden tests**: results for 24/7 of 31 cast, 40 eligible →
  `For       ███████████░░░░  24 · 77%` and `Against   ███░░░░░░░░░░░░   7 · 23%` lines (pad the
  option column to the longest option, cut at 20 runes with `…` and list full texts above the
  table when cut); decision line only with a rule; option `a<b & </pre>` escaped everywhere;
  ballot step texts; button data ≤ 64 bytes for poll id 999999, unit `h9999a9999`, mask 1023,
  version 9999; `pollTime` in a fixed `time.Local` set by the test.
- [ ] **Step 2: Run** `go test ./internal/domain -run Render` — FAIL.
- [ ] **Step 3: Implement.** The `TZ` call: Telegram texts need local time; the system has no
  community time zone, so the process time zone (`TZ` env, tzdata embedded) is used — document it
  in Task 11.
- [ ] **Step 4: Run** `go test ./internal/domain -run 'Render|Poll'` — PASS.
- [ ] **Step 5: Commit** `Polls: Telegram texts and results`.

### Task 7: Polls in Telegram — deliveries, buttons, `/start`, `/polls`

**Files:**
- Create: `internal/domain/poll_bot.go`, `internal/domain/poll_bot_test.go`

**Interfaces:**
- Consumes: Tasks 2–6.
- Produces on `*PollService`:
  - `deliver(ctx, p Poll) error` (the `onPublished` hook): one ballot per eligible person
    (`Notifier.SendToUser`, origin `poll:<id>`, unit chooser first when they have two units),
    one pinned announcement per destination of `p.LabelIDs` (`Notifier.SendToLabels` with
    `Pin: true`).
  - `Sent(ctx, it OutboxItem, sent SentMessage) error` (the `OnSent` hook for prefix `poll:`) —
    records `PollMessage` (ballot when `it.UserID` set, else announcement).
  - `OnButton(ctx, messenger, fromExternalID, data string) (ButtonReply, error)` — maps the user
    through `R.Channels.GetByExternal`; dispatches ops; a press on a message that is not the newest
    ballot of that user for the poll → `stepStale`; poll closed/cancelled → final step; module off
    → `ballot.off` with no keyboard; `Cast` `Conflict` → `stepConfirm` with the stored ballot.
  - `OnStart(ctx, messenger, fromExternalID, chatID, payload string) (bool, error)` — `poll_<id>`
    from a linked eligible resident → `SupersedeBallots` + a fresh ballot; false otherwise.
  - `OnCommand(...)` for `/polls` — the open polls this person may vote in, one button each
    (`poll:o:<id>:…` opens a fresh ballot); `InMenu` = module on.
  - `finish(ctx, p Poll) error` — called by `Close`/`Cancel`: edits announcements to the final
    state (`Notifier.Edit`), unpins (`Notifier.Unpin("poll:<id>")`), posts the results (or the
    cancel notice) to the same label destinations, edits every non-superseded ballot to its final
    step.
- [ ] **Step 1: Failing tests** with `fakeMessenger`: publish → N ballots + pinned announcements,
  `Sent` records ids; flow ballot → press For → reply `stepAccepted`; second person of the flat →
  `stepConfirm` → Yes → changed; Yes with an outdated version → `stepConfirm` again with the new
  state; press on a superseded ballot → `stepStale`; after close → final result step and no write;
  pin failed in a chat (`SendSentWarning`) → announcement still recorded and edited on close;
  `/start poll_5` from a tenant on an owners-only poll → a "you cannot vote in this poll" reply,
  not a ballot; `/polls` lists only polls the person may vote in; close → one results message per
  destination, unpin rows queued once.
- [ ] **Step 2: Run** `go test ./internal/domain -run PollBot` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/domain` — PASS.
- [ ] **Step 5: Commit** `Polls: voting in the bot, announcements and results in the chats`.

### Task 8: Timer — closing, reminders, batched edits

**Files:**
- Create: `internal/domain/poll_timer.go`, `internal/domain/poll_timer_test.go`

**Interfaces:**
- Produces: `type PollTimer struct { S *PollService; Log *slog.Logger; Tick time.Duration }`,
  `NewPollTimer(s, log) *PollTimer` (Tick 1 min), `Run(ctx)`, `RunOnce(ctx) (int, error)`.
  `RunOnce` (nothing while the module is off): closes `Due` polls as `ModuleActor(PollsCode)`;
  reminds once (`RemindedAt`) open polls with `ends_at - 24h <= now`, published > 48 h before
  `ends_at`, to eligible people of units without a ballot; for `Dirty` polls with
  `EditedAt` older than 30 s, edits announcements whose text changed, clears `Dirty`, sets
  `EditedAt`, refreshes `polls.list`.
- [ ] **Step 1: Failing tests**: due poll closed once and results posted once across two ticks;
  module off past `ends_at` → nothing; on again → closed on next tick; reminder once, none for a
  47 h poll, none to a flat that voted; two votes 10 s apart → one edit; unchanged text → no edit.
- [ ] **Step 2: Run** `go test ./internal/domain -run PollTimer` — FAIL.
- [ ] **Step 3: Implement** in the `FeedPinTimer` shape.
- [ ] **Step 4: Run** `go test ./internal/domain` — PASS.
- [ ] **Step 5: Commit** `Polls: timer for closing, reminders and turnout edits`.

### Task 9: Wiring and end-to-end

**Files:**
- Modify: `cmd/homelander/main.go`
- Create: `cmd/homelander/polls_e2e_test.go`

- [ ] **Step 1: Failing e2e test** in the style of `feed_e2e_test.go` with `offlineTelegram`:
  admin creates and publishes an owners-only apartment-mode poll to the residents label; two owners
  of one flat vote through button presses (the second confirms the change); the group announcement
  is pinned and edited after the timer tick; admin closes; results message posted, announcement
  unpinned; `GET /api/v1/polls/{id}` shows the result.
- [ ] **Step 2: Run** `go test ./cmd/homelander -run Polls` — FAIL.
- [ ] **Step 3: Wire**: construct `PollService`, add `polls.Def()` to `modules.Defs`,
  `bot.HandleButtons("poll:", polls, "bot.busy.vote")`, `bot.HandleStart("poll_", polls)`,
  `bot.HandleCommand("polls", polls)`, `worker.OnSent("poll:", polls.Sent)`,
  `go domain.NewPollTimer(polls, log).Run(ctx)`, `API.Polls`, `modules.Changed` refreshes the menu
  for `PollsCode` too.
- [ ] **Step 4: Run** `make test` — PASS.
- [ ] **Step 5: Commit** `Polls: wiring and end-to-end test`.

### Task 10: Web — admin and cabinet

**Files:**
- Create: `web/src/api/polls.ts`; `web/src/pages/admin/PollsAdminPage.tsx`, `PollEditor.tsx`,
  `PollPage.tsx` (+ `*.test.tsx`); `web/src/pages/cabinet/PollsPage.tsx`, `PollPage.tsx`,
  `PollsHomeCard.tsx`, `Polls.test.tsx`
- Modify: `web/src/App.tsx` (routes `/admin/modules/polls`, `/admin/modules/polls/new`,
  `/admin/modules/polls/:id`, `/my/polls`, `/my/polls/:id`), `AdminLayout.tsx` (menu item under
  Community when `useModuleEnabled('polls')`), `web/src/cabinet/sections.ts` (`moduleIcons.poll`),
  `web/src/cabinet/homeCards.ts`, `web/src/lib/audit.ts`/`AuditTable.tsx` (`poll:` targets),
  `web/src/api/types.ts`, `web/src/test/fixtures.ts`, `web/src/locales/{uk,en}.json`
  (`modules.polls.*`, `admin.nav.polls`, `admin.polls.*`, `cabinet.nav.polls`, `cabinet.polls.*`,
  `audit.action.poll.*`).

**Interfaces:**
- `polls.ts` query keys `['admin','polls',…]`, `['cabinet','polls',…]`; hooks `usePolls(tab)`,
  `usePoll(id)`, `useCreatePoll`, `useUpdatePoll`, `usePublishPoll`, `useClosePoll`,
  `useCancelPoll`, `useDeletePoll`, `usePollBallots(id)`, `usePollDeliveries(id)`,
  `useCabinetPolls(tab)`, `useCabinetPoll(id)`, `useVote(id)` (409 → returns the conflict).

- [ ] **Step 1: Failing tests**: editor — standard set shows "For / Against" and no abstain;
  statuses are checkboxes from `useStatuses()` all ticked by default; fields frozen on an open poll;
  "End" in local time stored as UTC; cancel asks for a reason. Poll page — turnout per house,
  ballots table with history, CSV link, Telegram delivery counts (sent / queued / failed) as on a
  feed post. Cabinet — vote, conflict dialog "Flat 12 already voted:
  Against (Olena, …). Change to For?", results hidden while open without live results, per-flat
  list only for an open vote, home card lists unvoted open polls.
- [ ] **Step 2: Run** `cd web && npm test -- Poll` — FAIL.
- [ ] **Step 3: Implement** with the Feed pages' patterns (PageHeader actions, tabs, section cards,
  `ModuleOff`). `datetime-local` input as for "Relevant until"; no new npm dependency.
- [ ] **Step 4: Run** `cd web && npm test && npm run typecheck && npm run lint` — PASS.
- [ ] **Step 5: Check in the browser**: run the app, screenshot the admin list, editor, poll page
  and the cabinet poll at 1280 and 375 px next to the Feed pages; fix what looks off.
- [ ] **Step 6: Commit** `Web: polls in the admin panel and the cabinet`.

### Task 11: Docs, demo, screenshots, presentation

**Files:**
- Create: `docs/guide/polls.md`, `docs/uk/guide/polls.md`
- Modify: `docs/.vitepress/config.mts` (both sidebars after Penalties), `docs/guide/modules.md` and
  UK (table row + link), `docs/guide/cabinet.md`, `docs/guide/bot-commands.md`,
  `docs/guide/people.md` (the **Registered** status) and their UK copies, `docs/configuration.md`
  + UK + `.env.example` (`TZ`), `docs/deploy-docker.md` if it lists env, `README.md`,
  `README.uk.md`, `docs/public/presentation/index.html`, `docs/public/uk/presentation/index.html`,
  `cmd/homelander/demo.go` (both languages: one open poll with votes, one closed poll),
  `scripts/screenshots.mjs` (`admin-polls`, `admin-poll`, `cabinet-poll` desktop + phone)

- [ ] **Step 1: Write the guide** (EN, then UK with `{#slug}` anchors): what a poll is, who votes
  and how votes count, voting in the bot (busy → accepted, flat already voted), the pinned
  announcement and results, the cabinet, `polls.list`, what it is not (general meetings, #109).
  Bold UI labels exactly as in the locale files.
- [ ] **Step 2: Presentation**, both languages: slide 6 checklist gains "Polls and votes: only the
  right residents vote, a flat counts once, results pinned in the chat"; slide 12 (module catalog)
  — the polls are no longer "next": move that idea out of the "Building projects" card text
  ("discussion and voting" → "discussion, budget and collection") and keep the slide's 4 cards.
  Match the existing markup (`rise`, `--i`, icons from the sprite; add an `i-chart` use if needed).
- [ ] **Step 3: Demo + screenshots**: `make screenshots`, check the new pictures in both themes.
- [ ] **Step 4: Run** `npm run docs:build` (dead links fail it) — PASS.
- [ ] **Step 5: Commit** `Docs: polls and votes, presentation, screenshots`.

### Task 12: Final check

- [ ] **Step 1: Run** `make test && make lint && npm run docs:build` — all PASS.
- [ ] **Step 2: Manual check with the dev bot** (one command, per the owner's habit: a `run.sh`
  if anything needs secrets): publish to a test group, vote from two accounts of one flat, wait for
  the turnout edit, close, check the unpin and the results formatting on a phone.
- [ ] **Step 3: Open the PR(s)** with the spec and plan linked; the owner merges.
