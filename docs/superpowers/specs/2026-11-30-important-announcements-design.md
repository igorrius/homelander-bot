# Important announcements: important posts in the Feed — design

- **Date:** 2026-11-30
- **Status:** Direction agreed with the owner in a brainstorm (2026-11-30). Calls the builder made are
  listed in §9.
- **Owner:** Igor Artasevych
- **Builds on:** [resident cabinet and feed](2026-11-28-resident-cabinet-and-feed-design.md),
  [user labels](2026-11-28-user-labels-design.md), [chat mute](2026-11-29-chat-mute-design.md)

## 1. Intent

Communities need to post things residents must not miss: water or power shutoffs, a general meeting,
an emergency. The earlier feed design left "important announcements" as a separate later module.
In this brainstorm the owner decided **not to build a separate module**: the Feed already writes
posts and delivers them to chats, topics and people through labels, and a second module would
repeat that. An important announcement is a **Feed post marked important**.

What makes it different from an everyday post, in the owner's words: residents live in Telegram,
not in the admin panel or the cabinet. People chat in the house group every day, so an important
post must **stay pinned there** while it matters. Big communities will probably have a separate
forum topic for such posts; small ones (the test community: two houses, about 100 apartments) have
one small group, where a pinned message is what people see.

## 2. Goals, non-goals, anti-goals

### Goals

1. An admin can mark a post **Important** before publishing it.
2. Its Telegram copies start with the **⚠️** sign (no word, so nothing needs translating) and are
   **pinned** in every chat, topic and private chat they go to.
3. Optional **"Relevant until"** date and time: then the post unpins itself everywhere. Without it,
   it stays pinned until an admin presses **Unpin everywhere**.
4. In the cabinet an important post is highlighted and, while it is still pinned, stands **first** on
   the cabinet home.
5. The site sees it too: `feed.posts` says which posts are important and until when.
6. **Pinned messages become a core bot feature**, not a Feed detail: the bot records the messages it
   pins and can unpin them later, through the outbox.

### Non-goals

- A separate "announcements" module, categories (water / power / meeting), or per-type icons.
- Read receipts, an "I've read it" button, re-sending to people who did not read.
- Web Push, SMS, calls. Telegram stays the push channel.
- Editing or deleting Telegram copies when a post is edited (as in the Feed today).
- Marking a post important **after** it is published (it would mean pinning old copies).
- An unpin button for pages sent with "Pin" (§6 records them, so this is cheap later, but the UI is
  not part of this work).
- Linking an announcement to a poll. A "Polls and votes" module is being designed separately; if a
  meeting announcement should point to a vote, the post's text can carry the vote's link for now.

### Anti-goals

- Storing the id of every message the bot sends. Only pinned messages are recorded.
- A stale pin: an announcement that stays pinned for weeks after the water came back teaches people
  to ignore pins.
- Pinning that makes a sound on top of the post itself.

## 3. Approaches

Common to both: a post gets `important` and `relevant_until`; the pin is set at send time
(`OutMessage.Pin`, already used by **Pages → Send to chat**); a timer unpins at "relevant until".
The difference is where pins are kept and who removes them.

1. **Pins as a core bot feature — chosen.** When the outbox worker pins a message, it records it in
   a core table of pinned messages, by the row's origin. Unpinning is queued in the **outbox** like
   a send, so it gets retries, Telegram rate limits and per-chat order for free (the bot never
   tries to unpin a message it has not sent yet). The Feed only asks "unpin everything of
   `feed:5`". Pages pins get recorded too, so unpinning them later needs no rework.
2. *Dropped:* **pins kept inside the Feed**, removed by its own job outside the outbox. About the
   same amount of code, but its own retries and rate limiting, and Pages pins stay unrecorded.
3. *Dropped:* **sending important posts outside the outbox** to get the message id right away.
   Publishing would wait for Telegram and lose retries.

The owner chose 1.

## 4. The post

- `feed_posts` gains `important INTEGER NOT NULL DEFAULT 0` and `relevant_until TEXT NULL`, and
  `unpinned_at TEXT NULL` (when it was unpinned, by the button, by the date, or by deletion).
  Migration **`0016_feed_important_pins.sql`** (with §6's table).
- Domain: `FeedPost.Important bool`, `RelevantUntil *time.Time`, `UnpinnedAt *time.Time`.
  `PostInput` gains `Important *bool` and `RelevantUntil` (nil leaves it as it is, like `LabelIDs`).
- A post is **pinned** (active) when it is important, published, not deleted and `unpinned_at` is
  null. "Relevant until" in the past is handled by the timer (§7), which sets `unpinned_at`.
- **Important** can change only while the post is a draft (`labelIds`-style validation error
  `important: "published"` after). **Relevant until** can be set, changed or cleared while the post
  is a draft or pinned; it must be in the future (`relevant_until: "past"`). After unpinning it is
  read-only.
- Publishing an important post with no labels is allowed: it is then important in the cabinet and
  on the site only (nothing to pin).
- Audit: `feed.post_published` details gain `"important": true`; `feed.post_updated` lists
  `relevant_until` among changed fields; new **`feed.post_unpinned`** with `{"by": "admin" | "date" |
  "delete", "places": n}`. An unpin by date is done by the module's service account
  (`ModuleActor("feed")`), so the audit shows **Module "Feed"**.

## 5. Telegram copy

- An important post's message text is `"⚠️ " + body` (also as a photo caption). The body limits stay
  as they are (4000, or 1000 with an image); the two extra characters fit Telegram's limits.
- `Pin: true`. The pin is silent (`disable_notification`, as today): the copy itself already makes a
  sound.
- The bot needs the **Pin messages** right in a group or forum. Without it, the copy is still sent
  and the row ends **sent** with the pin error (`SendSentWarning`, as today); the delivery block
  shows "sent, not pinned: <reason>". Bots may pin in private chats without any right.
- In a forum, the copy is pinned in its topic.

## 6. Pinned messages (core)

- **`pinned_messages`** table: `id`, `origin` (the outbox origin, e.g. `feed:5`, `pages:3:…`),
  `messenger`, `chat_id`, `thread_id`, `message_id`, `outbox_id` (nullable, `ON DELETE SET NULL`),
  `pinned_at`, `unpinned_at` (nullable), `unpin_error` (text, default ''). Index on `origin`.
- **The message id:** `Messenger.Send` returns what it sent: `Send(ctx, to, m) (SentMessage,
  error)` with `SentMessage{ID string}`. The outbox worker, after a successful send of a row with
  `Msg.Pin`, inserts a `pinned_messages` row. A `SendSentWarning` whose pin Telegram refused (no right) records
  nothing; one where the pin call timed out or hit a network error is recorded (see §9).
  Rows without `Pin` record nothing: the owner's rule is "store only what we may unpin".
- **Unpinning goes through the outbox.** The outbox payload gains an action: an unpin row is an
  `OutboxItem` whose `Msg.Unpin` names the origin to unpin (the text is empty). The worker, on such
  a row, looks up the not-yet-unpinned `pinned_messages` of that origin **in that chat and thread**
  and calls the new `Messenger.Unpin(ctx, to, messageID)` for each, then sets `unpinned_at`.
  Because the outbox sends one chat's rows strictly in order, an unpin queued while the pin copy is
  still pending runs after it and finds the freshly recorded pin.
- **`Notifier.Unpin(ctx, origin)`** queues one unpin row per place the origin may be pinned in:
  every place with a not-yet-unpinned `pinned_messages` row of the origin, plus every place with a
  still **pending** outbox row of the origin that has `Pin`. It returns how many it queued.
- Telegram answers to unpin: "message to unpin not found" or a deleted message means it is already
  gone, so the pin counts as unpinned; a missing right or a chat that is gone is a permanent failure
  kept in `unpin_error` and shown on the post (the admin unpins by hand). Retries as for sends.
- A muted chat: the worker today fails rows for muted chats. **Unpin rows are not skipped in muted
  chats** (removing our own pin is never noise).
- Cleanup: `pinned_messages` rows unpinned more than 30 days ago are deleted with the outbox's
  daily clean. Pinned ones are kept as long as they are pinned.
- `docs/development.md` describes the table and the unpin flow next to the outbox.

## 7. Unpinning

Three ways, all ending in `FeedService.Unpin(ctx, id, by, actor)`: sets `unpinned_at`, calls
`Notifier.Unpin(ctx, "feed:<id>")`, writes the audit, refreshes `feed.posts`. Unpinning an already
unpinned post is a no-op.

1. **Button "Unpin everywhere"** on a pinned post in the admin panel (with a confirmation).
2. **Relevant until** passes: a small **feed timer** (ticker like `PenaltyWorker`, every minute)
   finds pinned posts whose `relevant_until` has come and unpins them as Module "Feed".
3. **Deleting** a pinned post unpins it too (a deleted post must not stay pinned in Telegram).

While the Feed module is **off**, its timer does nothing; posts whose date passed meanwhile are
unpinned when it is turned on again (the timer catches up). Pins already in Telegram are not touched
by turning the module off.

## 8. Where it shows

### Admin panel (Community → Feed)

- Post editor: a switch **Important ⚠️** ("pinned in Telegram, first in the cabinet") and, when it
  is on, a date-time field **Relevant until** (optional, the admin's local time, stored UTC), with
  the hint "without a date, the post stays pinned until you unpin it". Both are read-only after
  publishing, except "Relevant until" while the post is pinned.
- Posts list: ⚠️ next to important posts and a status **Pinned until 18:00, 3 Dec** /
  **Pinned** / **Unpinned**.
- Post page: **Unpin everywhere**; the delivery block shows per place whether the copy is pinned,
  not pinned (with the reason) or unpinned (and an unpin error if there was one).
- Feed settings: unchanged.

### Cabinet

- A post card of an important post has the ⚠️ icon (with a localized accessible name "Important")
  and, while it is pinned, a coloured border/background (Mantine orange or red, both themes) and
  "Until 18:00, 3 Dec" when it has a date.
- **Cabinet home:** the "Latest news" card shows pinned posts first (all of them, newest first),
  then the latest everyday posts up to the usual 3. A pinned post appears once.
- `/my/feed` stays chronological (an archive), with important posts marked; an unpinned important
  post keeps its ⚠️ but loses the highlight.
- The API (`GET /api/v1/feed/posts`, `/feed/posts/{id}` and the admin post DTO) gains `important`, `relevantUntil`, `pinned`.

### Site (data space)

- `feed.posts` gains columns `important` (bool) and `until` (text, ISO, empty when none) and
  `pinned` (bool). `EnsureOwnedTable` updates the columns at startup. Pinned posts are always among
  the rows even when older than the latest 20 (so a site can show them on top).
- `internal/mcpserver/guide.md` and `docs/mcp.md` (EN, UK) describe the new columns with a small
  example "show pinned posts in a banner".

## 9. Calls the builder made (owner may revisit)

- Pins are silent; the copy makes the sound.
- Important is chosen before publishing and fixed afterwards; "Relevant until" can still change
  while pinned.
- Copies go pinned also to private chats of people with the label.
- Deleting a pinned post unpins it.
- On the cabinet home pinned posts come first; the full feed stays chronological.
- After unpinning, a post keeps ⚠️ but not the highlight.
- Unpin is not skipped in muted chats.
- The feed timer ticks every minute.
- Unpin rows share the post's origin but are left out of **Delivery to Telegram** and its counts;
  per-place pin state comes from `pinned_messages` (so it stays visible after the outbox drops the
  post's send rows at 30 days).
- "Relevant until" in PATCH: absent leaves it, `null` clears it, a value sets it.
- Cabinet home: all pinned posts on top, then the latest 3 posts minus the pinned ones. The cabinet
  API gets a way to fetch pinned posts on their own (e.g. `GET /api/v1/feed/posts?pinned=1`), since
  a pinned post may be older than the first page.
- Publishing a draft whose "Relevant until" has already passed is refused (`relevant_until: "past"`).
- When the pin call times out or hits a network error after the message was sent, the pin is
  recorded anyway (the message id is known), so an unpin later cleans it up if Telegram did pin it;
  "not found" on unpin counts as done. A pin Telegram refused is not recorded.

## 10. Testing and verification

- Domain: important/relevant-until validation (draft vs published, past date), publish queues
  `Pin` rows with the ⚠️ text, unpin by button / date / delete, timer catch-up after the module is
  turned on, audit actors (admin vs Module "Feed").
- Outbox: a sent `Pin` row records a `pinned_messages` row; `SendSentWarning` records nothing; an
  unpin row unpins only its chat/thread's pins and sets `unpinned_at`; an unpin queued behind a
  pending pin runs after it; "not found" counts as unpinned; unpin in a muted chat is sent; cleanup.
- Telegram adapter (fake API): `Send` returns the message id for text and photo; `Unpin` calls
  `unpinChatMessage`; error classification.
- httpapi: new fields, unpin endpoint (`POST /api/v1/admin/feed/posts/{id}/unpin`), permissions.
- Web: editor switch and date, list status, unpin button, cabinet card highlight and home order,
  en/uk locale parity.
- `feed.posts` columns and pinned rows beyond the latest 20.
- Check in the running app; screenshots of the editor, the post page and the cabinet home at 1280 and
  375 px, light and dark.

## 11. Docs (part of the work)

Every item in EN and UK (`docs/…` and `docs/uk/…`):

- `guide/modules.md` — Feed section: important posts, pinning, "Relevant until", Unpin everywhere,
  delivery statuses. Retake `admin-feed` screenshots if the list changes visibly.
- `guide/cabinet.md` — pinned posts first on **Latest news**; retake the cabinet home screenshot
  with an important post.
- `telegram-bot-setup.md` — the **Pin messages** right for community groups and forums that get
  important posts (and pages sent with Pin).
- `mcp.md` — the new `feed.posts` columns. `guide/site.md` if it lists `feed.posts` columns.
- `docs/development.md` (EN only) — pinned messages and unpin rows in the outbox.
- README: the feature list mentions the Feed; add "important posts pinned in Telegram" there (EN
  and UK).

## 12. Left to the builder

- Exact payload shape of an unpin row and how the delivery DTO reports pin state.
- The date-time picker component and the exact wording of hints (en/uk).
- Whether the admin posts list filter gains "Important".
