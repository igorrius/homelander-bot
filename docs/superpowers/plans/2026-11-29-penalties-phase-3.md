# Penalties module, phase 3 (appeals, cabinet, statistics) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A punished person can appeal a penalty from the bot's notice or from the cabinet. Admins get told
about it and accept or reject it in the panel, and the person gets the decision from the bot. The cabinet shows
a person's own penalties, and the module keeps anonymised monthly numbers in the data table `penalties.stats`.

**Architecture:** One new table, `penalty_appeals`, plus `penalties.annulled_at` (migration `0015`). A new
`PenaltyAppealRepo` and a new file `internal/domain/penalty_appeal.go` hold the appeal logic: whether a penalty
can be appealed, the bot's wait for the text, submitting from the cabinet, deciding, and the messages.
`internal/domain/penalty_stats.go` holds the "took effect" rule, shared by the 30-day counts and the stats
table. The Telegram adapter gets one new callback method for private text. The HTTP API adds admin routes for
appeals and two cabinet routes. The web app adds an Appeals tab, an appeal card on the penalty page, the new
settings, `/my/penalties` and a home card.

**Tech Stack:** Go, gotgbot v2.0.0-rc.37, SQLite (STRICT), React + Mantine + react-query, react-i18next,
vitest.

**Spec:** `docs/superpowers/specs/2026-11-29-penalties-phase-3-design.md` (approved 2026-11-29). Parent:
`docs/superpowers/specs/2026-11-29-penalties-module-design.md`. Phase 2 plan:
`docs/superpowers/plans/2026-11-29-penalties-phase-2.md`. Read the phase-3 spec first.

## Global Constraints

- Migration `0015_penalty_appeals.sql`, exactly the SQL in spec §7. No other schema change.
- **Appeal window:** 14 days from `created_at`, or any time while a row is `active`. Not appealable: a penalty
  that never took effect (see the next line), one already annulled, or one with a non-expired appeal.
- **Took effect** (one rule for appeals, the 30-day counts and stats): `ConfirmBy == nil` and at least one row
  in `active, expired, lifted, lifted_in_telegram, replaced, done`. Counted means it took effect and
  `AnnulledAt == nil`.
- The bot waits **30 minutes** for the text. The text is trimmed and must be **1–1000** runes; the answer too
  (1–1000 when rejecting, 0–1000 when accepting). In the admins' notice the text is cut to **500** runes.
- Cabinet list: at most **50** penalties, newest first. Home card: a penalty created in the last **90** days,
  or one still `active`, or an `open` appeal.
- Stats: the last **24** months (UTC, `YYYY-MM`), no more than **1000** rows; when over, the oldest months go
  first. Columns `month`, `kind`, `rules` (page slug or ""), `rule` (anchor or ""), `count`. Visibility
  **admins** when the table is created.
- Settings JSON gains `"appealsTo": "admins" | "labels"` (default `"admins"`) and `"appealLabelIds": []`.
  `"labels"` with no labels left → validation `appealLabelIds: required`.
- Outbox origins: `penalty-appeal:<penaltyID>` (to the person), `penalty-appeal-admins:<penaltyID>` (notices).
- Audit: `penalty.appealed`, `penalty.appeal_accepted`, `penalty.appeal_rejected`.
- The person is never told who punished them or who decided. The bot never writes in groups.
- Paging in the web: 50 per page; API `limit` ≤ 100 (reuse `pageOf`).
- Texts through i18n with Ukrainian as the default: web texts in `web/src/locales/{uk,en}.json`, bot texts in
  the repo-root `locales/{uk,en}.json`. Docs in English. No real names, phones or chat ids in fixtures.
- New or changed pages: screenshots at 1280 and 375 px next to the existing pages, with nothing misaligned
  (owner: «щоб рівненько все було, щоб UX там не розповзався»).

## Review Focus

1. **A person presses «Оскаржити» but then sends a command, a photo or nothing.** `/rules` still answers as
   today and the wait goes on. A photo gets the help text and the wait goes on. After 30 minutes the next text
   gets the help text, and the button works again. Tests: `TestAppealTextIgnoresCommands` and
   `TestAppealWaitExpires` in Task 4.
2. **Two linked accounts, or a text arriving in two chats at once.** A second waiting row for the same penalty
   must not break anything: the partial unique index makes the second `Create` return `ErrConflict`, which is
   treated as "already waiting". Test `TestStartAppealTwice` in Task 4.
3. **Appeal accepted for a mute in two chats, one of them already lifted by hand.** Only the active row becomes
   `lifted` with reason `appeal`. The other keeps its state. The penalty is annulled and leaves the stats. Test
   `TestAcceptAppealLiftsActiveRowsOnly` in Task 3.
4. **The labels chosen for notices were deleted.** The notice falls back to the admins and nothing errors. Test
   `TestAppealNoticeFallsBackToAdmins` in Task 3.
5. **The notice button is pressed after 14 days on an expired warning.** The answer is "can no longer be
   appealed", and nothing is created. The same press on a mute "forever" still works. Test
   `TestStartAppealWindow` in Task 4.

---

## File structure

| File | Responsibility |
|---|---|
| `internal/storage/sqlite/migrations/0015_penalty_appeals.sql` (new) | schema |
| `internal/storage/sqlite/penalties.go`, `penalty_appeals.go` (new), `repos.go` | `annulled_at`, appeal repo |
| `internal/domain/penalty.go` | `Penalty.AnnulledAt`, appeal types, repo interface, audit names |
| `internal/domain/penalty_stats.go` (new) | `TookEffect`, `Counted`, stats table ensure and refresh |
| `internal/domain/penalty_appeal.go` (new) | appealability, start/text/cabinet submit, decide, messages |
| `internal/domain/penalty_service.go`, `penalty_settings.go`, `penalty_worker.go`, `penalty_sink.go` | hooks, settings, notice button, callback route, expiry |
| `internal/messenger/telegram/callbacks.go`, `telegram.go` | private text routing |
| `cmd/homelander/main.go` | wiring `Data`, the worker hook |
| `internal/httpapi/penalties.go`, `penalties_appeals.go` (new), `penalties_cabinet.go` (new) | routes and DTOs |
| `web/src/api/penalties.ts`, `web/src/api/myPenalties.ts` (new) | types and hooks |
| `web/src/pages/admin/PenaltyAppeals.tsx` (new), `PenaltyAppealCard.tsx` (new) | Appeals tab, card on the penalty page |
| `web/src/pages/admin/PenaltiesPage.tsx`, `PenaltyPage.tsx`, `PenaltyTable.tsx`, `PenaltiesSettings.tsx` | wiring, annulled badge, settings |
| `web/src/pages/cabinet/MyPenaltiesPage.tsx` (new), `PenaltiesCard.tsx` (new), `web/src/cabinet/homeCards.ts`, `web/src/App.tsx` | cabinet |
| `web/src/lib/penalties.ts` | `showPenaltiesCard` |
| `docs/telegram-bot-setup.md` | appeals for admins |

---

### Task 1: Schema and storage

**Files:**
- Create: `internal/storage/sqlite/migrations/0015_penalty_appeals.sql`,
  `internal/storage/sqlite/penalty_appeals.go`
- Modify: `internal/domain/penalty.go`, `internal/domain/users_service.go` (`Repos.PenaltyAppeals`),
  `internal/storage/sqlite/penalties.go` (`penaltyColumns`, `scanPenalty`, `penaltyArgs`),
  `internal/storage/sqlite/repos.go`
- Test: `internal/storage/sqlite/penalties_test.go`, `internal/storage/sqlite/penalty_appeals_test.go` (new)

**Interfaces:**
- Produces, in `internal/domain/penalty.go`:
  ```go
  // Penalty gains:
  AnnulledAt *time.Time // set when an appeal was accepted

  type AppealState string
  const (AppealWaiting AppealState = "waiting"; AppealOpen = "open"; AppealAccepted = "accepted";
         AppealRejected = "rejected"; AppealExpired = "expired")
  type PenaltyAppeal struct {
      ID, PenaltyID int64
      Via           string // ViaTelegram | "cabinet" (const ViaCabinet = "cabinet")
      State         AppealState
      Text, Answer  string
      WaitingUntil  *time.Time
      DecidedBy     *int64
      DecidedAt     *time.Time
      CreatedAt     time.Time
  }
  type PenaltyAppealRepo interface {
      Create(ctx context.Context, a *PenaltyAppeal) error // ErrConflict: the penalty has a non-expired appeal
      Update(ctx context.Context, a *PenaltyAppeal) error
      // Of returns the penalty's non-expired appeal; ErrNotFound when none.
      Of(ctx context.Context, penaltyID int64) (PenaltyAppeal, error)
      // Waiting returns the newest waiting appeal of an account whose time has not passed; ErrNotFound when none.
      Waiting(ctx context.Context, messenger, externalUserID string, now time.Time) (PenaltyAppeal, error)
      // ExpireWaiting turns waiting appeals past their time into expired ones and returns how many.
      ExpireWaiting(ctx context.Context, now time.Time) (int, error)
      // List returns open and decided appeals: open first (oldest first), then decided (newest decision
      // first), with the total and the number of open ones.
      List(ctx context.Context, limit, offset int) (items []PenaltyAppeal, total, open int, err error)
  }
  const (ActPenaltyAppealed = "penalty.appealed"; ActPenaltyAppealAccepted = "penalty.appeal_accepted";
         ActPenaltyAppealRejected = "penalty.appeal_rejected")
  ```
- `Repos.PenaltyAppeals PenaltyAppealRepo`.

- [ ] **Step 1: Tests.**
  - `TestPenaltyAnnulledAtRoundTrip`: create, set `AnnulledAt`, `Update`, `Get` → equal (UTC, second precision as
    the other times).
  - `TestAppealOneAtATime`: `Create` waiting → ok; second `Create` for the same penalty → `ErrConflict`; set the
    first to `expired` → a new `Create` succeeds.
  - `TestAppealWaitingAndExpire`: waiting until T+30m → `Waiting(.., T+29m)` finds it by the penalty's
    messenger and external id, `Waiting(.., T+31m)` → `ErrNotFound`; `ExpireWaiting(T+31m)` → 1, state `expired`.
  - `TestAppealListOrder`: two open (created T1 < T2), two decided (decided D1 < D2), one waiting, one expired →
    order `open T1, open T2, decided D2, decided D1`, total 4, open 2; `limit 2 offset 2` → the decided pair.
  - Deleting a penalty cascades to its appeals (`PRAGMA foreign_keys` is on in this repo).
- [ ] **Step 2: Run** `go test ./internal/storage/sqlite/ -run 'Annulled|Appeal'`. Expected: FAIL (does not compile).
- [ ] **Step 3: Implement.** The migration from spec §7, verbatim. Repo: `Penalties` style (`collect`, `scanner`),
  times stored as RFC 3339 text like `penalties`. `Waiting` joins `penalties` on `penalty_id`. Map the unique
  index violation to `domain.ErrConflict` the same way other repos map constraint errors.
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): appeals table and annulled penalties (migration 0015)`.

### Task 2: "Took effect", the 30-day counts and `penalties.stats`

**Files:**
- Create: `internal/domain/penalty_stats.go`
- Modify: `internal/domain/penalty_service.go` (`PenaltyService.Data`, `Def`, `Issue`, `ConfirmBan`, `Recent`),
  `internal/domain/penalty_worker.go` (`OnFailed` hook), `cmd/homelander/main.go`
- Test: `internal/domain/penalty_stats_test.go` (new)

**Interfaces:**
- Consumes: `Penalty.AnnulledAt` (Task 1).
- Produces:
  ```go
  const PenaltyStatsKey = "penalties.stats"
  func TookEffect(p Penalty, rows []PenaltyChat) bool // see Global Constraints
  func Counted(p Penalty, rows []PenaltyChat) bool    // TookEffect && AnnulledAt == nil
  func (s *PenaltyService) RefreshStats(ctx context.Context) error // no-op when s.Data == nil
  // PenaltyService gains: Data *DataService
  // PenaltyWorker gains: OnFailed func(ctx context.Context) error // called after a round marked a row failed
  ```
  `Def()` gets `Ensure: s.ensureStats` (create the table with `VisAdmins`, then `RefreshStats`; nil-safe when
  `Data` is nil).

- [ ] **Step 1: Tests.** Use an env with a `DataService` (as the feed tests build one).
  - `TestTookEffect`: table-driven: a pending ban (`ConfirmBy` set) → false; all rows `cancelled` → false; all
    rows `failed` → false; one `failed` and one `active` → true; a warning `done` → true; an expired mute → true.
  - `TestRecentSkipsUncounted`: a warning, a warning annulled, a mute whose only row failed, a cancelled ban →
    `Recent` = 1 warning, 0 mutes.
  - `TestStatsTable`: Ensure creates `penalties.stats` with the five columns and visibility `admins`. Then two
    warnings citing `rules#3.1` in Nov, one mute with no citation in Nov, and one warning in Oct give rows
    `{2026-11, warning, rules, 3.1, 2}`, `{2026-11, mute, "", "", 1}`, `{2026-10, warning, …}`. Rows are ordered
    by month descending, then kind, rules and rule.
  - `TestStatsRefreshedOnIssueAndConfirm`: issue → the row is there; a `/ban` from the chat → not counted;
    `ConfirmBan` → counted.
  - `TestStatsRefreshedWhenWorkerFails`: the moderator refuses the apply → after `RunOnce` the mute is gone
    from the stats (main wires `OnFailed` to `RefreshStats`; the test sets it the same way).
  - `TestStatsWindowAndCap`: a penalty 25 months old is not counted. With more than 1000 groups, the oldest
    month is dropped whole until the rows fit: use a tiny cap through an unexported test hook, or create 1001
    distinct groups.
  - `TestStatsKeepsAdminVisibility`: an admin widens it to `residents`, Ensure runs again → still `residents`
    (`EnsureOwnedTable` keeps it; this pins that).
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'TookEffect|RecentSkips|Stats'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `RefreshStats` lists all penalties (`PenaltyFilter{}`) with their rows. It keeps
  those `Counted` with `CreatedAt` in the 24 calendar months up to this one (UTC). It groups them by month,
  kind, slug (`R.SimplePages.GetPage(*RulesPageID).Slug`, cached per id; "" when not found) and anchor. Then
  it sorts, caps by whole months and calls `ReplaceOwnedRows`. `Issue` and `ConfirmBan` call it inside their
  transaction (the stats never disagree with the penalties). In the worker, the failure branch reports to
  `OnFailed` after its transaction commits. Errors there are logged, not returned, so the queue keeps moving.
  `Recent` switches to views and `Counted`. Wire `penalties.Data = data` and
  `penaltyWorker.OnFailed = penalties.RefreshStats` in `main.go`. Note: `modules.EnsureAll` runs before that
  wiring today, so set `Data` in the `PenaltyService` literal.
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): penalties.stats data table and one counting rule`.

### Task 3: Appeals in the service (cabinet submit, decide, notices, settings)

**Files:**
- Create: `internal/domain/penalty_appeal.go`
- Modify: `internal/domain/penalty_settings.go`, `internal/domain/errors.go` (`ErrNotAppealable`),
  `internal/httpapi/errors.go` (409 `not_appealable`), `locales/uk.json`, `locales/en.json`
- Test: `internal/domain/penalty_appeal_test.go` (new)

**Interfaces:**
- Consumes: `TookEffect`, `RefreshStats` (Task 2), `PenaltyAppealRepo` (Task 1).
- Produces:
  ```go
  var ErrNotAppealable = errors.New("not appealable")
  const AppealWindow = 14 * 24 * time.Hour
  const AppealWait = 30 * time.Minute
  func PenaltyAppealOrigin(penaltyID int64) string       // "penalty-appeal:<id>"
  func PenaltyAppealAdminsOrigin(penaltyID int64) string // "penalty-appeal-admins:<id>"
  // Appealable: ok, and until = CreatedAt+AppealWindow when that is still ahead (nil when only "while active").
  func (s *PenaltyService) Appealable(ctx context.Context, v PenaltyView, now time.Time) (ok bool, until *time.Time, err error)
  func (s *PenaltyService) AppealFromCabinet(ctx context.Context, userID, penaltyID int64, text string) (PenaltyAppeal, error)
  func (s *PenaltyService) DecideAppeal(ctx context.Context, penaltyID int64, accept bool, answer string, a Actor) (PenaltyAppeal, error)
  // open turns a (new or waiting) appeal into an open one, audits it and notifies; shared with Task 4.
  func (s *PenaltyService) openAppeal(ctx context.Context, p Penalty, ap *PenaltyAppeal, via, text string) error
  // PenaltySettings gains: AppealsTo string `json:"appealsTo"`; AppealLabelIDs []int64 `json:"appealLabelIds"`
  ```
  `DefaultPenaltySettings.AppealsTo = "admins"`, `AppealLabelIDs = []int64{}`.

- [ ] **Step 1: Tests.**
  - `TestAppealable`: a warning at T is appealable until T+14d (`until` = T+14d) and not at T+14d+1s. A
    mute "forever" at T+20d is ok with `until == nil`. A failed-everywhere mute, an annulled one, a pending
    ban and one with an open appeal → false. One whose only appeal expired → true.
  - `TestAppealFromCabinet`: a user linked to `targetTG`: text "  unfair  " → appeal `open`, via `cabinet`,
    text `unfair`. Audit `penalty.appealed` with the user as actor and `via: cabinet`. Another user →
    `ErrNotFound`. Empty text → `ValidationError{text: required}`. 1001 runes → `text: too_long`. A second
    time → `ErrNotAppealable`. Over a `waiting` row → the same row becomes `open`, via `cabinet`.
  - `TestAppealNoticeToAdmins`: default settings, two active admins with linked accounts → two outbox rows
    with origin `penalty-appeal-admins:<id>`. Each has a URL button whose URL ends with
    `/admin/modules/penalties/<id>`, and the text holds the name snapshot and the appeal text cut to 500
    runes. An admin without a linked account is skipped.
  - `TestAppealNoticeToLabels`: settings `labels` with one label carried by an accepted chat → one row to that
    chat; no private rows.
  - `TestAppealNoticeFallsBackToAdmins`: the chosen label deleted after saving → private rows to the admins.
  - `TestAcceptAppealLiftsActiveRowsOnly`: a mute in yard and yard2. yard2 is lifted by hand first. Accept
    with answer "" → the yard row is `lifted` with `LiftReason "appeal"` and `LiftedBy` the admin, and an
    `OpLift` is queued. The yard2 row is unchanged. `AnnulledAt == now`. There is no `penalty.lifted` audit
    but there is `penalty.appeal_accepted` (`via: panel`). The stats row is gone. One outbox row with origin
    `penalty-appeal:<id>` goes to `targetTG`, and its text does not hold the admin's name.
  - `TestAcceptAppealOnDoneWarning`: accept → only the mark is set, no actions are queued, and no
    `ErrConflict`.
  - `TestRejectAppeal`: no answer → `answer: required`. With "rules are rules" → `rejected`, and the outbox
    text holds the answer. The audit has the answer. Deciding again → `ErrConflict`.
  - `TestAppealDecisionSentWhenNoticesOff`: `NotifyPerson` false → the decision is still queued.
  - `TestDecideNeedsAdmin`: a non-admin actor → `ErrForbidden`.
  - `TestAppealSettings`: save `labels` with `[label]` → kept. `labels` with `[]` →
    `appealLabelIds: required`. An unknown label → the `checkLabelIDs` error. `"other"` →
    `appealsTo: invalid`. Old settings JSON without the fields → defaults.
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'Appeal'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `AppealFromCabinet` checks that the penalty belongs to one of the user's linked
  channels (`R.Channels.ListByUser`), else `ErrNotFound`; a module that is off → `ErrModuleOff`.
  `openAppeal` sets the state, text and via, writes the audit (actor: the person's user when linked, else
  `penaltiesActor`) and then sends the notice:
  - `"labels"`: the label ids that still exist (`R.Labels.Get`), sent through `Notifier.SendToLabels`;
  - otherwise, or when none are left: `R.Users.List(UserFilter{IsAdmin: &true, Status: &active})`, then
    `Notifier.SendToUser`.

  Each admin's notice is written in their own locale (`adminLocale`); a label notice uses the site default.
  `DecideAppeal` runs in one transaction. For an accept, every `active` row becomes `lifted` (reason
  `appeal`) with an `OpLift` queued, `AnnulledAt` is set, the audit is written and `RefreshStats` runs. The
  decision text goes through `SendPrivate` with origin `PenaltyAppealOrigin`, in the site default locale.
  Then the worker is woken. Bot keys: `bot.penalty.appeal.toAdmins` (`Name`, `Kind`, `Chats`, `Text`),
  `bot.penalty.button.openPanel`, `bot.penalty.appeal.accepted` (`Kind`, `Answer`; the answer line is left
  out when it is empty) and `bot.penalty.appeal.rejected` (`Kind`, `Answer`), in `uk` and `en`.
  `SaveSettings` validates the new fields with `checkLabelIDs(ctx, s.R, "appealLabelIds", ids)`.
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): appeals from the cabinet, decisions and notices to admins`.

### Task 4: Appeals through the bot

**Files:**
- Modify: `internal/domain/penalty_appeal.go`, `internal/domain/penalty_sink.go` (`OnCallback`),
  `internal/domain/penalty_worker.go` (`notify` button, `RunOnce` expiry),
  `internal/messenger/telegram/callbacks.go`, `internal/messenger/telegram/telegram.go`,
  `locales/uk.json`, `locales/en.json`
- Test: `internal/domain/penalty_appeal_bot_test.go` (new), `internal/domain/penalty_worker_test.go`,
  `internal/messenger/telegram/telegram_test.go`

**Interfaces:**
- Consumes: `Appealable`, `openAppeal` (Task 3).
- Produces:
  ```go
  // StartAppeal handles a press of pen:appeal:<id>; it returns the key of a short answer to show
  // ("" = the prompt was sent as its own message).
  func (s *PenaltyService) StartAppeal(ctx context.Context, messenger, fromExternalID string, penaltyID int64) (string, error)
  // OnPrivateText takes a non-command private text as the text of a waiting appeal; false = not one.
  func (s *PenaltyService) OnPrivateText(ctx context.Context, messenger, fromExternalID, text string) (bool, error)
  // telegram.Callbacks gains: OnPrivateText(ctx, messenger, fromExternalID, text string) (bool, error)
  ```

- [ ] **Step 1: Tests.**
  - `TestNoticeHasAppealButton`: after the notify action the outbox row has one button with data
    `pen:appeal:<id>` and text from `bot.penalty.button.appeal`.
  - `TestStartAppeal`: called from `targetTG`, it returns "", a `waiting` row exists with
    `WaitingUntil == now+30m`, and one outbox row holds the `bot.penalty.appeal.prompt` text. When the call
    goes through `OnCallback` with data `pen:appeal:<id>` from a **non-admin** account, the result is the same
    and there is no `ErrForbidden`.
  - `TestStartAppealOtherAccount`: called from another account → `ErrNotFound`, nothing is created.
  - `TestStartAppealTwice`: a second press while waiting → "", the prompt is sent again and there is still one
    row. Pressing while `open` → `bot.penalty.appeal.already`.
  - `TestStartAppealWindow`: a warning pressed at T+15d → `bot.penalty.appeal.notAppealable`, nothing
    created. A forever mute pressed at T+60d → the prompt.
  - `TestAppealTextFromBot`: after pressing, `OnPrivateText("  please  ")` → true. The appeal is `open` via
    `telegram` with text `please`, and a `bot.penalty.appeal.received` row is queued along with the admins'
    notice. 1001 runes → true, `bot.penalty.appeal.tooLong` is sent and the appeal stays `waiting`.
  - `TestAppealTextIgnoresCommands`: while waiting, `OnPrivateText("/rules")` → false, still waiting.
  - `TestAppealWaitExpires`: the clock moves +31m, then `RunOnce` → the appeal is `expired`, and
    `OnPrivateText("hi")` → false. A new press → the prompt (a new row).
  - Telegram: `handlePrivate` with plain text calls `OnPrivateText`. When it returns true there is no help
    reply. When it returns false, or for a command, the behaviour is as today. A message with no text (a
    photo) does not call it.
- [ ] **Step 2: Run** `go test ./internal/domain/ ./internal/messenger/telegram/ -run 'Appeal|Notice|Private'`.
  Expected: FAIL.
- [ ] **Step 3: Implement.** In `OnCallback`, handle op `appeal` before `Issuer`: call `StartAppeal` and map its
  key to text in the site default locale. `StartAppeal` checks that the presser owns the penalty, then
  `Appealable`, then the existing appeal, and creates the `waiting` row (`ErrConflict` → treat as already
  waiting). It sends the prompt through `SendPrivate` with origin `PenaltyAppealOrigin`. The worker's `notify`
  adds the button. `RunOnce` calls `R.PenaltyAppeals.ExpireWaiting(now)` before the actions. In `handlePrivate`'s
  `default` branch, when `m.Text != ""` and does not start with `/` and the callbacks are set, call
  `OnPrivateText`; reply with help only when it returns false, or on an error (log it). New bot keys:
  `bot.penalty.button.appeal`, `bot.penalty.appeal.prompt`, `.tooLong`, `.received`, `.notAppealable`,
  `.already`, in `uk` and `en`.
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): appeal button under the notice and the bot's wait for the text`.

### Task 5: Admin API for appeals and settings

**Files:**
- Create: `internal/httpapi/penalties_appeals.go`
- Modify: `internal/httpapi/penalties.go` (DTOs, routes, settings), `internal/domain/penalty_appeal.go`
  (`Appeals` listing)
- Test: `internal/httpapi/penalties_test.go`

**Interfaces:**
- Consumes: `DecideAppeal`, `PenaltyAppealRepo.List` and the settings fields (Tasks 1 and 3).
- Produces (domain): `type AppealView struct { PenaltyAppeal; Penalty PenaltyView }` and
  `func (s *PenaltyService) Appeals(ctx context.Context, limit, offset int) ([]AppealView, int, int, error)`
  (items, total, open).
- Routes:
  - `GET /api/v1/admin/penalties/appeals?limit&offset` → `{items:[{appeal, penalty}], total, open}`.
  - `POST /api/v1/admin/penalties/{id}/appeal` with body `{accept: bool, answer: string}` → `appealDTO`.
  - `penaltyDTO` gains `annulledAt`. `penaltyDetailDTO` gains `appeal: appealDTO | null` with
    `{id, via, state, text, answer, createdAt, decidedAt, decidedBy: userRef|null, delivery: '' | 'pending' | 'sent' | 'failed'}`,
    where `delivery` is the last outbox row of `penalty-appeal:<id>` created after `decidedAt`. A `waiting`
    appeal is shown as `null`.
  - Settings GET and PUT carry `appealsTo` and `appealLabelIds`.

- [ ] **Step 1: Tests.** `TestAppealsAPI`: one open and one decided appeal → `GET` returns the open one first,
  `open: 1`. `POST` with `accept:false, answer:""` → 422 `fields.answer`. With accept → 200, and the detail
  then has `annulledAt` and `appeal.state == "accepted"`. A second `POST` → 409. A non-admin → 403. The module
  off → 404. `TestPenaltySettingsAppealFields`: a round-trip, and `labels` with `[]` → 422.
- [ ] **Step 2: Run** `go test ./internal/httpapi/ -run 'Appeal|PenaltySettings'`. Expected: FAIL.
- [ ] **Step 3: Implement** with `pageOf` for paging and the existing `penaltyDTO` builder for `penalty`.
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): admin API for appeals`.

### Task 6: Cabinet API

**Files:**
- Create: `internal/httpapi/penalties_cabinet.go`
- Modify: `internal/domain/penalty_appeal.go` (`Mine`), `internal/httpapi/cabinet.go` or wherever
  `registerFeedCabinet` is called (register the new routes)
- Test: `internal/httpapi/penalties_test.go`, `internal/domain/penalty_appeal_test.go`

**Interfaces:**
- Produces (domain):
  ```go
  type MyPenalty struct {
      PenaltyView
      Rule        *ResolvedRef // nil when none, or the rules page is admins-only (no leak of its text either)
      Appeal      *PenaltyAppeal // non-expired, not waiting
      Appealable  bool
      AppealUntil *time.Time
  }
  func (s *PenaltyService) Mine(ctx context.Context, userID int64) ([]MyPenalty, error) // ForUser(.., 50, 0)
  ```
- Routes (any signed-in user):
  - `GET /api/v1/me/penalties` → `{items:[{id, kind, state, annulled, chats:[{title, state, endsAt}], startsAt, endsAt, rule:{anchor,text,title,url}|null, note, appeal:{state, text, answer, createdAt, decidedAt}|null, appealable, appealUntil}]}`.
    No evidence, issuer, `liftedBy` or person ids.
  - `POST /api/v1/me/penalties/{id}/appeal` with body `{text}` → 201 and the item. Not yours → 404. Not
    appealable → 409 `not_appealable`. A bad text → 422.

- [ ] **Step 1: Tests.**
  - `TestMyPenaltiesAPI`: a resident linked to `targetTG` with a warning that cites an admins-only rules page
    → `rule == null`. With a public rules page → `rule.url` is set. The JSON has no `issuedBy`, `evidence` or
    `liftedBy`.
  - Another resident → empty items. A guest → 401. The module off → 404.
  - `POST` → 201. Again → 409 `not_appealable`. Someone else's penalty → 404.
- [ ] **Step 2: Run** `go test ./internal/httpapi/ ./internal/domain/ -run 'MyPenalties|Mine'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same tests, then `go test ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): cabinet API for own penalties and appeals`.

### Task 7: Admin web: Appeals tab, appeal card, annulled badge, settings

**Files:**
- Create: `web/src/pages/admin/PenaltyAppeals.tsx`, `web/src/pages/admin/PenaltyAppealCard.tsx`
- Modify: `web/src/api/penalties.ts`, `web/src/pages/admin/PenaltiesPage.tsx`, `PenaltyPage.tsx`,
  `PenaltyTable.tsx`, `PenaltiesSettings.tsx`, `web/src/locales/{uk,en}.json`
- Test: `web/src/pages/admin/PenaltiesPage.test.tsx`, `PenaltyPage.test.tsx`

**Interfaces:**
- Consumes: the Task 5 routes.
- Produces (TS): `PenaltyAppeal`, `AppealRow`, `Penalty.annulledAt: string | null`,
  `PenaltyDetail.appeal: PenaltyAppeal | null`, `PenaltySettings.appealsTo: 'admins' | 'labels'`,
  `appealLabelIds: number[]`; `useAppeals(page)`, `useDecideAppeal(penaltyId)`.

UI decisions (all at 1280 and 375 px; tidy, matching the existing tabs and cards):
- The tab `appeals` («Апеляції») sits between History and Settings, with a small badge showing the open count
  when it is above 0. The table columns are person, penalty (a kind badge and the chats), submitted, via and
  state; on narrow screens it turns into cards, as `PenaltyTable` does. A row opens the penalty page. Empty
  state: «Апеляцій немає».
- The card «Апеляція» on the penalty page goes under the summary card. It shows the text (pre-wrapped), when
  and via what, and the state badge. For an open appeal there is a `Textarea` «Відповідь людині» and two
  buttons, «Прийняти» (green) and «Відхилити» (red; disabled while the answer is empty). For a decided appeal
  it shows the answer, who decided and the delivery state, as the notice line does.
- The badge «Скасовано за апеляцією» shows in `PenaltyTable` and the penalty header when `annulledAt` is set.
- Settings: «Куди надсилати апеляції» as a `SegmentedControl` (Адмінам / Чатам з мітками). For labels there is
  a `MultiSelect` of labels with the hint «Позначте лише чат адміністраторів».

- [ ] **Step 1: Tests.**
  - `shows open appeals with a badge`: two items with `open: 1` → the tab label shows `1` and the rows render.
  - `rejects only with an answer`: «Відхилити» is disabled, type an answer, click → POST body
    `{accept:false, answer:"…"}`.
  - `accepts without an answer` → POST `{accept:true, answer:""}`, then the detail refetches.
  - `shows annulled badge`.
  - `saves appeal settings with labels`: choose labels and save → PUT has `appealsTo:"labels"` and the ids. A
    422 `appealLabelIds` shows under the field.
- [ ] **Step 2: Run** `cd web && npx vitest run src/pages/admin/Penalt`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, then `npm test`, `npm run lint` and `npm run build`. Expected: PASS, with no new
  lint warnings.
- [ ] **Step 5: Commit** `feat(penalties): appeals in the admin panel`.

### Task 8: Cabinet web: `/my/penalties` and the home card

**Files:**
- Create: `web/src/api/myPenalties.ts`, `web/src/pages/cabinet/MyPenaltiesPage.tsx`,
  `web/src/pages/cabinet/PenaltiesCard.tsx`
- Modify: `web/src/cabinet/homeCards.ts` (after `feed`), `web/src/App.tsx` (`/my/penalties`),
  `web/src/lib/penalties.ts`, `web/src/locales/{uk,en}.json`
- Test: `web/src/pages/cabinet/MyPenalties.test.tsx` (new), `web/src/lib/penalties.test.ts`

**Interfaces:**
- Consumes: the Task 6 routes.
- Produces: `useMyPenalties(enabled: boolean)`, `useSubmitAppeal(id)`,
  `showPenaltiesCard(items: MyPenalty[], now: Date): boolean` (90 days, active or an open appeal).

UI decisions:
- The page is titled «Мої покарання». Each penalty is one card: a kind badge, the chats, the period ("до …" or
  «назавжди»), the rule (number, text, a link when there is a URL) and the note. Then comes either the appeal
  block or the state of the existing appeal: «Апеляція на розгляді», «Прийнято» with the answer, or
  «Відхилено: …». The appeal block is a `Textarea` with a 1000-character counter, the hint «Можна оскаржити до
  <date>» (or «поки покарання діє») and the button «Оскаржити». Annulled penalties get a grey badge
  «Скасовано за апеляцією». Empty state: «Покарань немає».
- The home card follows the `FeedCard` header pattern (icon, title «Покарання», «Переглянути» link) and shows
  the latest one or two penalties as compact lines. It renders `null` when the module is off or
  `showPenaltiesCard` is false. No nav entry.

- [ ] **Step 1: Tests.**
  - `showPenaltiesCard`: one created 91 days ago and expired → false; 91 days ago but active → true; an open
    appeal → true; 10 days old → true.
  - `MyPenaltiesPage submits an appeal`: type and submit → POST `{text}`; after the refetch it shows «Апеляція
    на розгляді». A 409 shows «Цю кару вже не можна оскаржити» and refetches.
  - `hides appeal form when not appealable`.
  - `home card hidden when module off`, and `home card shows latest and link`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/pages/cabinet/MyPenalties src/lib/penalties`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same, then `npm test`, `npm run lint` and `npm run build`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(penalties): own penalties and appeals in the cabinet`.

### Task 9: Docs and screenshots

**Files:**
- Modify: `docs/telegram-bot-setup.md` (an appeals section: the button, the 30-minute wait, where notices go,
  labelling an admin chat), and the parent spec §11 (a one-line note that phase 3 is built)

- [ ] **Step 1:** Write the docs.
- [ ] **Step 2: Screenshots.** Run a local server with demo data (no real names or ids), as in phase 2: a
  throw-away harness kept out of git, on spare ports if 8080 or 5173 are taken. Take 1280 and 375 px shots of
  the Appeals tab, a penalty with an open appeal, one with a decided appeal, the settings tab, `/my/penalties`
  and the cabinet home with the card, next to the existing Active tab and feed card. Fix anything misaligned
  under Task 7 or 8's tests.
- [ ] **Step 3: Run** `go test ./...`, `go vet ./...` and `cd web && npm test && npm run lint && npm run build`.
  Expected: all PASS.
- [ ] **Step 4: Commit** `docs(penalties): appeals for admins`, and check that `git status` is clean, with no
  harness files.
