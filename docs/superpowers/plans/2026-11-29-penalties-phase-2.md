# Penalties module, phase 2 (panel issuing and rules) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Admins cite chat rules in penalties, issue penalties from a dedicated panel page with a live preview,
change a penalty's end, cancel a waiting ban, list active penalties with `/penalties` in the bot, and switch
the notice to the person off; four phase-1 leftovers are fixed.

**Architecture:** Everything extends phase 1. `PenaltyService` gains a `Pages *SimplePageService` for rule
lookup, `Settings`, `ChangeEnd`, `ActiveToAdmin` and a preview renderer; the worker gains a two-step kick. The
HTTP layer adds issue/preview/search/rules/end/settings endpoints. The web adds an issue page, citation and
change-end on the penalty page, a settings tab and paging.

**Tech Stack:** Go, gotgbot v2.0.0-rc.37, SQLite, React + Mantine + react-query, react-i18next, vitest.

**Spec:** `docs/superpowers/specs/2026-11-29-penalties-phase-2-design.md` (approved 2026-11-29). Parent:
`docs/superpowers/specs/2026-11-29-penalties-module-design.md`. Phase 1 plan:
`docs/superpowers/plans/2026-11-29-penalties-phase-1.md`. Read the phase-2 spec first.

## Global Constraints

- No migration expected. If one turns out necessary it is `0014_<name>.sql` (another branch may also take 0014;
  whichever merges second renumbers).
- Rule tokens in commands match `^\d+(\.\d+)*$`; cited anchors are `pagemd` outline entries of kind `item` or
  `heading` whose id matches that regex.
- A stored citation is the **live** edition, at issue time, of a rules page of one of the penalty's chats (the
  chat's own page `RulesFor(chat, nil)` or one of its topic overrides). All three columns or none.
- Durations: minimum 5 minutes, units `m h d`, `forever`; quick durations setting: 1–6 items, never `forever`.
- Settings JSON: `{"notifyPerson": true, "quickDurations": ["1h","1d","7d"]}` (defaults when absent).
- Panel issues send **no** Telegram confirmation to the admin; chat commands keep theirs.
- The issuing admin cannot punish themselves (`person: "self"`); a chat admin target → `person: "chat_admin"`.
- `/penalties` lists at most **20** active penalties; not in the bot's command menu.
- Paging: 50 per page in the web; API `limit` ≤ 100.
- The bot never writes in groups. The person is never told who punished them.
- Texts through i18n (`web/src/locales/uk.json`, `en.json`; bot texts live there too), Ukrainian default. Docs
  in English. No real names, phones or chat ids in fixtures.
- New/changed admin pages: screenshots at 1280 and 375 px next to existing pages; nothing misaligned (owner:
  "щоб рівненько все було, щоб UX там не розповзався").

## Review Focus

1. **A rule number that exists in another chat's rules but not this one's** must be refused in this chat
   (`/warn 7.2` where only chat B's page has 7.2). Test `TestSinkRuleFromOtherChatRefused` in Task 3.
2. **Rules page edited between preview and issue** in the panel: the edition sent is no longer live → issue
   refused with `rule: invalid`, the form shows the error and reloads the picker. Test
   `TestIssueRuleStaleEdition` in Task 2, web test `shows rule error and refetches rules` in Task 9.
3. **Change end on a penalty with one chat already lifted**: only active rows change; the lifted row keeps its
   state and end. Test `TestChangeEndSkipsLiftedRows` in Task 6.
4. **Kick whose unban keeps failing with a retryable error past the action age limit**: keeps retrying, row
   stays `done`, no forever ban. Test `TestWorkerKickUnbanRetriesPastMaxAge` in Task 1.
5. **Panel issue where the person was never seen in any chat and is a registered user**: no chats ticked, the
   form cannot submit until one is picked; the server refuses `chats: required`. Web test
   `requires a chat` in Task 9.

---

## File structure

| File | Responsibility |
|---|---|
| `internal/domain/penalty_service.go` | Issue (rule, purge hours, self/chat-admin checks), ConfirmBan time reset, Lift via, ChangeEnd |
| `internal/domain/penalty_rules.go` (new) | rule lookup for a chat/topic, citation validation, rule pages for chats |
| `internal/domain/penalty_settings.go` (new) | `PenaltySettings`, read/save |
| `internal/domain/penalty_admin_bot.go` (new) | `/penalties` list, citation lines in bot texts, preview rendering |
| `internal/domain/penalty_command.go`, `penalty_sink.go` | rule token, rule resolution in chat |
| `internal/domain/penalty_worker.go` | two-step kick, notice with citation, notify off |
| `internal/domain/simple_page_read.go` | `ChatRulePages`, `LiveOutline` |
| `internal/messenger/telegram/telegram.go`, `callbacks.go` | `/penalties` routing |
| `internal/httpapi/penalties.go`, `penalties_issue.go` (new) | new endpoints, rule in DTOs, paging |
| `web/src/api/penalties.ts` | new hooks and types |
| `web/src/pages/admin/PenaltyIssuePage.tsx` (new), `PenaltyPreview.tsx` (new), `PenaltyEndModal.tsx` (new), `PenaltiesSettings.tsx` (new), `PenaltyRule.tsx` (new) | UI |
| `web/src/pages/admin/PenaltiesPage.tsx`, `PenaltyPage.tsx`, `PenaltyPersonPage.tsx`, `PenaltyTable.tsx`, `UserCardPage.tsx`, `App.tsx` | wiring, paging, entry points |

---

### Task 1: Phase-1 leftovers in the domain

**Files:**
- Modify: `internal/domain/penalty_service.go` (`ConfirmBan`, `Lift`), `internal/domain/penalty_sink.go` (callers),
  `internal/domain/penalty_worker.go` (`call`, `run` failure handling), `internal/messenger/telegram/moderate.go`
  only if `Kick` must stop unbanning, `internal/httpapi/penalties.go` (lift caller)
- Test: `internal/domain/penalty_service_test.go`, `penalty_worker_test.go`

**Interfaces:**
- Produces: `func (s *PenaltyService) Lift(ctx context.Context, penaltyID int64, chatID *int64, via string, a Actor) error`
  (`via` is `ViaTelegram` or `ViaPanel`; audit details carry `"via"`). `Moderator.Kick` is no longer called by the
  worker: a kick's `apply` calls `Ban(chat, user, nil)` then queues `OpLift` on the same row; `OpLift` on a kick row
  calls `Unban` and then `restrict` (restrictions still active are put back). `Kick` may stay on the interface.

- [ ] **Step 1: Tests.**
  - `TestConfirmBanStartsAtConfirmation`: `/ban 1d` at T, confirm at T+8m → `StartsAt == T+8m`, `EndsAt == T+8m+24h`,
    rows' `EndsAt` the same. `TestConfirmMuteInsteadStartsAtConfirmation`: same with `asMute`, kind `mute`.
    Forever ban stays `EndsAt == nil`.
  - `TestLiftAuditVia`: `Lift(..., ViaPanel, a)` → audit details `via == "panel"`; sink `/lift` and callback → `"telegram"`.
  - `TestWorkerKickTwoSteps`: kick apply → fake moderator saw `Ban(until nil)`, a pending `lift` action exists on the row;
    next round → `Unban`. `TestWorkerKickUnbanRetriesPastMaxAge`: `Unban` returns `ModRetry` for clock + 2×`MaxAge`
    → action still `pending`, row still `done`. `TestWorkerKickUnbanRefused`: `Unban` returns `ModRefused` → row
    `failed`, `LiftReason == "refused:unban"`, audit `penalty.failed` as module actor.
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'ConfirmBan|ConfirmMute|LiftAudit|WorkerKick'` — FAIL.
- [ ] **Step 3: Implement.** In `ConfirmBan`: `d := *p.EndsAt - p.StartsAt` (when set), `p.StartsAt = now`, `p.EndsAt = now+d`,
  rows' `EndsAt` likewise. In the worker's failure path, a kick row's `lift` action is exempt from `MaxAge` and its
  refusal marks the row `failed` (today only `OpApply` does). Update all `Lift` callers.
- [ ] **Step 4: Run** the same — PASS; `go test ./...` — PASS.
- [ ] **Step 5: Commit** `fix(penalties): confirmed bans start on confirmation, kick unban retries, via on lifts`.

### Task 2: Rule citations in the service

**Files:**
- Create: `internal/domain/penalty_rules.go`
- Modify: `internal/domain/simple_page_read.go`, `internal/domain/penalty_service.go` (`PenaltyService.Pages`,
  `IssueRequest`, `validate`, `Issue`), `cmd/homelander/main.go` (set `Pages`)
- Test: `internal/domain/penalty_rules_test.go`, `simple_page_read_test.go`

**Interfaces:**
- Produces (pages side):

```go
// ChatRulePages returns the pages that serve as rules in a chat: its own (RulesFor(chat, nil)) and its topic
// overrides, live and not deleted, deduplicated, own page first.
func (s *SimplePageService) ChatRulePages(ctx context.Context, chatID int64) ([]SimplePage, error)

// LiveOutline returns the live edition number, title (default locale) and outline of a page; ErrNotFound when none.
func (s *SimplePageService) LiveOutline(ctx context.Context, pageID int64) (edition int, title string, outline []pagemd.Anchor, err error)
```

- Produces (penalties side, `penalty_rules.go`):

```go
var RuleNumber = regexp.MustCompile(`^\d+(\.\d+)*$`)

// Citable reports whether an outline anchor may be cited: kind item or heading, id a RuleNumber.
func Citable(a pagemd.Anchor) bool

// RuleIn finds a rule number in the rules of a chat or topic (RulesFor(chat, topic)), live edition.
// ErrNotFound when the chat has no rules page (or Pages is nil/off); *ValidationError{"rule": "unknown"} when
// the number is not a citable anchor there.
func (s *PenaltyService) RuleIn(ctx context.Context, chatID int64, topicID *int64, number string) (PageRef, error)

// RulePage is a rules page offered for citation in some of the given chats.
type RulePage struct {
    PageID int64; Edition int; Title string
    ChatIDs []int64           // which of the asked chats it serves
    Items   []pagemd.Anchor   // citable anchors only, in page order
}
func (s *PenaltyService) RulePages(ctx context.Context, chatIDs []int64) ([]RulePage, error)

// Cite resolves a stored citation for display; nil ref → nil.
func (s *PenaltyService) Cite(ctx context.Context, p Penalty) (*ResolvedRef, error)
```

- `IssueRequest` gains `Rule *PageRef`, `PurgeHours int` (panel only: deletes the person's logged messages of the
  last N hours in each chat, 1–48), `CheckChatAdmin bool` (panel sets it). `Penalty` already has
  `RulesPageID *int64, RulesEdition *int, RulesAnchor string`.
- `PenaltyService` gains `Pages *SimplePageService` and `Moderators map[string]Moderator`.

- [ ] **Step 1: Tests.**
  - pages: `TestChatRulePages` (default page + one topic override → both, own first; deleted override page skipped;
    module off → empty). `TestLiveOutline` (draft-only page → ErrNotFound).
  - `TestCitable` table: `{item "3.1"}` true, `{heading "3"}` true, `{heading "shum"}` false.
  - `TestRuleIn`: chat with page having `3.1` → `PageRef{page, liveEdition, "3.1"}`; `9.9` → `rule: unknown`; chat
    without rules → ErrNotFound; topic override wins over chat page.
  - `TestIssueStoresRule` (columns set); `TestIssueRuleNotChatsPage` (page of no ticked chat → `rule: invalid`);
    `TestIssueRuleStaleEdition` (edition published, then a newer one published → `rule: invalid`);
    `TestIssueRuleSlugAnchor` (heading slug → `rule: invalid`).
  - `TestIssueRefusesSelf` (`person: self` when the target account is the issuer's linked channel).
  - `TestIssuePanelRefusesChatAdmin` (fake moderator `IsChatAdmin` true, `CheckChatAdmin` → `person: chat_admin`).
  - `TestIssuePurgeHours` (log has 3 messages of the person in chat A within 6 h and 1 older → one `delete` action
    with 3 ids on A's row; works with kind `warning` too — the delete is queued even for warnings when it comes
    from `PurgeHours`).
  - `TestRulePagesGrouped` (two chats, different pages → two `RulePage`s with their chat ids; same page → one).
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'ChatRulePages|LiveOutline|Citable|RuleIn|IssueStoresRule|IssueRule|IssueRefusesSelf|IssuePanelRefusesChatAdmin|IssuePurgeHours|RulePages'` — FAIL.
- [ ] **Step 3: Implement.** `validate` checks the rule (after chats are known), self, chat admin (one
  `IsChatAdmin` per chat, Telegram external ids). In `start`, the `warning` exception for deletes applies only to
  `DeleteMessageIDs` from a reply, not to `PurgeHours`.
- [ ] **Step 4: Run** — PASS; `go test ./...` — PASS.
- [ ] **Step 5: Commit** `feat(penalties): cite a rule of the chat's rules page`.

### Task 3: Rule argument in chat commands

**Files:**
- Modify: `internal/domain/penalty_command.go`, `internal/domain/penalty_sink.go`, `web/src/locales/{uk,en}.json`
  (`bot.penalty.error.rule_unknown`, `bot.penalty.error.no_rules`)
- Test: `penalty_command_test.go`, `penalty_sink_test.go`

**Interfaces:**
- Consumes: Task 2 `RuleNumber`, `RuleIn`.
- Produces: `Command.Rule string` (the number, "" when none).

- [ ] **Step 1: Tests.** Parser table: `/mute 24h 3.1 rude` → Rule "3.1", Note "rude"; `/mute 24h rude` → Rule "";
  `/warn 2.4` → Rule "2.4"; `/ban 3.1` → Forever, Rule "3.1"; `/ban 7d 5` → 7d, Rule "5"; `/purge 6 3.1` → Hours 6,
  Rule "3.1"; `/del 3.1` → Rule "3.1"; `/lift 3.1` → Rule "" and Note "" (lift takes no rule; extra words ignored);
  `/mute 24h 3.1.` → Rule "", Note "3.1." (trailing dot is not a number).
  Sink: `TestSinkMuteWithRule` (citation stored, topic from `ThreadID`); `TestSinkRuleUnknown` (command deleted,
  no penalty, admin gets `rule_unknown` with the number); `TestSinkNoRulesPage` (`no_rules`);
  `TestSinkRuleFromOtherChatRefused`.
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'ParseCommand|SinkMuteWithRule|SinkRule|SinkNoRules'` — FAIL.
- [ ] **Step 3: Implement.** Sink resolves the topic with `R.Topics.GetByExternal(chat.ID, e.ThreadID)` (missing →
  nil), calls `RuleIn`, maps ErrNotFound → `no_rules`, validation → `rule_unknown` (data `{"Rule": number}`).
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(penalties): rule number in chat commands`.

### Task 4: Module settings and the citation in bot texts

**Files:**
- Create: `internal/domain/penalty_settings.go`
- Modify: `internal/domain/penalty_service.go` (`start` skips `notify` when off), `penalty_worker.go` (`notify`
  adds the citation), `penalty_sink.go` (`confirmToAdmin` adds the citation), locales (`bot.penalty.rule`,
  `bot.penalty.ruleNoLink`, `bot.penalty.notice.*` and `bot.penalty.confirmed` gain `{{.Rule}}`)
- Test: `internal/domain/penalty_settings_test.go`, `penalty_notice_test.go`

**Interfaces:**
- Produces:

```go
type PenaltySettings struct {
    NotifyPerson   bool     `json:"notifyPerson"`
    QuickDurations []string `json:"quickDurations"`
}
var DefaultPenaltySettings = PenaltySettings{NotifyPerson: true, QuickDurations: []string{"1h", "1d", "7d"}}
func (s *PenaltyService) Settings(ctx context.Context) (PenaltySettings, error)       // defaults for missing fields
func (s *PenaltyService) SaveSettings(ctx context.Context, st PenaltySettings, a Actor) (PenaltySettings, error)
// RuleLine is the citation line of a bot text: "п. 3.1 — <text>\n<url>", without the URL for an admins-only page,
// "" for no citation.
func (s *PenaltyService) RuleLine(ctx context.Context, loc string, p Penalty, withText bool) (string, error)
```

- `SaveSettings` validation: `quickDurations` 1–6 items, each `ParseDuration` ok and not forever →
  `*ValidationError{"quickDurations": "invalid"}`; saved through `ModuleService.SaveSettings`.
- Notice: `RuleLine(withText=true)`; admin confirmation: `RuleLine(withText=false)` → "п. 3.1" + link.

- [ ] **Step 1: Tests.** `TestPenaltySettingsDefaults` (empty JSON → defaults); `TestPenaltySettingsValidate`
  (`[]`, 7 items, `"forever"`, `"3m"` → invalid); `TestNotifyOffQueuesNoNotice`; `TestNoticeHasRule` (text contains
  "п. 3.1", item text and URL with `?v=<edition>#3.1`); `TestNoticeRuleAdminsOnlyNoLink`; `TestConfirmationHasRule`;
  existing notice tests stay green (no rule → no extra line).
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'PenaltySettings|NotifyOff|NoticeHasRule|NoticeRule|ConfirmationHasRule|Notice|Confirmation'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(penalties): settings and rule citation in bot texts`.

### Task 5: `/penalties` in the private chat

**Files:**
- Create: `internal/domain/penalty_admin_bot.go`
- Modify: `internal/messenger/telegram/callbacks.go` (`Callbacks` gains a method), `telegram.go` (`handlePrivate`),
  locales (`bot.penalty.activeList`, `bot.penalty.activeItem`, `bot.penalty.activeMore`, `bot.penalty.activeNone`,
  `bot.penalty.button.liftName`), `docs/telegram-bot-setup.md`
- Test: `internal/domain/penalty_admin_bot_test.go`, `internal/messenger/telegram/callbacks_test.go`

**Interfaces:**
- Produces: `func (s *PenaltyService) ActiveToAdmin(ctx context.Context, messenger, fromExternalID string) error` —
  ErrForbidden for non-admins (the bot then answers `bot.help` as for unknown commands); otherwise queues one private
  message: up to 20 active penalties, newest first, each line person · kind · chats · until · rule number; one button
  per penalty `bot.penalty.button.liftName` with data `pen:lift:<id>`; beyond 20, `activeMore` with the count and
  `<PublicURL>/admin/modules/penalties`.
  Telegram: `Callbacks` gains `OnPenaltiesCommand(ctx, messenger, fromExternalID string) error`; `handlePrivate`
  routes `b.isCommand(m.Text, "penalties")` to it when callbacks are set.

- [ ] **Step 1: Tests.** `TestActiveToAdminLists` (3 active, 1 expired → 3 lines, 3 buttons); `TestActiveToAdminCaps`
  (25 → 20 buttons and "ще 5"); `TestActiveToAdminNone`; `TestActiveToAdminNonAdmin` (ErrForbidden, nothing queued);
  telegram `TestPrivatePenaltiesCommand` (routes to the fake; ErrForbidden → help text).
- [ ] **Step 2: Run** `go test ./internal/domain/ ./internal/messenger/telegram/ -run 'ActiveToAdmin|PrivatePenalties'` — FAIL.
- [ ] **Step 3: Implement**; add `/penalties` to the admin section of `docs/telegram-bot-setup.md`.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(bot): /penalties lists an admin's active penalties`.

### Task 6: Change a penalty's end

**Files:**
- Modify: `internal/domain/penalty_service.go`, `internal/domain/audit.go` (`ActPenaltyExtended = "penalty.extended"`)
- Test: `penalty_service_test.go`, `penalty_worker_test.go`

**Interfaces:**
- Produces: `func (s *PenaltyService) ChangeEnd(ctx context.Context, penaltyID int64, d *time.Duration, reason string, a Actor) (Penalty, error)`
  — `d` nil = forever; new end = now + d. Only kinds mute, no_media, ban; only `active` rows change; none active →
  `ErrConflict`; other kinds → `*ValidationError{"kind": "not_lasting"}`; `d < 5m` → `duration: invalid`. Queues
  `apply` per changed row; audit `penalty.extended` with `old_ends_at`, `new_ends_at`, `reason`, `via: panel`.
  `penalties.ends_at` unchanged. No notice to the person.

- [ ] **Step 1: Tests.** `TestChangeEndLater`, `TestChangeEndShorter`, `TestChangeEndForever`,
  `TestChangeEndSkipsLiftedRows`, `TestChangeEndWarningRefused`, `TestChangeEndAudit`;
  worker `TestWorkerReappliesNewEnd` (mute re-applied with the new `until`; ban → `Ban` with new until).
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'ChangeEnd|ReappliesNewEnd'` — FAIL.
- [ ] **Step 3: Implement.** Check the worker's ban `apply` path re-bans with the row's current `EndsAt`.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(penalties): change the end of an active penalty`.

### Task 7: Admin API

**Files:**
- Create: `internal/httpapi/penalties_issue.go`
- Modify: `internal/httpapi/penalties.go` (rule in DTOs, `noticeOff`, paging for person and user lists, lift via),
  `internal/domain/penalty_read.go` (`Person`/`ForUser` take limit/offset and return total), `penalty_admin_bot.go`
  (`Preview`), `penalty_read.go` (`SearchPeople`, `PersonChats`)
- Test: `internal/httpapi/penalties_test.go`, `internal/domain/penalty_read_test.go`

**Interfaces:**
- Consumes: Tasks 2, 4, 6.
- Produces (domain):

```go
type PersonHit struct{ Messenger, ExternalUserID, Name, Username string; UserID *int64; Flat string; ChatIDs []int64 }
func (s *PenaltyService) SearchPeople(ctx context.Context, q string, limit int) ([]PersonHit, error) // users with linked channel + seen members, dedup by (messenger, external id)
type PersonChat struct{ ChatID int64; Title, Kind string; Seen bool; DisabledReason string } // "chat_admin" "needs_supergroup" "no_restrict" "no_delete" ""
func (s *PenaltyService) PersonChats(ctx context.Context, messenger, externalUserID string, kind PenaltyKind) ([]PersonChat, error)
type Preview struct{ Notice *string; Warnings, Mutes int }
func (s *PenaltyService) Preview(ctx context.Context, req IssueRequest) (Preview, error) // notice nil when NotifyPerson is off
```

- Produces (HTTP, admin-only, module-off as today):
  - `GET /api/v1/admin/penalties/people?q=` → `{items: [{messenger, externalId, name, username, userId, flat, chatIds}]}`
  - `GET /api/v1/admin/penalties/people/{messenger}/{externalId}/chats?kind=` → `{items: [{chatId, title, kind, seen, disabledReason}]}`
  - `GET /api/v1/admin/penalties/rules?chatId=&chatId=` → `{pages: [{pageId, edition, title, chatIds, items: [{anchor, text, level, kind}]}]}`
  - `POST /api/v1/admin/penalties/preview` and `POST /api/v1/admin/penalties`, body
    `{kind, messenger, externalId, name, username, chatIds, duration?: string, rule?: {pageId, edition, anchor}, note?, purgeHours?}`
    → preview `{notice: string|null, recent: {warnings, mutes}}`; issue `201` + `penaltyDTO` (`via: panel`,
    `CheckChatAdmin: true`).
  - `POST /api/v1/admin/penalties/{id}/end` body `{duration: string, reason?}` (`"forever"` allowed) → `penaltyDTO`
  - `GET|PUT /api/v1/admin/penalties/settings` → `PenaltySettings` JSON
  - `penaltyDTO.rule: {pageId, edition, anchor, text, url, title, isCurrent, pageGone} | null`; detail
    `noticeOff: bool` (penalty has no notify action).
  - person and user endpoints accept `limit` (≤100, default 50) and `offset`, return `total`.

- [ ] **Step 1: Tests.** `TestPenaltyIssueFromPanel` (201, rule stored, no outbox row to the admin);
  `TestPenaltyIssueValidation` (`chats: required`, `rule: invalid`, `person: self` → 400 with fields);
  `TestPenaltyPreview` (notice text contains "п. 3.1"; settings off → null); `TestPenaltyPeopleSearch` (registered by
  name and phone, unregistered by @username, deduplicated); `TestPenaltyPersonChats` (basic group disabled for mute,
  chat admin disabled); `TestPenaltyRules`; `TestPenaltyChangeEnd`; `TestPenaltySettingsRoundTrip`;
  `TestPenaltyDTORule` (old edition → `isCurrent: false`); `TestPenaltyPersonPaging`; `TestUserPenaltiesPaging`;
  module off → module-off error for every new route; non-admin → 403.
- [ ] **Step 2: Run** `go test ./internal/httpapi/ ./internal/domain/ -run 'Penalt|SearchPeople|PersonChats|Preview'` — FAIL.
- [ ] **Step 3: Implement** in the style of `feed.go` / `penalties.go`; parse `duration` with `ParseDuration`.
- [ ] **Step 4: Run** — PASS; `go test ./... && go vet ./...` — PASS.
- [ ] **Step 5: Commit** `feat(api): issue, preview, rules, change end and settings for penalties`.

### Task 8: Web API hooks

**Files:**
- Modify: `web/src/api/penalties.ts`, `web/src/test/fixtures.ts`
- Test: covered by Tasks 9–10 page tests.

**Interfaces:**
- Produces: types `PenaltyRule`, `PersonHit`, `PersonChat`, `RulePage`, `PenaltySettings`, `IssueInput`,
  `PenaltyPreview`; `Penalty.rule: PenaltyRule | null`; `PenaltyDetail.noticeOff: boolean`. Hooks:
  `usePenalties(active, page)` (limit 50, offset), `usePenaltyPerson(m, ext, page)`, `useUserPenalties(id, enabled, page)`,
  `usePeopleSearch(q)` (enabled when `q.length >= 2`), `usePersonChats(m, ext, kind)`, `useRulePages(chatIds)`,
  `usePenaltyPreview(input)` (debounced 400 ms by the caller), `useIssuePenalty()`, `useChangePenaltyEnd()`,
  `usePenaltySettings()`, `useSavePenaltySettings()`. All mutations invalidate `['admin','penalties']`.

- [ ] **Step 1:** Add types, hooks and fixtures (`penaltyFixture` gains `rule: null`).
- [ ] **Step 2: Run** `cd web && npx tsc -b` — PASS.
- [ ] **Step 3: Commit** `feat(web): penalties API hooks for phase 2`.

### Task 9: Issue page

**Files:**
- Create: `web/src/pages/admin/PenaltyIssuePage.tsx`, `PenaltyPreview.tsx`, `DurationPicker.tsx` (chips from
  settings + "назавжди" + free field; reused by Task 10's modal)
- Modify: `web/src/App.tsx` (route `modules/penalties/new`), `PenaltiesPage.tsx` (header button `+ Видати`),
  `PenaltyPersonPage.tsx` and `UserCardPage.tsx` penalties tab (button "Видати покарання" →
  `/admin/modules/penalties/new?messenger=…&externalId=…`), locales `admin.penalties.issue.*`
- Test: `web/src/pages/admin/PenaltyIssuePage.test.tsx`

Layout (spec §5.1): `Grid` with `span={{ base: 12, md: 7 }}` form card and `span={{ base: 12, md: 5 }}` preview
card (`position: sticky; top: var(--mantine-spacing-md)` from `md`). All fields in one `Stack gap="md"` with labels
above inputs, full-width inputs; chats as a `Checkbox.Group` in a `SimpleGrid cols={{ base: 1, sm: 2 }}`; kind as a
`SegmentedControl fullWidth` on desktop and a `Select` below `sm` (five labels do not fit 375 px); the ban warning
an `Alert color="red"` directly under the kind; actions `Group justify="flex-end"` on desktop, full-width stacked
buttons below `sm`. Follow `FeedPostEditor` for `PageHeader`, `BackLink`, `ModuleGate`, error mapping.

- [ ] **Step 1: Tests.** `prefills person from the query`; `ticks chats where the person was seen`;
  `disables a chat-admin chat with its reason`; `hides duration for warning and kick`; `shows ban warning only for
  ban`; `rule picker groups by page when chats differ`; `rule picker disabled without rules`; `preview shows the
  notice text from the server`; `preview says notices are off`; `requires a chat`; `posts the issue and goes to the
  penalty page`; `shows rule error and refetches rules`.
- [ ] **Step 2: Run** `cd web && npx vitest run src/pages/admin/PenaltyIssuePage.test.tsx` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS; `npx tsc -b && npx vitest run` — PASS.
- [ ] **Step 5: Look at it.** Run the app with seeded data (two chats with different rules pages, one registered
  and one unregistered person); screenshot `/admin/modules/penalties/new` at 1280 and 375 px next to the feed post
  editor. Fix anything misaligned, overflowing or wrapping awkwardly before committing.
- [ ] **Step 6: Commit** `feat(web): issue a penalty from the panel with a live preview`.

### Task 10: Penalty page, settings tab, paging

**Files:**
- Create: `web/src/pages/admin/PenaltyEndModal.tsx`, `PenaltiesSettings.tsx`, `PenaltyRule.tsx` (citation block:
  "п. 3.1", item text, page title, link, badges `admin.penalties.rule.oldEdition` / `admin.penalties.rule.pageGone`)
- Modify: `PenaltyPage.tsx` (citation; "Змінити строк" for active lasting kinds; for `pending`: "Чекає
  підтвердження до HH:MM" + "Скасувати бан" → lift; `noticeOff` → "пояснення вимкнено"), `PenaltyTable.tsx`
  (rule column `п. 3.1` link; hidden below `sm` like other secondary columns), `PenaltiesPage.tsx` (tab
  `settings`, `Pagination` under Active and History), `PenaltyPersonPage.tsx`, `UserCardPage.tsx` (pagination),
  locales `admin.penalties.rule.*`, `admin.penalties.end.*`, `admin.penalties.settings.*`, `admin.penalties.waitingBan`
- Test: `PenaltyPage.test.tsx`, `PenaltiesPage.test.tsx`, `PenaltiesSettings.test.tsx`, `PenaltyPersonPage.test.tsx`

- [ ] **Step 1: Tests.** penalty page: `shows the cited rule with link`, `marks an old edition`, `changes the end`
  (modal posts `{duration: '1d', reason}`), `hides change end for warnings and inactive penalties`, `cancels a
  waiting ban`, `says notices are off`. Settings: `saves notify and quick durations`, `rejects forever as a quick
  duration` (server 400 mapped to the field). Paging: `history pages by 50` (second page requests `offset=50`);
  person page paging.
- [ ] **Step 2: Run** `cd web && npx vitest run src/pages/admin/Penalt` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS; `npx tsc -b && npx vitest run && npx oxlint` — PASS.
- [ ] **Step 5: Look at it.** Screenshots at 1280 and 375 px: penalty page with a citation (current and old
  edition), the change-end modal, a waiting ban, the settings tab, History with pagination — next to the Feed and
  Users pages. Fix misalignment before committing.
- [ ] **Step 6: Commit** `feat(web): rule citation, change end, waiting ban, settings and paging`.

### Task 11: Whole check and PR

**Files:**
- Modify: `docs/telegram-bot-setup.md` (rule argument in commands, `/penalties`, panel issuing), parent spec §11
  (mark phase 2 done; note "change end on the same record" replaces "extend is a replace")

- [ ] **Step 1:** `go vet ./... && go test ./... && golangci-lint run && cd web && npx tsc -b && npx vitest run && npx oxlint && npm run build` — all PASS.
- [ ] **Step 2:** Commit `docs: penalties phase 2`; push the branch; open the PR into `main` with the summary,
  screenshots and "not tried in a real chat" note.

---

## Self-review notes

- Spec coverage: §4 citations → Tasks 2, 3, 4, 7, 10; §5 issue page → Tasks 2, 7, 8, 9; §6 change end → Tasks 6,
  7, 10; §7 waiting ban → Task 10 (existing `Lift`); §8 `/penalties` → Task 5; §9 settings → Tasks 4, 7, 10; §10
  leftovers → Task 1 (kick, confirm time, via) and Tasks 7, 10 (paging); §12 screenshots → Tasks 9, 10.
- Names checked across tasks: `Lift(…, via, a)`, `RuleIn`, `RulePages`, `Cite`, `RuleLine`, `ChangeEnd`,
  `ActiveToAdmin`, `SearchPeople`, `PersonChats`, `Preview`, `PenaltySettings`.
