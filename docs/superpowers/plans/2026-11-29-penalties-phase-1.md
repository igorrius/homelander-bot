# Penalties module, phase 1 (core and Telegram) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Homelander admins can warn, mute, forbid media, delete, purge, kick and ban people by replying to a
message in a house chat; penalties expire by themselves, are recorded per chat, show in a new admin
section and on the user card, and the module's own actions appear in the audit log under the module.

**Architecture:** Our database is the source of truth. `PenaltyService` writes `penalties` +
`penalty_chats` rows and queues `penalty_actions`; `PenaltyWorker` carries them out through a
messenger-neutral `domain.Moderator` (implemented by the Telegram adapter), expires rows on time and
retries like the outbox. A new group sink (`PenaltySink`) keeps a 48-hour id log, records seen members and
turns reply commands into service calls. Private texts go through the existing outbox.

**Tech Stack:** Go 1.x, gotgbot v2.0.0-rc.37, SQLite (pure Go, STRICT tables), React + Mantine + react-query,
react-i18next, vitest.

**Spec:** `docs/superpowers/specs/2026-11-29-penalties-module-design.md` (approved 2026-11-29). Phase 1 is
§11 item 1. Read the spec first; this plan does not repeat its reasons.

## Global Constraints

- Module code `penalties`, `DefaultEnabled: false`, name/description keys `modules.penalties.name` /
  `modules.penalties.description`.
- Only an **active user with `IsAdmin` and a linked Telegram channel** may issue or lift penalties.
- The bot **never posts in groups**. It deletes commands and acts; everything it says goes to private chats.
- Durations: minimum **5 minutes**; units `m`, `h`, `d`; `forever`. Telegram `until_date` is sent only when
  30 s < duration ≤ 366 days, otherwise 0 (forever) and our worker lifts it.
- `deleteMessage(s)` only for messages younger than **48 hours**; `deleteMessages` takes **≤ 100** ids.
- Restrictions use `use_independent_chat_permissions = true`.
- Basic groups (`kind = group`): only `warn`, `del`, `purge`; `mute`, `media`, `kick`, `ban` are refused.
- `/ban` asks the issuing admin first (buttons "Ban" / "Mute instead"); the question expires after
  **10 minutes**.
- Who issued a penalty is never shown to the punished person.
- Evidence = text/caption, kind, date and chat of the replied message; no media files.
- The 48-hour log stores ids only, never text; rows older than 48 h are deleted.
- No rule argument in phase 1: everything after the duration is the note. Citation columns exist and stay
  NULL.
- Switching the module off stops new penalties, commands, the admin section and the group sink; the worker
  and `chat_member` reconcile keep running while any `penalty_chats` row is active.
- Every schema change is a new migration: `0012_penalties.sql`. The chat rules branch also uses 0012;
  whichever merges second renumbers.
- UI and bot texts through i18n, Ukrainian (`uk.json`) and English (`en.json`); docs in English.
- Public repo: no real names, phones or chat ids in fixtures.
- New admin pages: screenshots at 1280 px and 375 px next to existing pages before hand-over.

## Review Focus

1. **Overlapping penalties on expiry**: a `mute` ending while a `no_media` is still active must re-apply
   the media restriction, not free the person. Test in Task 5 (`TestEffectivePermissionsStack`) and Task 6
   (`TestWorkerExpiryKeepsOtherRestriction`).
2. **Partial failure across chats**: Telegram refuses in one chat (target is a chat admin) and succeeds in
   another; only that chat's row becomes `failed`. Test in Task 6 (`TestWorkerRefusedMarksOnlyThatChat`).
3. **Commands from non-admins and anonymous admins**: ignored, never acted on, never answered in the group.
   Test in Task 8 (`TestSinkIgnoresNonAdmin`, `TestSinkAnonymousAdmin`).
4. **Manual unmute in Telegram**: a `chat_member` change that frees a person we muted marks the row
   `lifted_in_telegram`; a change made by our own bot does not. Test in Task 10
   (`TestReconcileManualLift`, `TestReconcileIgnoresOwnBot`).
5. **Person never started the bot**: the notice fails with 403 and the penalty shows "not delivered"
   without retry storms or the chat being marked gone. Test in Task 9 (`TestNoticeUndeliverable`).

---

## File structure

| File | Responsibility |
|---|---|
| `internal/storage/sqlite/migrations/0012_penalties.sql` | audit actor_service, chat rights columns, penalty tables |
| `internal/domain/penalty.go` | types, states, kinds, repo interfaces, `Moderator` interface |
| `internal/domain/penalty_perms.go` | `Permissions`, effective permissions from active rows, duration parsing |
| `internal/domain/penalty_command.go` | pure parser of reply commands |
| `internal/domain/penalty_service.go` | issue / lift / replace / confirm ban, module `Def`, reconcile |
| `internal/domain/penalty_worker.go` | carries out actions, expiry, pruning |
| `internal/domain/penalty_sink.go` | group sink: id log, seen members, command dispatch |
| `internal/storage/sqlite/penalties.go` | `PenaltyRepo` |
| `internal/messenger/telegram/moderate.go` | `domain.Moderator` for Telegram, error classification |
| `internal/messenger/telegram/callbacks.go` | `callback_query` and `chat_member` handling |
| `internal/httpapi/penalties.go` | admin endpoints |
| `web/src/api/penalties.ts` | hooks and types |
| `web/src/pages/admin/PenaltiesPage.tsx`, `PenaltyPage.tsx`, `PenaltyPersonPage.tsx`, `PenaltyTable.tsx` | admin UI |

---

### Task 1: Module actor in the audit log (service accounts)

The spec's §10 describes a service account as a user row. `users.phone` is `NOT NULL UNIQUE` and `source`
has a CHECK, so a user row would need a table rebuild. Instead the actor is the **module code** in a new
audit column; the audit shows "Module «Penalties»". Same outcome for the owner (every actor visible), much
less risk. Record this in the spec §10 in this task's commit.

**Files:**
- Create: `internal/storage/sqlite/migrations/0012_penalties.sql` (first part)
- Modify: `internal/domain/audit.go`, `internal/domain/users_service.go` (`Actor`), `internal/storage/sqlite/audit.go`,
  `internal/httpapi/admin.go` (audit DTO near line 221), `web/src/pages/admin/AuditTable.tsx`, `web/src/api/types.ts`,
  `web/src/locales/{uk,en}.json`, spec §10
- Test: `internal/storage/sqlite/sqlite_test.go` (or a new `audit_test.go`), `internal/httpapi/admin_test.go`,
  `web/src/pages/admin/AuditPage.test.tsx`

**Interfaces:**
- Produces: `domain.Actor.Service string` (module code; empty for people); `domain.AuditEntry.ActorService string`;
  `domain.ModuleActor(code string) Actor` returns `Actor{Service: code}`; audit JSON field `actorService`.
  Every existing `audit(...)` helper that builds an `AuditEntry` from an `Actor` copies `a.Service`.

- [ ] **Step 1: Tests.** `TestAuditActorService`: `Add(AuditEntry{ActorService: "penalties", ...})` then `List`
  returns `ActorService == "penalties"` and `ActorUserID == nil`. HTTP test: `GET /api/v1/admin/audit` returns
  `"actorService":"penalties"`. Web test: a row with `actorService: 'penalties'` renders the text of
  `admin.audit.moduleActor` with the module's name ("Модуль «Покарання»").
- [ ] **Step 2: Run** `go test ./internal/storage/sqlite/ ./internal/httpapi/ -run 'Audit'` and `cd web && npx vitest run src/pages/admin/AuditPage.test.tsx` — FAIL.
- [ ] **Step 3: Implement.** Migration: `ALTER TABLE audit_log ADD COLUMN actor_service TEXT;`. Repo reads/writes it
  (NULL ↔ ""). `ModuleActor` in `module.go`. AuditTable: when `actorService` is set, show a robot icon
  (`IconRobot`) and `t('admin.audit.moduleActor', { name: t(modules.<code>.name) })`.
- [ ] **Step 4: Run** the same commands — PASS; then `go test ./...` and `cd web && npx vitest run` — PASS.
- [ ] **Step 5: Commit** `feat(audit): modules act under their own name in the audit log`.

### Task 2: Bot moderation rights

**Files:**
- Modify: `0012_penalties.sql` (append), `internal/domain/chat.go` (`BotRights`, `Chat`), `internal/domain/chat_service.go`
  (`BotAdded`, `BotRightsChanged` store them), `internal/storage/sqlite/chats.go`,
  `internal/messenger/telegram/chats.go` (`rights`), `internal/httpapi/chats.go` (chat DTO),
  `web/src/api/chats.ts`, `web/src/pages/admin/ChatsPage.tsx`, locales
- Test: `internal/messenger/telegram/chats_test.go`, `internal/domain/chat_service_test.go`,
  `web/src/pages/admin/ChatsPage.test.tsx`

**Interfaces:**
- Produces: `BotRights{Status string; CanSend, CanRestrict, CanDelete bool}`; `Chat.CanRestrict, Chat.CanDelete bool`;
  chat JSON `canRestrict`, `canDelete`.

- [ ] **Step 1: Tests.** `TestRightsModeration`: administrator with `CanRestrictMembers: true, CanDeleteMessages: false`
  → `CanRestrict true, CanDelete false`; `creator` → both true; `member` → both false.
  `TestBotRightsChangedStoresModeration` in chat_service_test. Web: with the penalties module on, a supergroup
  chat with `canRestrict: false` shows the `admin.chats.noModerationRights` warning; with the module off it does not.
- [ ] **Step 2: Run** `go test ./internal/messenger/telegram/ ./internal/domain/ -run 'Rights'` — FAIL.
- [ ] **Step 3: Implement.** Migration: `ALTER TABLE chats ADD COLUMN can_restrict INTEGER NOT NULL DEFAULT 0 CHECK (can_restrict IN (0,1));`
  and the same for `can_delete`. Existing chats get real values the next time Telegram reports the bot's
  membership; `fetchRights` already runs for new chats.
- [ ] **Step 4: Run** tests — PASS.
- [ ] **Step 5: Commit** `feat(chats): know whether the bot may restrict members and delete messages`.

### Task 3: Penalty records and repository

**Files:**
- Modify: `0012_penalties.sql` (append), `internal/domain/users_service.go` (`Repos.Penalties`), `internal/storage/sqlite/repos.go`
- Create: `internal/domain/penalty.go`, `internal/storage/sqlite/penalties.go`
- Test: `internal/storage/sqlite/penalties_test.go`

**Interfaces:**
- Produces (in `penalty.go`):

```go
type PenaltyKind string  // "warning" "mute" "no_media" "kick" "ban" "delete"
type PenaltyState string // "pending" "active" "expired" "lifted" "lifted_in_telegram" "replaced" "failed" "cancelled"

type Penalty struct {
    ID int64
    Kind PenaltyKind
    Messenger, ExternalUserID, NameSnapshot, UsernameSnapshot string
    StartsAt time.Time
    EndsAt *time.Time                // as issued; nil = forever or not timed
    RulesPageID *int64; RulesEdition *int; RulesAnchor string // NULL in phase 1
    Note string
    Evidence *Evidence
    IssuedBy int64; IssuedVia string // "telegram" | "panel"
    SourceChatID *int64; SourceMessageID string
    ConfirmBy *time.Time             // set while a /ban waits for the admin's answer
    CreatedAt time.Time
}
type Evidence struct{ Kind, Text string; At time.Time; ChatID int64; MessageID string }

type PenaltyChat struct {
    ID, PenaltyID, ChatID int64
    State PenaltyState
    EndsAt *time.Time
    LiftedBy *int64; LiftedAt *time.Time; LiftReason string // reason: "admin" "expired" "telegram" "replaced" "refused:<kind>"
}

type PenaltyAction struct {
    ID, PenaltyChatID int64
    Op string // "apply" "lift" "delete" "notify"
    MessageIDs []string        // for "delete"
    State OutboxState          // reuse pending/sent/failed
    Attempts int; NextAttemptAt time.Time; LastError string; CreatedAt time.Time
}

type SeenMember struct{ ChatID int64; Messenger, ExternalUserID, Name, Username string; LastSeenAt time.Time }

type PenaltyFilter struct{ Messenger, ExternalUserID string; ActiveOnly bool; Limit, Offset int }

type PenaltyRepo interface {
    Create(ctx context.Context, p *Penalty) error
    Get(ctx context.Context, id int64) (Penalty, error)
    Update(ctx context.Context, p *Penalty) error
    List(ctx context.Context, f PenaltyFilter) ([]Penalty, int, error) // newest first
    AddChat(ctx context.Context, c *PenaltyChat) error
    UpdateChat(ctx context.Context, c *PenaltyChat) error
    Chats(ctx context.Context, penaltyID int64) ([]PenaltyChat, error)
    // ActiveIn returns active rows of one person in one chat, with their penalties.
    ActiveIn(ctx context.Context, chatID int64, messenger, externalUserID string) ([]PenaltyChat, []Penalty, error)
    DueExpiries(ctx context.Context, now time.Time) ([]PenaltyChat, error)   // active rows with ends_at <= now
    DueConfirmations(ctx context.Context, now time.Time) ([]Penalty, error)   // confirm_by <= now and still pending
    AnyActive(ctx context.Context) (bool, error)
    AddAction(ctx context.Context, a *PenaltyAction) error
    UpdateAction(ctx context.Context, a *PenaltyAction) error
    DueActions(ctx context.Context, now time.Time, limit int) ([]PenaltyAction, error) // oldest first
    Actions(ctx context.Context, penaltyChatID int64) ([]PenaltyAction, error)
    LogMessage(ctx context.Context, chatID int64, messageID, threadID, fromExternalID string, at time.Time) error
    RecentMessages(ctx context.Context, chatID int64, fromExternalID string, since time.Time) ([]string, error)
    PruneMessages(ctx context.Context, before time.Time) (int, error)
    SeeMember(ctx context.Context, m SeenMember) error // upsert by (chat, messenger, external id)
    SeenMembers(ctx context.Context, messenger, externalUserID string) ([]SeenMember, error)
}
```

Penalty audit actions (`audit.go`): `ActPenaltyIssued = "penalty.issued"`, `ActPenaltyLifted = "penalty.lifted"`,
`ActPenaltyExpired = "penalty.expired"`, `ActPenaltyLiftedInTelegram = "penalty.lifted_in_telegram"`,
`ActPenaltyFailed = "penalty.failed"`, `ActPenaltyMessagesDeleted = "penalty.messages_deleted"`,
`ActPenaltyCancelled = "penalty.cancelled"`; `PenaltyTarget(id int64) string` → `"penalty:<id>"`.
(Appeal and extend actions arrive in later phases.)

- [ ] **Step 1: Tests** in `penalties_test.go`: `TestPenaltyRoundTrip` (all fields incl. evidence JSON and nil
  citation), `TestActiveIn` (only `active` rows of that person and chat), `TestDueExpiries` (ends_at ≤ now,
  active only, nil ends_at never due), `TestDueActionsOrder`, `TestRecentMessagesSince`, `TestPruneMessages`
  (deletes rows older than the cutoff, returns count), `TestSeeMemberUpsert` (second call updates name and
  last_seen_at, no duplicate).
- [ ] **Step 2: Run** `go test ./internal/storage/sqlite/ -run 'Penalt|Recent|Prune|SeeMember'` — FAIL.
- [ ] **Step 3: Implement** the migration tables (`penalties`, `penalty_chats` with FK to `penalties` and `chats`,
  `penalty_actions` with FK to `penalty_chats`, `chat_recent_messages` with PK `(chat_id, message_id)` and an
  index on `(chat_id, from_external_id, at)`, `chat_members_seen` with PK `(chat_id, messenger, external_user_id)`;
  STRICT, CHECKs on kind/state/op like `0009`) and the repo in the style of `sqlite/feed.go`.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(storage): penalties, per-chat rows, action queue, recent message ids`.

### Task 4: Telegram moderator

**Files:**
- Modify: `internal/domain/penalty.go` (interface), `internal/messenger/telegram/telegram.go` (`API` gains methods)
- Create: `internal/messenger/telegram/moderate.go`
- Test: `internal/messenger/telegram/moderate_test.go` (extend the fake API in `telegram_test.go`)

**Interfaces:**
- Produces (domain):

```go
type Permissions struct{ Messages, Media, Other, Previews, Polls bool } // false = taken away
var AllPermissions = Permissions{true, true, true, true, true}

type ModerationErrorKind string // "retry" "refused" "no_rights" "chat_gone" "too_old" "permanent"
type ModerationError struct{ Kind ModerationErrorKind; RetryAfter time.Duration; Err error } // Error(), Unwrap()

type Moderator interface {
    Restrict(ctx context.Context, chatID, userID string, p Permissions, until *time.Time) error
    Ban(ctx context.Context, chatID, userID string, until *time.Time) error
    Unban(ctx context.Context, chatID, userID string) error  // only_if_banned = true
    Kick(ctx context.Context, chatID, userID string) error   // ban, then unban without only_if_banned
    Delete(ctx context.Context, chatID string, messageIDs []string) error // splits into batches of 100
    IsChatAdmin(ctx context.Context, chatID, userID string) (bool, error) // creator or administrator
}
```

- Telegram API interface gains `RestrictChatMember`, `BanChatMember`, `UnbanChatMember`, `DeleteMessages`,
  `AnswerCallbackQuery`, `EditMessageText` with gotgbot rc.37 signatures.
- `Permissions` → `gotgbot.ChatPermissions`: `Messages` → `CanSendMessages`; `Media` → all six `CanSend{Audios,Documents,Photos,Videos,VideoNotes,VoiceNotes}`;
  `Other` → `CanSendOtherMessages`; `Previews` → `CanAddWebPagePreviews`; `Polls` → `CanSendPolls`; other
  fields (`CanReactToMessages`, `CanInviteUsers`, …) stay **true** so a mute does not take more than the spec says.
- `until` → `UntilDate`: `nil` → 0; otherwise unix seconds if `30s < until-now ≤ 366d`, else 0.

- [ ] **Step 1: Tests.** `TestRestrictMapsPermissions` (mute = `Messages,Media,Other,Previews,Polls` false →
  all six media flags false, `UseIndependentChatPermissions` true); `TestUntilDate` (10 min → unix; 400 days → 0;
  nil → 0); `TestDeleteBatches` (250 ids → 3 calls of 100/100/50); `TestKickBansThenUnbans`;
  `TestClassifyModerationErrors`: "user is an administrator of the chat" / "can't remove chat owner" → `refused`;
  "not enough rights" → `no_rights`; 429 with retry_after → `retry` with RetryAfter; "chat not found"/"bot was kicked"
  → `chat_gone`; "message can't be deleted" → `too_old`.
- [ ] **Step 2: Run** `go test ./internal/messenger/telegram/ -run 'Restrict|UntilDate|Delete|Kick|Classify'` — FAIL.
- [ ] **Step 3: Implement** in `moderate.go`, reusing the error-text approach of `send.go`'s send error
  classification.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(telegram): restrict, ban, kick and delete for moderation`.

### Task 5: Penalty service and module registration

**Files:**
- Create: `internal/domain/penalty_perms.go`, `internal/domain/penalty_service.go`
- Modify: `cmd/homelander/main.go` (registry `modules.Defs = []domain.ModuleDef{feed.Def(), penalties.Def()}`),
  locales (`modules.penalties.*`)
- Test: `internal/domain/penalty_perms_test.go`, `internal/domain/penalty_service_test.go`

**Interfaces:**
- Consumes: Task 1 `ModuleActor`, Task 3 repo, Task 4 `Moderator` (via `Moderators map[string]Moderator`).
- Produces:

```go
const PenaltiesCode = "penalties"

func ParseDuration(s string) (d time.Duration, forever bool, err error) // "30m" "2h" "1d" "7d" "forever"; < 5m or unknown → *ValidationError{Fields: {"duration": "invalid"}}
func Effective(active []Penalty) Permissions // AND of every active row's restriction; kick/ban/warning/delete take nothing

type IssueRequest struct {
    Kind PenaltyKind
    Messenger, ExternalUserID, Name, Username string
    ChatIDs []int64           // phase 1: one chat from Telegram
    Duration *time.Duration   // nil = forever (ban) or not timed (warning, delete, kick)
    Note string
    Evidence *Evidence
    DeleteMessageIDs []string // the replied message, or purge ids
    SourceChatID *int64; SourceMessageID string
    Via string                // "telegram" | "panel"
}

type PenaltyService struct {
    R Repos; Now Clock; Modules *ModuleService; Notifier *Notifier; I18n Translator
    DefaultLocale func(ctx context.Context) string; PublicURL string
    Wake func() // wakes the worker; may be nil
}
func (s *PenaltyService) Def() ModuleDef
func (s *PenaltyService) Issue(ctx context.Context, req IssueRequest, a Actor) (Penalty, error)
func (s *PenaltyService) ConfirmBan(ctx context.Context, penaltyID int64, asMute bool, a Actor) (Penalty, error)
func (s *PenaltyService) Lift(ctx context.Context, penaltyID int64, chatID *int64, a Actor) error // nil chat = every active chat
func (s *PenaltyService) Recent(ctx context.Context, messenger, externalUserID string, days int) (warnings, mutes int, err error)
func (s *PenaltyService) Issuer(ctx context.Context, messenger, externalUserID string) (User, error) // ErrForbidden unless active admin with that linked channel
```

Rules the tests pin:
- `Issue` requires the module on (`ErrModuleOff`), an issuer that passes `Issuer`, chats that are accepted;
  basic group + `mute|no_media|kick|ban` → `*ValidationError{Fields: {"kind": "needs_supergroup"}}`.
- Same kind active for the same person and chat → old row `replaced` (lift reason `replaced`), new row active.
- `ban` from Telegram is created with `penalty_chats.state = pending` and `ConfirmBy = now+10m`, no actions queued.
  `ConfirmBan(asMute=false)` → rows active, `apply` actions queued; `asMute=true` → the penalty's kind becomes `mute`
  with the same duration. From the panel (later phase) a ban is issued directly.
- Each active row queues `apply` (except `warning`), plus `delete` when `DeleteMessageIDs` is set
  (`mute`, `no_media`, `kick`, `ban`, `delete` always delete the replied message; `warning` never), plus `notify`
  for the person once per penalty (to the first chat row).
- `Lift` marks rows `lifted` with `LiftedBy`, queues `lift`.
- Audit: `penalty.issued` with actor = the admin and `via` in details; details carry `user_id` when the account is
  linked; target `penalty:<id>`.

- [ ] **Step 1: Tests.** `TestParseDuration` (table: `30m`, `2h`, `1d`, `7d`, `forever`, `4m` → invalid, `abc` → invalid);
  `TestEffectivePermissionsStack` (`mute` + `no_media` → all false; only `no_media` → Messages true, Media/Other/Previews false;
  none → `AllPermissions`); `TestIssueRequiresModule`; `TestIssueRequiresHomelanderAdmin` (admin without linked channel,
  non-admin, disabled admin → `ErrForbidden`); `TestIssueBasicGroupRefusesMute`; `TestIssueReplacesSameKind`;
  `TestIssueStacksDifferentKinds`; `TestBanWaitsForConfirmation`; `TestConfirmBanAsMute`; `TestLiftOneChat` (two
  chats, lift one → other stays active); `TestIssueAudit` (actor, via, user_id when linked); `TestWarningQueuesNoApply`.
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'Duration|Effective|Issue|Ban|Lift|Warning'` — FAIL.
- [ ] **Step 3: Implement.** `Def()` returns `ModuleDef{Code: PenaltiesCode, NameKey: "modules.penalties.name",
  DescriptionKey: "modules.penalties.description", DefaultEnabled: false}` (no cabinet nav in phase 1, no `Ensure`).
  All writes in one `R.Tx.InTx`; call `Wake` after commit.
- [ ] **Step 4: Run** — PASS; `go test ./...` — PASS.
- [ ] **Step 5: Commit** `feat(domain): penalties service with per-chat rows and stacking`.

### Task 6: Penalty worker

**Files:**
- Create: `internal/domain/penalty_worker.go`
- Modify: `cmd/homelander/main.go` (start `go penaltyWorker.Run(ctx)` next to the outbox worker; `penalties.Wake = penaltyWorker.Wake`)
- Test: `internal/domain/penalty_worker_test.go` (a fake `Moderator` recording calls and returning scripted errors)

**Interfaces:**
- Consumes: Task 3 repo, Task 4 `Moderator`, Task 5 `Effective`.
- Produces: `type PenaltyWorker struct{ R Repos; Now Clock; Moderators map[string]Moderator; Notifier *Notifier; Log *slog.Logger; Tick, BackoffMin, BackoffMax time.Duration }`;
  `NewPenaltyWorker(...) *PenaltyWorker` (Tick 5 s, backoff 10 s–30 min like the outbox); `Wake()`; `Run(ctx)`; `RunOnce(ctx) (int, error)`.

Each round:
1. `DueConfirmations` → penalty rows `cancelled`, audit `penalty.cancelled` as `ModuleActor("penalties")`.
2. `DueExpiries` → row `expired`, queue `lift`, audit `penalty.expired` as the module actor.
3. `DueActions`: `apply`/`lift` both compute `Effective` from **all active rows** of that person in that chat and call
   `Restrict` with it (or `Ban`/`Kick`/`Unban` for those kinds: lifting a ban = `Unban`); `delete` → `Delete`;
   `notify` → handled in Task 9 (until then: mark sent).
4. Errors: `retry` → backoff; `refused` / `no_rights` / `chat_gone` → action `failed`, row `failed` with
   `LiftReason "refused:<kind>"`, audit `penalty.failed` as the module actor; `too_old` on `delete` → action
   sent (nothing left to delete).
5. `PruneMessages(now-48h)` once a minute.

The worker runs regardless of the module state (spec "Module switched off").

- [ ] **Step 1: Tests.** `TestWorkerAppliesMute` (Restrict called with mute permissions and until);
  `TestWorkerExpiryKeepsOtherRestriction` (mute ends, no_media still active → Restrict with Messages true, Media false);
  `TestWorkerExpiryFreesWhenNothingLeft` (→ `AllPermissions`); `TestWorkerRefusedMarksOnlyThatChat`;
  `TestWorkerRetryBacksOff`; `TestWorkerLiftsBanWithUnban`; `TestWorkerCancelsUnansweredBan` (clock +11 min);
  `TestWorkerRunsWhileModuleOff`; `TestWorkerPrunesMessageLog`; `TestWorkerAuditsAsModule` (`ActorService == "penalties"`).
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'Worker'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(domain): penalty worker applies, expires and retries`.

### Task 7: Reply command parser

**Files:**
- Create: `internal/domain/penalty_command.go`
- Test: `internal/domain/penalty_command_test.go`

**Interfaces:**
- Produces:

```go
type Command struct {
    Name string // "warn" "mute" "media" "del" "purge" "kick" "ban" "lift"
    Duration *time.Duration; Forever bool
    Hours int  // purge
    Note string
}
// ParseCommand returns ok=false for text that is not one of our commands (addressed to us or bare).
func ParseCommand(text, botUsername string) (c Command, ok bool, err error)
```

Mapping to kinds: `warn`→warning, `mute`→mute, `media`→no_media, `del`→delete, `purge`→delete (with ids from the log),
`kick`→kick, `ban`→ban.

- [ ] **Step 1: Tests** (table): `/mute 24h rude words` → mute, 24h, note "rude words"; `/mute@HomeBot 1d` (case-insensitive
  username) → ok; `/mute@OtherBot 1d` → ok=false; `/mute` without duration → err; `/mute 3m` → err (below 5 min);
  `/ban` → Forever; `/ban 7d spam` → 7d; `/purge 6` → Hours 6; `/purge 49` → err; `/purge` → err; `/warn` → ok, no note;
  `/lift` → ok; `/start` → ok=false; `hello` → ok=false.
- [ ] **Step 2: Run** `go test ./internal/domain/ -run 'ParseCommand'` — FAIL.
- [ ] **Step 3: Implement** with `ParseDuration` from Task 5.
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(domain): parse moderation reply commands`.

### Task 8: Group sink

**Files:**
- Create: `internal/domain/penalty_sink.go`
- Modify: `internal/messenger/telegram/telegram.go` (`GroupMessage` gains fields; `groupMessage` fills them),
  `cmd/homelander/main.go` (pass the sink instead of `telegram.NopSink{}`)
- Test: `internal/domain/penalty_sink_test.go`, `internal/messenger/telegram/telegram_test.go` (groupMessage mapping)

**Interfaces:**
- Consumes: Tasks 3, 5, 7.
- `GroupSink` stays in the telegram package; to avoid an import cycle the domain sink gets a domain struct.
  Produces in domain:

```go
type GroupEvent struct {
    Messenger, ChatID, MessageID, ThreadID string
    FromExternalID, FromName, FromUsername string
    AnonymousAdmin bool   // from GroupAnonymousBot (1087968824) with sender_chat == the chat
    Text, Kind string     // Kind: "text" "photo" "video" "sticker" "voice" "document" "other"
    At time.Time
    Reply *GroupEvent     // the replied message (one level), nil when none
}
type PenaltySink struct{ S *PenaltyService; R Repos; Now Clock; BotUsername string; Moderators map[string]Moderator; Log *slog.Logger }
func (k *PenaltySink) OnGroupEvent(ctx context.Context, e GroupEvent)
```

  The telegram package's `GroupSink` adapter converts `GroupMessage` → `GroupEvent` (`GroupMessage` gains `Kind`,
  `Caption` folded into `Text`, `AnonymousAdmin`, `Reply *GroupMessage`).

Behaviour:
- Module off → return at once (no log, no members, no commands).
- Every message: `LogMessage` and `SeeMember` (skip anonymous admins and bots).
- A command (`ParseCommand` ok):
  - sender not a Homelander admin (`S.Issuer` → ErrForbidden) → `Delete` the command only, nothing else;
  - anonymous admin → `Delete` the command, nothing else;
  - no `Reply` (except `lift` with a reply too — every command needs a reply) → delete, private hint to the admin
    (`bot.penalty.needsReply`);
  - target is a chat admin (`IsChatAdmin`) or the bot → delete, private refusal (`bot.penalty.targetAdmin`);
  - otherwise build `IssueRequest` (Evidence from `Reply`, `DeleteMessageIDs` = `[Reply.MessageID]` or, for purge,
    `RecentMessages(chat, target, now-Hours)`), call `Issue` (or `Lift` for every active penalty of that person in
    this chat), always delete the command. Errors → private text (`bot.penalty.error.<code>`).
- Private texts to the admin go through `Notifier.SendPrivate` (Task 9). Until Task 9, log them.

- [ ] **Step 1: Tests.** `TestSinkLogsAndSeesMembers`; `TestSinkOffDoesNothing`; `TestSinkIgnoresNonAdmin`
  (only the command deleted, no penalty, no private message); `TestSinkAnonymousAdmin` (same);
  `TestSinkMuteByReply` (penalty with evidence text and kind, delete ids = replied + command);
  `TestSinkPurgeUsesLog` (ids of the target's messages of the last N hours only); `TestSinkRefusesChatAdminTarget`;
  `TestSinkNeedsReply`; `TestSinkLift`. Telegram: `TestGroupMessageReplyAndAnonymous`.
- [ ] **Step 2: Run** `go test ./internal/domain/ ./internal/messenger/telegram/ -run 'Sink|GroupMessage'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat: reply commands in house chats`.

### Task 9: Private messages, buttons and the /ban confirmation

**Files:**
- Modify: `internal/domain/outbox.go` (`LinkButton` gains `Data string`: callback data when `URL` is empty),
  `internal/messenger/telegram/send.go` (callback buttons), `internal/domain/notifier.go`,
  `internal/domain/penalty_service.go`, `internal/domain/penalty_worker.go` (`notify` op),
  `internal/messenger/telegram/updates.go` (`allowedUpdates` += `"callback_query"`),
  `internal/messenger/telegram/telegram.go` (`HandleUpdate` routes callbacks), locales (`bot.penalty.*`)
- Create: `internal/messenger/telegram/callbacks.go`
- Test: `internal/domain/penalty_notice_test.go`, `internal/messenger/telegram/callbacks_test.go`, `send_test.go`

**Interfaces:**
- Produces: `func (n *Notifier) SendPrivate(ctx context.Context, messenger, chatID string, m OutMessage, origin string) (int64, error)`
  (queues to a person's private chat by Telegram id, also for unlinked people; `UserID` nil).
  Callback data format: `pen:<op>:<penaltyID>[:<chatID>]`, ops `ban`, `mute`, `lift`. Domain receiver:
  `func (s *PenaltyService) OnCallback(ctx context.Context, messenger, fromExternalID, data string) (answer string, err error)`
  (checks `Issuer`; returns the localized toast text). Telegram: `Bot` gets a `Callbacks interface{ OnCallback(...) }`
  field set by main; `callbacks.go` answers with `AnswerCallbackQuery` and edits the confirmation message text to the result.
- Outbox: a `SendChatGone`/permanent 403 for an origin starting with `penalty-notice:` must **not** call
  `Chats.MarkGone` (private chat, not a group) — mark the item failed only. The penalty page reads delivery from
  `ListByOrigin("penalty-notice:<id>")`.

Texts (exact keys; Ukrainian copy written by the builder, English alongside):
- `bot.penalty.confirmed` — to the admin: who, what, until, chats, "30 days: {warnings} warnings, {mutes} mutes", button "Lift".
- `bot.penalty.banQuestion` — "A ban deletes every message of this person in the chat. A mute for the same time instead?", buttons "Ban" / "Mute instead".
- `bot.penalty.notice.<kind>` — to the person: what, until, the admin's note; **no** admin name; no appeal button in phase 1.
- `bot.penalty.needsReply`, `bot.penalty.targetAdmin`, `bot.penalty.error.kind_needs_supergroup`, `bot.penalty.error.no_rights`.

- [ ] **Step 1: Tests.** `TestConfirmationToAdmin` (outbox row to the admin's channel chat, buttons with `pen:lift:<id>`);
  `TestBanQuestionButtons`; `TestCallbackConfirmBan`; `TestCallbackMuteInstead`; `TestCallbackFromNonAdminRefused`;
  `TestNoticeToPerson` (to the external user id, no admin name in text); `TestNoticeUndeliverable` (403 → item failed,
  chat not marked gone, no retries); `TestSendCallbackButton` (inline button with `CallbackData`).
- [ ] **Step 2: Run** `go test ./internal/domain/ ./internal/messenger/telegram/ -run 'Confirmation|BanQuestion|Callback|Notice|SendCallback'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat: private confirmations, /ban question and notices`.

### Task 10: Reconcile from chat_member updates

**Files:**
- Modify: `internal/messenger/telegram/updates.go` (`allowedUpdates` += `"chat_member"`), `telegram.go` (`HandleUpdate`
  routes `u.ChatMember`), `callbacks.go` (or a new `members.go`), `internal/domain/penalty_service.go`
- Test: `internal/domain/penalty_reconcile_test.go`, `internal/messenger/telegram/chats_test.go` (`TestAllowedUpdates` updated)

**Interfaces:**
- Produces: `func (s *PenaltyService) MemberChanged(ctx context.Context, messenger, chatID, userExternalID, byExternalID string, now Permissions, banned bool) error`.
  Telegram passes `now` from `new_chat_member` (`member`/`administrator` → `AllPermissions`; `restricted` → its flags;
  `kicked` → banned) and ignores updates where `from.id == botID`.
- Rows whose restriction the person no longer has → `lifted_in_telegram`, `LiftReason "telegram"`, details
  `by_external_id`; audit `penalty.lifted_in_telegram` as the module actor. Manual restrictions do not create penalties.
- Runs whether or not the module is on.

- [ ] **Step 1: Tests.** `TestReconcileManualLift` (muted → member → row lifted_in_telegram); `TestReconcilePartial`
  (mute + no_media active, Telegram now allows messages but not media → only the mute row lifted);
  `TestReconcileIgnoresOwnBot` (telegram-side: update with `From.Id == botID` never reaches the service);
  `TestReconcileManualRestrictIgnored`; `TestAllowedUpdates` expects `message, my_chat_member, chat_member, callback_query`.
- [ ] **Step 2: Run** `go test ./internal/domain/ ./internal/messenger/telegram/ -run 'Reconcile|AllowedUpdates'` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat: notice penalties lifted by hand in Telegram`.

### Task 11: Admin API

**Files:**
- Create: `internal/httpapi/penalties.go`
- Modify: `internal/httpapi/modules.go` (`registerPenaltiesAdmin(h, routes)`), `httpapi.API` (`Penalties *domain.PenaltyService`), `main.go`
- Test: `internal/httpapi/penalties_test.go`

**Interfaces:**
- Produces (all admin-only, all `ErrModuleOff` → the existing module-off error when the module is off):
  - `GET /api/v1/admin/penalties?active=1&messenger=&externalId=&limit=&offset=` → `{items: PenaltyDTO[], total}`
  - `GET /api/v1/admin/penalties/{id}` → `PenaltyDetailDTO` (penalty + chats with state and last action error +
    notice delivery + audit entries for `penalty:<id>`)
  - `POST /api/v1/admin/penalties/{id}/lift` body `{chatId?: number}` → 204
  - `GET /api/v1/admin/penalties/people/{messenger}/{externalId}` → `{person: {name, username, userId?, chats: SeenMember[]}, items: PenaltyDTO[]}`
  - `GET /api/v1/admin/users/{id}/penalties` → `{items: PenaltyDTO[]}` (via the user's linked channels)
- `PenaltyDTO`: `id, kind, state (derived: active if any row active, else the latest row state), person {messenger, externalId, name, username, userId?},
  chats [{chatId, title, state, endsAt}], startsAt, endsAt, note, issuedBy userRef, issuedVia, createdAt`. Evidence only in the detail DTO.

- [ ] **Step 1: Tests.** `TestPenaltiesListActive`; `TestPenaltyDetailHasEvidenceAndChats`; `TestPenaltyLiftOneChat`;
  `TestPenaltiesPerson` (unregistered person by Telegram id); `TestUserPenalties` (linked account);
  `TestPenaltiesModuleOff` (403/module-off code); `TestPenaltiesNonAdmin` (403).
- [ ] **Step 2: Run** `go test ./internal/httpapi/ -run 'Penalt'` — FAIL.
- [ ] **Step 3: Implement** following `feed.go`'s handler style; read helpers on `PenaltyService`
  (`List`, `Detail`, `Person`, `ForUser`).
- [ ] **Step 4: Run** — PASS.
- [ ] **Step 5: Commit** `feat(api): admin endpoints for penalties`.

### Task 12: Admin UI

**Files:**
- Create: `web/src/api/penalties.ts`, `web/src/pages/admin/PenaltiesPage.tsx` (tabs Active / History),
  `PenaltyTable.tsx`, `PenaltyPage.tsx`, `PenaltyPersonPage.tsx`
- Modify: `web/src/App.tsx` (routes `penalties`, `penalties/:id`, `penalties/people/:messenger/:externalId`),
  `web/src/pages/admin/AdminLayout.tsx` (nav entry when `useModuleEnabled('penalties')`, icon `IconGavel`),
  `UserCardPage.tsx` (tab `penalties` with `Count`, shown when the module is on), `web/src/test/fixtures.ts`, locales
  (`admin.nav.penalties`, `admin.penalties.*`, `modules.penalties.*`)
- Test: `PenaltiesPage.test.tsx`, `PenaltyPage.test.tsx`, `PenaltyPersonPage.test.tsx`, `UserCardPage.test.tsx`, `AdminLayout.test.tsx`

Patterns: `ModuleGate` from `ModuleOff.tsx` like `FeedAdminPage`; tabs like the Site section; `PageHeader`;
section cards like `ModulesPage`. Phase 1 has no "Issue" button (panel issuing is phase 2) — the empty state says
penalties are given by replying in the chat, with the command list.

- [ ] **Step 1: Tests.** Active tab lists only active penalties with person, kind, chats, until, issued by, and a "Lift"
  action that calls `POST .../lift`; History tab shows all states with their labels; penalty page shows evidence,
  per-chat states and "not delivered" when the notice failed; person page for an unregistered account; user card shows
  the tab and count only when the module is on; nav entry only when the module is on; module off → `ModuleGate` text.
- [ ] **Step 2: Run** `cd web && npx vitest run src/pages/admin/Penalt src/pages/admin/UserCardPage.test.tsx src/pages/admin/AdminLayout.test.tsx` — FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** — PASS; `cd web && npx vitest run && npx tsc --noEmit` — PASS.
- [ ] **Step 5: Look at it.** Run the app locally with seeded penalties; screenshot `/admin/penalties`,
  a penalty page, a person page and the user card tab at **1280 px and 375 px** next to the Feed and Users pages.
  Fix misalignments before committing.
- [ ] **Step 6: Commit** `feat(web): penalties section, penalty and person pages, user card tab`.

### Task 13: Wiring, docs and the whole check

**Files:**
- Modify: `cmd/homelander/main.go` (everything from Tasks 5–11 wired once), `README.md` or the admin guide in `docs/`
  (how to make the bot a chat admin with "Ban users" and "Delete messages", turn off anonymity, the command list),
  spec §10 if not done in Task 1
- Test: whole suite

- [ ] **Step 1:** `go vet ./... && go test ./... && cd web && npx vitest run && npx tsc --noEmit && npm run build` — all PASS.
- [ ] **Step 2:** Manual check against a test supergroup (owner's test chat): `/mute 10m` by reply mutes and the command
  disappears; expiry after 10 min frees; `/ban` asks in private; non-admin `/mute` is deleted silently; manual unmute in
  Telegram shows as "lifted in Telegram".
- [ ] **Step 3: Commit** `docs: penalties phase 1 admin guide`; open the PR against `main`.

---

## Self-review notes

- Spec coverage (phase 1 of §11): service accounts → Task 1; rights + `chat_member` → Tasks 2, 10; sink, 48 h log,
  seen members → Tasks 3, 8; records + worker → Tasks 3, 5, 6; commands → Tasks 7, 8; confirmations, notices,
  `/ban` question → Task 9; evidence → Tasks 3, 8; admin section, user card, person page → Tasks 11, 12.
  Deferred by the spec to later phases: panel issuing, extend, rule citations, settings, appeals, cabinet, stats,
  `/penalties` in the private chat (needs nothing new but is listed with the admin private-chat features; move it
  to phase 2 with "Extend").
- Deviation from the spec to confirm with the owner: §10 service account as an audit column, not a user row (Task 1).
