# Important Posts in the Feed Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An admin can mark a Feed post Important: its Telegram copies start with ⚠️ and are pinned
everywhere they go, unpinned by a button or at "Relevant until"; the cabinet highlights it and puts
it first on the home card; `feed.posts` reports it.

**Architecture:** Pins are a core bot feature. The outbox worker records each message it pins in a
`pinned_messages` table (only pinned messages), and unpinning is an outbox row of its own, so it
inherits retries, rate limits and per-chat order. The Feed adds `important`, `relevant_until` and
`unpinned_at` to posts, asks `Notifier.Unpin("feed:<id>")` to unpin, and a one-minute timer unpins
posts whose date has come.

**Tech Stack:** Go (domain services, SQLite with STRICT tables and numbered migrations, gotgbot
Telegram adapter), React + Mantine 9 + TanStack Query, i18next (en/uk), VitePress docs (EN/UK).

**Spec:** [`docs/superpowers/specs/2026-11-30-important-announcements-design.md`](../specs/2026-11-30-important-announcements-design.md)

## Global Constraints

- The Telegram text of an important post is `"⚠️ " + body`, for text and photo captions alike; no
  translated word.
- Pins are silent (`DisableNotification: true`, as today).
- Only pinned messages are recorded; rows without `Pin` record nothing.
- Migration is **`0016_feed_important_pins.sql`** (the number is reserved for this work; a parallel
  polls branch must take 0017).
- Validation error fields are camelCase like the existing ones: `important: "published"`,
  `relevantUntil: "past"`, `relevantUntil: "not_important"`, `relevantUntil: "unpinned"`.
- Audit action `feed.post_unpinned` with details `{"by": "admin"|"date"|"delete", "places": n}`;
  by date the actor is `domain.ModuleActor(domain.FeedCode)`.
- `feed.posts` gains columns `important` (bool), `until` (text, RFC 3339 UTC or absent) and
  `pinned` (bool); pinned posts are always among its rows.
- The feed timer ticks every minute and does nothing while the Feed module is off.
- Unpin rows are never skipped for muted chats.
- `pinned_messages` rows unpinned more than 30 days ago are removed by the daily clean.
- No new npm dependency: "Relevant until" is a Mantine `TextInput type="datetime-local"`.
- Every user-facing string exists in `web/src/locales/en.json` and `uk.json` (locale parity test).
- Docs change in EN and UK; screenshots at 1280 and 375 px, light and dark.

## Review Focus

1. **The pinned message was deleted or unpinned by hand in Telegram** → "Unpin everywhere" must
   finish without an error shown (Telegram's "message to unpin not found" counts as done). Test in
   Task 2 (adapter) and Task 3 (worker).
2. **The bot was removed from the chat after pinning** → the unpin row fails, the pin is marked
   done with the error kept and shown, the chat is marked gone as for sends. Test in Task 3.
3. **"Relevant until" typed in the admin's local time** → stored as the same instant in UTC, shown
   back in local time. Test in Task 7 (web).
4. **A 1000-character caption with an image** → the ⚠️ prefix still fits Telegram's 1024 caption
   limit and validation does not count the prefix. Test in Task 4.
5. **Unpin pressed twice (or the timer and an admin at once)** → the second call is a no-op: no
   second set of unpin rows, no second audit entry. Test in Task 5.

---

## File map

| File | Responsibility |
|---|---|
| `internal/storage/sqlite/migrations/0016_feed_important_pins.sql` | new columns, `pinned_messages` |
| `internal/domain/pin.go` (new) | `PinnedMessage`, `PinRepo` |
| `internal/storage/sqlite/pins.go` (new) | `Pins` repo |
| `internal/domain/feed.go`, `internal/storage/sqlite/feed.go` | post fields, new repo queries |
| `internal/domain/outbox.go`, `internal/storage/sqlite/outbox.go` | `OutMessage.Unpin`, payload |
| `internal/domain/messenger.go`, `internal/messenger/telegram/send.go`, `telegram.go` | `SentMessage`, `Unpin` |
| `internal/domain/outbox_worker.go`, `notifier.go` | recording pins, unpin rows, `Notifier.Unpin` |
| `internal/domain/feed_service.go`, `internal/domain/feed_pins.go` (new) | important posts, unpinning, timer |
| `internal/httpapi/feed.go` | DTOs, PATCH, unpin endpoint, `?pinned=1` |
| `web/src/api/{types,feed}.ts`, `web/src/pages/admin/FeedPostEditor.tsx`, `FeedAdminPage.tsx`, `AuditTable` locale | admin UI |
| `web/src/pages/cabinet/{PostCard,FeedCard}.tsx` | cabinet UI |
| `cmd/homelander/main.go` | wiring the timer and pin cleanup |
| docs, README, `internal/mcpserver/guide.md` | documentation |

---

### Task 1: Storage — migration, post fields, pins repo, unpin payload

**Files:**
- Create: `internal/storage/sqlite/migrations/0016_feed_important_pins.sql`
- Create: `internal/domain/pin.go`, `internal/storage/sqlite/pins.go`, `internal/storage/sqlite/pins_test.go`
- Modify: `internal/domain/feed.go`, `internal/storage/sqlite/feed.go`, `internal/storage/sqlite/feed_test.go`
- Modify: `internal/domain/outbox.go`, `internal/storage/sqlite/outbox.go`, `internal/storage/sqlite/outbox_test.go`
- Modify: `internal/domain/users_service.go` (`Repos.Pins`), `internal/storage/sqlite/repos.go`

**Interfaces:**
- Produces:
  - `FeedPost` gains `Important bool`, `RelevantUntil *time.Time`, `UnpinnedAt *time.Time`, and
    method `func (p FeedPost) Pinned() bool` (important ∧ published ∧ not deleted ∧ `UnpinnedAt == nil`).
  - `FeedRepo` gains `PinnedPosts(ctx) ([]FeedPost, error)` (pinned posts, newest published first)
    and `DueUnpins(ctx, now time.Time) ([]FeedPost, error)` (pinned posts with
    `relevant_until <= now`, oldest date first).
  - `OutMessage.Unpin string` — when set, the row unpins this origin's pins in its place and sends
    nothing. Payload JSON key `"unpin"`.
  - `domain.PinnedMessage{ID int64; Origin, Messenger string; To Destination; MessageID string;
    OutboxID *int64; PinnedAt time.Time; UnpinnedAt *time.Time; UnpinError string}`.
  - `domain.PinRepo`:
    `Add(ctx, *PinnedMessage) error`;
    `ByOrigin(ctx, origin string) ([]PinnedMessage, error)` (all, by id);
    `Active(ctx, origin string) ([]PinnedMessage, error)` (`unpinned_at IS NULL`);
    `ActiveAt(ctx, origin, messenger string, to Destination) ([]PinnedMessage, error)`;
    `MarkUnpinned(ctx, id int64, at time.Time, errText string) error`;
    `DeleteUnpinnedBefore(ctx, t time.Time) (int, error)`.
  - `Repos.Pins PinRepo`.

- [ ] **Step 1: Write the migration**

`ALTER TABLE feed_posts ADD COLUMN important INTEGER NOT NULL DEFAULT 0 CHECK (important IN (0, 1))`,
`relevant_until TEXT`, `unpinned_at TEXT`; a partial index
`feed_posts_pinned ON feed_posts(relevant_until) WHERE important = 1 AND state = 'published' AND deleted_at IS NULL AND unpinned_at IS NULL`.
`CREATE TABLE pinned_messages (id INTEGER PRIMARY KEY, origin TEXT NOT NULL, messenger TEXT NOT NULL,
chat_id TEXT NOT NULL, thread_id TEXT NOT NULL DEFAULT '', message_id TEXT NOT NULL,
outbox_id INTEGER REFERENCES outbox(id) ON DELETE SET NULL, pinned_at TEXT NOT NULL, unpinned_at TEXT,
unpin_error TEXT NOT NULL DEFAULT '') STRICT` with indexes on `origin` and
`(messenger, chat_id, thread_id)`. Comment the file like `0009_modules_feed.sql`.

- [ ] **Step 2: Write failing repo tests**

```go
// feed_test.go
func TestFeedImportantFieldsRoundTrip(t *testing.T)   // Create+Update keep Important, RelevantUntil, UnpinnedAt
func TestFeedPinnedPostsAndDueUnpins(t *testing.T)
// three published important posts: A until t0+1h, B no date, C unpinned; one draft important D
// PinnedPosts → [B, A] by published_at desc (C and D absent; deleted posts absent)
// DueUnpins(t0+30m) → []; DueUnpins(t0+1h) → [A]

// pins_test.go
func TestPinsAddActiveMarkAndClean(t *testing.T)
// Add two pins of "feed:1" (chat -100/"" and -100/"9") and one of "feed:2"
// Active("feed:1") → 2; ActiveAt("feed:1","telegram",{-100,"9"}) → 1
// MarkUnpinned(id, t, "no rights") → Active("feed:1") → 1; ByOrigin("feed:1")[x].UnpinError == "no rights"
// DeleteUnpinnedBefore(t+1s) → 1 removed; pinned ones stay

// outbox_test.go
func TestOutboxUnpinPayloadRoundTrip(t *testing.T) // Msg{Unpin: "feed:3"} survives Add/Get; Pin, Text intact
```

- [ ] **Step 3: Run them and see them fail**

Run: `go test ./internal/storage/sqlite/ -run 'Important|Pinned|Pins|UnpinPayload' -v`
Expected: FAIL (unknown fields / types).

- [ ] **Step 4: Implement fields, queries and the `Pins` repo**

Extend `feedColumns`, `scanPost`, Create/Update. `Pins` follows `Outbox`'s style (`fmtTime`,
`parseTimePtr`, `nullInt`, `mapErr`). Wire `Pins` into the sqlite `Repos` builder and
`domain.Repos`.

- [ ] **Step 5: Run the storage tests**

Run: `go test ./internal/storage/sqlite/...`
Expected: PASS (including `migrate_test`).

- [ ] **Step 6: Commit**

```bash
git add internal/storage internal/domain/pin.go internal/domain/feed.go internal/domain/outbox.go internal/domain/users_service.go
git commit -m "Storage: important feed posts and pinned messages"
```

---

### Task 2: Messenger — message id on send, Unpin

**Files:**
- Modify: `internal/domain/messenger.go`, `internal/messenger/telegram/send.go`, `internal/messenger/telegram/telegram.go`
- Modify: `internal/messenger/telegram/telegram_test.go` (fake API), `internal/domain/fakemessenger_test.go`, `internal/httpapi/apitest_test.go`
- Modify: every caller of `Messenger.Send` (`grep -rn '\.Send(ctx' internal cmd`)

**Interfaces:**
- Produces:
  - `type SentMessage struct{ ID string }` in `domain`.
  - `Messenger.Send(ctx, to Destination, m OutMessage) (SentMessage, error)` — on a pin failure it
    returns the `SentMessage` **and** `*SendError{Kind: SendSentWarning, MaybePinned: bool}`.
  - `SendError.MaybePinned bool` — true when the pin call did not get Telegram's answer (timeout,
    network); false when Telegram refused it.
  - `Messenger.Unpin(ctx, to Destination, messageID string) error` — nil when unpinned **or already
    gone** (Telegram "message to unpin not found" / "message not found"); otherwise a `*SendError`
    from `classify`.
  - The fake messengers record unpins (`unpins []unpinned{To, MessageID}`), return
    `SentMessage{ID: strconv.Itoa(n)}` with a running counter, and take unpin errors from a
    `unpinErrs` queue like `sendErrs`.

- [ ] **Step 1: Write failing adapter tests** in `telegram_test.go`

```go
func TestSendReturnsMessageID(t *testing.T)            // text and photo: SentMessage.ID == fake message id ("77")
func TestPinRefusedIsWarningNotMaybePinned(t *testing.T) // PinChatMessage → TelegramError 400 "not enough rights": Kind SendSentWarning, MaybePinned false, ID set
func TestPinTimeoutIsMaybePinned(t *testing.T)        // PinChatMessage → timeout error: SendSentWarning, MaybePinned true
func TestUnpinCallsTelegram(t *testing.T)             // UnpinChatMessage(chat -100, msg 77) called once
func TestUnpinAlreadyGoneIsNil(t *testing.T)          // "Bad Request: message to unpin not found" → nil
func TestUnpinNoRightsIsPermanent(t *testing.T)       // "not enough rights to manage pinned messages" → SendPermanent
```

- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/messenger/telegram/ -run 'MessageID|Pin|Unpin' -v`
Expected: FAIL to compile.

- [ ] **Step 3: Implement**

Add `UnpinChatMessage(chatId int64, opts *gotgbot.UnpinChatMessageOpts) (bool, error)` to the
adapter's API interface (`MessageId` in the opts). `classify` handles everything but the two
"already gone" descriptions. Update all `Send` callers and the three fakes; existing behaviour of
callers is unchanged (they ignore the `SentMessage`).

- [ ] **Step 4: Run all Go tests**

Run: `go test ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git commit -am "Messenger: Send returns the message id; Unpin"
```

---

### Task 3: Outbox — record pins, unpin rows, Notifier.Unpin, cleanup

**Files:**
- Modify: `internal/domain/outbox_worker.go`, `internal/domain/notifier.go`
- Test: `internal/domain/outbox_worker_test.go`, `internal/domain/notifier_test.go`

**Interfaces:**
- Consumes: Task 1 `PinRepo`, `OutMessage.Unpin`; Task 2 `SentMessage`, `Messenger.Unpin`, `SendError.MaybePinned`.
- Produces:
  - Worker: after a send of a row with `Msg.Pin`, when `err == nil` or (`SendSentWarning` ∧
    `MaybePinned`), it adds `PinnedMessage{Origin: it.Origin, Messenger, To, MessageID, OutboxID: &it.ID, PinnedAt: now}`.
  - Worker on a row with `Msg.Unpin != ""`: no mute check; for each `Pins.ActiveAt(Msg.Unpin, row's
    place)` calls `Messenger.Unpin`; nil → `MarkUnpinned(id, now, "")`; `SendRetry` → the row
    backs off like a send (already-unpinned pins stay done); any other kind → `MarkUnpinned(id, now,
    err)` for that pin and the row ends `failed`, with `SendChatGone`/`SendThreadGone` marking the
    chat/topic as for sends. A row whose place has no active pins ends `sent`.
  - `func (n *Notifier) Unpin(ctx context.Context, origin string) (int, error)` — queues one row
    `OutMessage{Unpin: origin}` with `Origin: origin` per distinct place among `Pins.Active(origin)`
    and the origin's **pending** outbox rows with `Msg.Pin`; returns how many it queued.
  - `Notifier.Clean` also calls `Pins.DeleteUnpinnedBefore(now - outboxRetention)` and adds the
    count to its result.

- [ ] **Step 1: Write failing tests**

```go
func TestWorkerRecordsPinOfPinnedSend(t *testing.T)     // Pin row sent → one PinnedMessage with fake's id, origin, place, OutboxID
func TestWorkerRecordsNothingWithoutPin(t *testing.T)    // plain row → Pins.ByOrigin empty
func TestWorkerRefusedPinRecordsNothing(t *testing.T)    // SendSentWarning MaybePinned=false → none; row sent with error text
func TestWorkerMaybePinnedRecordsPin(t *testing.T)       // SendSentWarning MaybePinned=true → recorded
func TestWorkerUnpinRowUnpinsItsPlaceOnly(t *testing.T)  // pins in -100/"" and -100/"9"; unpin row for -100/"9" → fake.unpins == [{-100/"9", id}], other pin still active
func TestWorkerUnpinBehindPendingPin(t *testing.T)       // queue pin row, then Notifier.Unpin before RunOnce; two RunOnce rounds (clock past Spacing) → sent then unpinned, Active empty
func TestWorkerUnpinInMutedChat(t *testing.T)            // chat muted after pinning → unpin still sent
func TestWorkerUnpinAlreadyGoneIsDone(t *testing.T)      // fake Unpin returns nil for gone message → MarkUnpinned, no error   (Review Focus 1)
func TestWorkerUnpinChatGone(t *testing.T)               // unpinErrs: SendChatGone → pin UnpinError set, UnpinnedAt set, row failed, chat marked gone   (Review Focus 2)
func TestWorkerUnpinRetries(t *testing.T)                // SendRetry → row pending with NextAttemptAt later; pin still active
func TestNotifierUnpinQueuesOncePerPlace(t *testing.T)   // two pins in one place + one pending Pin row elsewhere → 2 rows queued, each Msg.Unpin == origin
func TestNotifierCleanRemovesOldUnpinnedPins(t *testing.T)
```

- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/domain/ -run 'Worker.*Pin|Worker.*Unpin|NotifierUnpin|NotifierClean' -v`
Expected: FAIL.

- [ ] **Step 3: Implement** in `outbox_worker.go` (a `deliverUnpin` beside `deliver`) and `notifier.go`.

- [ ] **Step 4: Run domain tests**

Run: `go test ./internal/domain/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git commit -am "Outbox: record pinned messages and unpin them through the queue"
```

---

### Task 4: Feed — important posts, ⚠️ and pin on publish, feed.posts columns

**Files:**
- Modify: `internal/domain/feed_service.go`, `internal/domain/audit.go`
- Test: `internal/domain/feed_service_test.go`

**Interfaces:**
- Consumes: Task 1 fields and `FeedRepo.PinnedPosts`.
- Produces:
  - `type OptionalTime struct{ At *time.Time }` (domain). `PostInput` gains `Important *bool`
    (nil leaves it) and `RelevantUntil *OptionalTime` (nil leaves it; `&OptionalTime{nil}` clears;
    `&OptionalTime{&t}` sets).
  - Rules in `Create`/`Update`/`Publish`:
    `Important` changes only on a draft (`important: "published"`);
    `RelevantUntil` requires important (`relevantUntil: "not_important"`), must be after `Now()`
    (`relevantUntil: "past"`), is read-only after unpinning (`relevantUntil: "unpinned"`);
    `Publish` re-checks the date against `Now()`.
  - `message()` for an important post: `Text: "⚠️ " + body`, `Pin: true`.
  - Audit: `feed.post_published` details add `"important": true` for important posts;
    `feed.post_updated` lists `"important"` / `"relevant_until"` among `fields`; constant
    `ActFeedPostUnpinned = "feed.post_unpinned"` (used in Task 5).
  - `feedColumns` add `{Name: "important", Label: "Important", Type: DataBool}`,
    `{Name: "until", Label: "Relevant until", Type: DataText}`, `{Name: "pinned", Label: "Pinned", Type: DataBool}`;
    `refresh` writes the latest 20 published posts **plus** every `PinnedPosts` post not among them,
    sorted by published time, newest first; `until` omitted when nil.

- [ ] **Step 1: Write failing tests**

```go
func TestFeedImportantValidation(t *testing.T)
// draft: Important=true, RelevantUntil=now+1h ok; RelevantUntil=now-1m → relevantUntil:"past"
// RelevantUntil set with Important=false → relevantUntil:"not_important"
// published: Important change → important:"published"; RelevantUntil change ok while pinned
// draft whose date passed (clock.Advance) → Publish → relevantUntil:"past"
func TestFeedImportantPublishPinsWithSign(t *testing.T)
// published important post with one chat label → outbox row Msg.Text == "⚠️ "+body, Msg.Pin == true; audit details important:true
// everyday post → no prefix, Pin false
func TestFeedImportantCaptionFits(t *testing.T)     // image + 1000-char body + important: publish ok, text has 1002 runes ≤ 1024   (Review Focus 4)
func TestFeedPostsKeepsPinnedBeyond20(t *testing.T) // important pinned post, then 20 everyday posts → feed.posts has 21 rows; the pinned row has important:true, pinned:true, until set
```

- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/domain/ -run 'FeedImportant|FeedPostsKeepsPinned' -v`
Expected: FAIL.

- [ ] **Step 3: Implement** in `feed_service.go`.

- [ ] **Step 4: Run domain tests**

Run: `go test ./internal/domain/...`
Expected: PASS (existing feed tests unchanged, `TestFeedEnsureMakesOwnedTable` updated to the new columns).

- [ ] **Step 5: Commit**

```bash
git commit -am "Feed: important posts start with ⚠️ and are pinned"
```

---

### Task 5: Feed — unpinning (button, date, delete) and the timer

**Files:**
- Create: `internal/domain/feed_pins.go`, `internal/domain/feed_pins_test.go`
- Modify: `internal/domain/feed_service.go` (`Delete`, `Deliveries`), `cmd/homelander/main.go`

**Interfaces:**
- Consumes: Task 3 `Notifier.Unpin`; Task 4 `ActFeedPostUnpinned`.
- Produces:
  - `func (s *FeedService) Unpin(ctx context.Context, id int64, a Actor) (FeedPost, error)` — admin
    button; `ErrNotFound` for a missing post; a not-pinned post returns it unchanged, no audit.
  - internal `unpin(ctx, p *FeedPost, by string, a Actor) error` — sets `UnpinnedAt`, calls
    `Notifier.Unpin(ctx, "feed:<id>")`, audits `feed.post_unpinned {"by", "places"}`, refreshes
    `feed.posts`; all inside the caller's transaction.
  - `Delete` of a pinned post calls `unpin(..., "delete", a)`.
  - `func (s *FeedService) UnpinDue(ctx context.Context) (int, error)` — while the module is on,
    unpins every `DueUnpins(Now())` post as `ModuleActor(FeedCode)` with `by: "date"`; returns
    `0, nil` while it is off.
  - `func (s *FeedService) Pins(ctx context.Context, id int64) ([]PinnedMessage, error)` — `Pins.ByOrigin("feed:<id>")`.
  - `Deliveries` leaves out rows with `Msg.Unpin != ""`.
  - `type FeedPinTimer struct{ Feed *FeedService; Log *slog.Logger; Tick time.Duration }`,
    `NewFeedPinTimer(f *FeedService, log *slog.Logger) *FeedPinTimer` (Tick 1 minute),
    `Run(ctx)` (ticker, logs errors like `PenaltyWorker.Run`), `RunOnce(ctx) (int, error)`.
  - `main.go`: `go domain.NewFeedPinTimer(feed, log).Run(ctx)` next to the other workers.

- [ ] **Step 1: Write failing tests**

```go
func TestFeedUnpinByAdmin(t *testing.T)
// pinned post sent and recorded (worker RunOnce) → Unpin → post.UnpinnedAt set, one unpin outbox row, after RunOnce fake.unpins has the message; audit by:"admin", places:1
func TestFeedUnpinTwiceIsNoop(t *testing.T)        // second Unpin: no new outbox rows, auditCount(feed.post_unpinned) == 1   (Review Focus 5)
func TestFeedUnpinDue(t *testing.T)
// until now+1h; UnpinDue at +30m → 0; at +1h → 1; audit actor is Module "Feed" (Service == "feed"), by:"date"
func TestFeedUnpinDueWaitsWhileModuleOff(t *testing.T) // module off, clock past date → 0; turn on → UnpinDue → 1
func TestFeedDeletePinnedUnpins(t *testing.T)      // Delete → unpin row queued; audit by:"delete"
func TestFeedRelevantUntilReadOnlyAfterUnpin(t *testing.T) // Update RelevantUntil after Unpin → relevantUntil:"unpinned"
func TestFeedDeliveriesSkipUnpinRows(t *testing.T)
func TestFeedPinTimerRunOnce(t *testing.T)        // RunOnce returns the count from UnpinDue
```

- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/domain/ -run 'FeedUnpin|FeedDeletePinned|FeedRelevantUntilReadOnly|FeedDeliveriesSkip|FeedPinTimer' -v`
Expected: FAIL.

- [ ] **Step 3: Implement** in `feed_pins.go`; wire `main.go`.

- [ ] **Step 4: Run all Go tests and build**

Run: `go test ./... && go build ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git commit -am "Feed: unpin important posts by button, date or deletion"
```

---

### Task 6: HTTP API

**Files:**
- Modify: `internal/httpapi/feed.go`
- Test: `internal/httpapi/feed_test.go`

**Interfaces:**
- Consumes: Tasks 4–5.
- Produces (JSON):
  - `adminPostDTO` adds `important bool`, `relevantUntil *time`, `pinned bool`, `unpinnedAt *time`,
    `pins []pinDTO` (only on the single-post answer, like `deliveries`), where
    `pinDTO{chatTitle, topicTitle string; pinnedAt time; unpinnedAt *time; error string}` — names
    from `placeNames`, a private chat named by the person (as `deliveryRows` does for `UserID`;
    look the person up through the pin's `OutboxID` row while it exists, else "").
  - `postIn` adds `important *bool` and `relevantUntil json.RawMessage` (absent → nil, `null` →
    clear, an RFC 3339 string → set; anything else → `relevantUntil: "invalid"`).
  - `POST /api/v1/admin/feed/posts/{id}/unpin` → 200 with the admin post (with `deliveries` and `pins`).
  - `cabinetPostDTO` adds `important bool`, `pinned bool`, `relevantUntil *time`.
  - `GET /api/v1/feed/posts?pinned=1` → `{items: <pinned posts>, nextCursor: null}`.

- [ ] **Step 1: Write failing tests**

```go
func TestFeedAPIImportantPostLifecycle(t *testing.T)
// create draft {important:true, relevantUntil:"<+1h RFC3339>"} → 201 important:true
// PATCH {relevantUntil:null} → relevantUntil null; PATCH without the key keeps it
// publish → pinned:true; POST /unpin → pinned:false, unpinnedAt set; pins listed
func TestFeedAPIRelevantUntilInvalid(t *testing.T) // "tomorrow" → 400 field relevantUntil
func TestFeedAPICabinetPinned(t *testing.T)        // ?pinned=1 returns only pinned posts with important/pinned flags; resident session
func TestFeedAPIUnpinNeedsAdmin(t *testing.T)      // resident → 403
```

- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/httpapi/ -run 'FeedAPI' -v`
Expected: FAIL.

- [ ] **Step 3: Implement** in `feed.go` (route in the admin `routes` map; `?pinned=1` in `cabinetPosts`).

- [ ] **Step 4: Run tests**

Run: `go test ./internal/httpapi/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git commit -am "API: important posts, unpin, pinned posts for the cabinet"
```

---

### Task 7: Admin web — editor, list, unpin, pins

**Files:**
- Modify: `web/src/api/types.ts`, `web/src/api/feed.ts`
- Modify: `web/src/pages/admin/FeedPostEditor.tsx`, `web/src/pages/admin/FeedAdminPage.tsx`
- Modify: `web/src/locales/en.json`, `web/src/locales/uk.json` (`admin.feed.*`, audit action `post_unpinned`)
- Test: `web/src/pages/admin/FeedPostEditor.test.tsx`, `web/src/pages/admin/FeedAdminPage.test.tsx`

**Interfaces:**
- Consumes: Task 6 JSON.
- Produces:
  - `AdminPost` adds `important: boolean; relevantUntil: string | null; pinned: boolean; unpinnedAt: string | null; pins?: AdminPin[]`;
    `AdminPin { chatTitle: string; topicTitle: string; pinnedAt: string; unpinnedAt: string | null; error: string }`.
  - `PostInput` adds `important?: boolean; relevantUntil?: string | null`.
  - `useUnpinPost()` — `POST /admin/feed/posts/{id}/unpin`, then `postsChanged`.
  - Editor: `Switch` "Important ⚠️" with description "Pinned in Telegram, first in the cabinet"
    (disabled after publishing); when on, `TextInput type="datetime-local"` "Relevant until" with
    the hint "Without a date, the post stays pinned until you unpin it" (enabled while draft or
    pinned). The input shows local time; the request sends `new Date(value).toISOString()`; an
    empty input sends `null`.
  - A pinned post shows `ConfirmButton` "Unpin everywhere" and a **Pinned messages** block
    (place, pinned at, unpinned at / error). A published post's deliveries keep their error text
    ("pin: …" means sent but not pinned).
  - Posts list: ⚠️ before the excerpt of an important post and a badge **Pinned until {date}** /
    **Pinned** / **Unpinned**.

- [ ] **Step 1: Write failing tests**

```tsx
it('sends important and relevantUntil in UTC from the local datetime input')   // (Review Focus 3)
// type "2026-12-03T18:00" with TZ fixed in the test → body.relevantUntil === new Date('2026-12-03T18:00').toISOString()
// and a loaded post with relevantUntil shows the same local "2026-12-03T18:00" in the input
it('clears relevantUntil with null when the date is emptied')
it('locks Important after publishing but keeps the date editable while pinned')
it('unpins a pinned post after confirmation')   // POST /unpin called, button gone, block shows "Unpinned"
it('shows pinned status badges in the posts list')
```

- [ ] **Step 2: Run and see them fail**

Run: `cd web && npx vitest run src/pages/admin/Feed`
Expected: FAIL.

- [ ] **Step 3: Implement** the API hooks, editor, list and locale keys (en and uk).

- [ ] **Step 4: Run web checks**

Run: `cd web && npx vitest run && npx tsc -b && npm run lint`
Expected: PASS (including `locales.test.ts`).

- [ ] **Step 5: Commit**

```bash
git commit -am "Admin: mark posts important, relevant until, unpin everywhere"
```

---

### Task 8: Cabinet web — highlighted card, pinned first on home

**Files:**
- Modify: `web/src/pages/cabinet/PostCard.tsx`, `web/src/pages/cabinet/FeedCard.tsx`, `web/src/api/feed.ts`, `web/src/api/types.ts`
- Modify: `web/src/locales/en.json`, `uk.json` (`cabinet.feed.important`, `cabinet.feed.until`)
- Test: `web/src/pages/cabinet/Feed.test.tsx`, fixtures in `web/src/test/fixtures.ts`

**Interfaces:**
- Consumes: Task 6 cabinet JSON.
- Produces:
  - `CabinetPost` adds `important: boolean; pinned: boolean; relevantUntil: string | null`;
    `PostView` picks them too.
  - `useCabinetPinned(enabled)` — `GET /feed/posts?pinned=1`, key `['cabinet', 'feed', 'pinned']`.
  - `PostCard`: an important post shows `IconAlertTriangle` with `aria-label={t('cabinet.feed.important')}`;
    a pinned one adds an orange border and light orange background (Mantine `orange` variables,
    readable in both themes) and "Until {date}" when it has a date.
  - `FeedCard`: all pinned posts first (newest first), then the first page's latest 3 posts minus
    the pinned ones; the card shows when either list is non-empty.

- [ ] **Step 1: Write failing tests**

```tsx
it('puts pinned posts first on the home card, each once')  // pinned [A(old)], latest [B, A, C, D] → order A, B, C
it('marks important posts and highlights only pinned ones') // unpinned important: icon, no data-pinned; pinned: data-pinned="true", "Until …"
it('shows the home card when only a pinned post exists')
```

- [ ] **Step 2: Run and see them fail**

Run: `cd web && npx vitest run src/pages/cabinet/Feed`
Expected: FAIL.

- [ ] **Step 3: Implement.**

- [ ] **Step 4: Run web checks**

Run: `cd web && npx vitest run && npx tsc -b && npm run lint`
Expected: PASS.

- [ ] **Step 5: Check in the running app**

Start the app (project `run` skill or `.claude/launch.json`), publish an important post with a date
and one without; look at the admin editor, post page, posts list and cabinet home at 1280 and 375 px,
light and dark.

- [ ] **Step 6: Commit**

```bash
git commit -am "Cabinet: important posts highlighted, pinned first on home"
```

---

### Task 9: Docs, MCP guide, README, screenshots

**Files:**
- Modify: `docs/guide/modules.md`, `docs/uk/guide/modules.md` — Feed section: Important, ⚠️, pinning,
  Relevant until, Unpin everywhere, Pinned messages block, "pin: …" in deliveries.
- Modify: `docs/guide/cabinet.md`, `docs/uk/guide/cabinet.md` — pinned posts first in **Latest news**.
- Modify: `docs/telegram-bot-setup.md`, `docs/uk/telegram-bot-setup.md` — §3 rights table: community
  groups and forums that get important posts (or pages sent with Pin) need **Pin messages**.
- Modify: `docs/mcp.md`, `docs/uk/mcp.md`, `internal/mcpserver/guide.md` — `feed.posts` columns
  `important`, `until`, `pinned`, pinned rows kept beyond 20, a short example that shows pinned posts
  in a banner. `docs/guide/site.md` + UK only if they list `feed.posts` columns.
- Modify: `docs/development.md` — pinned messages, unpin rows in the outbox, the feed timer.
- Modify: `README.md`, `README.uk.md` — the Feed bullet mentions important posts pinned in Telegram.
- Retake screenshots under `docs/public/screenshots/{en,uk}/`: `admin-feed-*`, `cabinet-home-*`
  (light and dark), with an important post, using the made-up demo community.

- [ ] **Step 1: Write the EN pages, then the UK pages with the same structure.**

- [ ] **Step 2: Retake the screenshots** (same procedure and demo data as PR #94/#100).

- [ ] **Step 3: Build the docs site**

Run: `npm run docs:build` (repo root)
Expected: build passes, no dead links.

- [ ] **Step 4: Commit**

```bash
git add docs README.md README.uk.md internal/mcpserver/guide.md
git commit -m "Docs: important posts in the Feed, pin right for the bot"
```

---

## Finish

- [ ] `go test ./... && (cd web && npx vitest run && npx tsc -b && npm run lint)` all pass.
- [ ] Open one PR to `main` ("Feed: important posts pinned in Telegram"), listing the docs changed,
  the migration number, and the screenshots; the owner merges.
