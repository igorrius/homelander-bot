# Penalties (moderation) module — design

Status: approved by the owner on 2026-11-29.
Related: chat rules spec on branch `claude/chat-rules-011dcc`
(`docs/superpowers/specs/2026-11-29-chat-rules-design.md`, §7 "Citing rules").

## 1. Intent

In house chats someone sometimes gets personal and insults neighbours. Today the initiative group in the
owner's own house handles that with a third-party bot: the offending messages are deleted quickly and the
person gets a 24-hour "ban". The owner wants Homelander to have the full set of these tools, so a community
does not need a second bot and every action is recorded in one place (audit log, user card).

A built-in module **"Penalties"** (`penalties`) that can be switched on and off. While it is on, Homelander
admins can, from the chat itself or from the admin panel:

- warn a person,
- mute them for a while (they read but do not write), or forbid media only,
- delete the offending message, or all their recent messages,
- kick or ban them, for a while or forever,
- lift any of this early.

Penalties expire by themselves. The person is told privately what happened and why, with a link to the
broken rule, and can appeal.

## 2. Goals, non-goals, anti-goals

### Goals

- Penalties given by **replying to a message in the chat** with a short command, and from the admin panel.
- Only **Homelander admins** (active user with `IsAdmin` and a linked Telegram account) may give or lift
  penalties. Telegram chat admins who are not Homelander admins cannot. (Owner: chat admins are expected
  to be the people who bring Homelander into their chat; revisit if other cases appear.)
- **Our database is the source of truth.** Telegram actions run through a queue with retries; expiry is
  done by us (Telegram's `until_date` is set too, as a backup). Changes made by hand in Telegram are
  noticed and written into the history.
- A penalty can **cite a rule** (page + edition + item) from the chat rules module.
- History per person: on the user card for registered users, and on a person page for Telegram accounts
  that are not registered.
- Evidence: a copy of the punished message, visible to admins only.
- Appeals by the person, decided by an admin.
- Anonymised statistics in the data space, readable by the MCP agent.
- Its own service account in the audit log for things the module does by itself (expiry, reconciling).

### Non-goals (now)

- **Automatic escalation** ("3 warnings → mute"). In v1 the admin decides every time; the bot only shows
  how many warnings and mutes the person had in the last 30 days. Ladders can come later as a module
  setting on the same penalty records (owner chose this, option B).
- **Pre-moderation.** Telegram has no "hold for approval"; a message can only be deleted after it is
  posted. We do not pretend otherwise.
- Automatic content filters (bad words, links, spam detection).
- Penalties per forum topic: Telegram restrictions are per chat, a mute covers every topic.
- Slow mode: bots cannot set it.
- Penalties in channels (members do not write there).
- MCP proposing or reading individual penalties.
- Telegram chat admins (who are not Homelander admins) giving penalties.

### Anti-goals

- The bot starting conversations in the group. Today it never writes in groups; it stays that way. It
  deletes commands and acts silently; everything it has to say goes to private chats.
- Collecting group message texts. Only the punished message is copied; the 48-hour log keeps message ids,
  not text.
- A history that says "muted" while the person can actually write (or the other way round).
- Personal data reaching the AI agent.

## 3. What Telegram allows (research, Bot API docs read 2026-11-29)

| Tool | Method | Where | Notes |
|---|---|---|---|
| Mute / media-only / any rights | `restrictChatMember` + `ChatPermissions` | **supergroups only** | `until_date` < 30 s or > 366 days from now = forever. Lift by passing all permissions true. Use `use_independent_chat_permissions=true`. |
| Ban | `banChatMember` | groups, supergroups | `until_date` works in supergroups only (in a basic group a ban is forever until unbanned). In supergroups `revoke_messages` is always true: **all the person's messages in the chat are deleted.** |
| Unban / kick | `unbanChatMember` | supergroups | Unbanned user does not come back by themselves. Kick = ban + unban (without `only_if_banned`). Use `only_if_banned=true` to lift a ban. |
| Delete | `deleteMessage`, `deleteMessages` (≤100 ids) | all | Only messages **younger than 48 hours**. |

- The bot must be a chat admin with **`can_restrict_members`** (mute, ban) and **`can_delete_messages`**.
  An admin bot receives all group messages regardless of privacy mode.
- The bot cannot restrict the chat owner or chat admins.
- Anonymous admins post as `GroupAnonymousBot` (`from.id = 1087968824`) with `sender_chat` = the chat: the
  bot cannot tell who they are.
- Member changes arrive as `chat_member` updates only when the bot is an admin **and** `chat_member` is
  listed in `allowed_updates` (it is not today: `internal/messenger/telegram/updates.go`).
- There is no method that lists all members of a group.
- A bot can write to a person privately only if that person has started the bot.

## 4. Approaches considered

- **A. Telegram keeps the penalties.** Send one restriction with `until_date`, only record it. Simplest, but a
  failed call or a manual unmute leaves our history wrong; "forever" beyond 366 days and timers for
  warnings and appeals do not exist in Telegram.
- **B. Our database is the source of truth, a background worker carries out actions (chosen).** Same idea
  as the outbox. Retries, expiry by us, reconcile from `chat_member` updates. More code, but the history
  matches reality, and later escalation ladders build on the same records.
- **C. Through future flows / WASM modules (M3/M5).** Those are not built; penalties would wait for them.

Owner picked **B**.

Also decided: issuing from a **private chat with the bot** is not offered. A message forwarded to the bot
does not tell which chat and message it came from, so the bot could not delete it or know the chat. The
private chat is for confirmations, the list of active penalties, lifting and appeals.

## 5. Model

### Who is punished

A penalty is on a **Telegram account** (`messenger`, `external_user_id`), not on a Homelander user. The
offender may not be registered at all. At read time we look the account up in `channels`: if it is linked
to a user, the penalty shows on that user's card. When someone registers later, their history appears.
We keep a snapshot of the display name and username at the time of the penalty.

### Records

- **`penalties`**: id, kind, messenger, external_user_id, name/username snapshot, starts_at, ends_at as
  issued (null = forever; null and meaningless for warnings/deletes), rule citation
  `(rules_page_id, rules_edition, rules_anchor)` all nullable, admin note, evidence (see below), issued_by
  (user id), issued_via (`telegram` | `panel`), source chat and message id, created_at.
  - kinds: `warning`, `mute`, `no_media`, `kick`, `ban`, `delete` (a delete-only record, so deletions are
    in the history too).
- **`penalty_chats`**: one row per penalty per chat, with **its own** state, ends_at, lifted_by /
  lifted_at / lift_reason. A penalty covering three chats can be lifted in one of them (`/lift` acts on
  "this chat"), unmuted by hand in another, and refused by Telegram in a third; each row shows its own
  truth. The penalty's overall state shown in lists is derived (active while any row is active).
  - states: `active`, `expired`, `lifted` (by an admin), `lifted_in_telegram` (someone changed it in
    Telegram by hand), `replaced` (a newer penalty of the same kind took over), `failed` (Telegram
    refused, e.g. the person is a chat admin).
- **`penalty_actions`**: the queue the worker carries out, one row per Telegram call per chat (restrict,
  lift, ban, unban, delete messages, notify person). Same fields and backoff as the outbox
  (`attempts`, `next_attempt_at`, `last_error`, state). A failed action marks its `penalty_chats` row.

### Overlapping penalties (builder's call)

- A new penalty of the **same kind** for the same person in the same chat **replaces** the active one:
  the old row becomes `replaced`, the new one carries its own end time. "Extend" is a replace with a later
  end.
- **Different kinds stack** (e.g. `no_media` + `mute`, or `ban` on top of `mute`). What is applied in
  Telegram is always computed from **all active rows** of that person in that chat: when one ends, the
  worker restores only the rights no other active row takes away. Never "all permissions true" while
  another restriction is active.
- Reconcile uses the same computation: a `chat_member` change is "lifted in Telegram" only for rows whose
  rights the person now has again.

### Module switched off (owner's decision)

Active penalties run to their end. Switching the module off stops new penalties, hides the commands and
the admin section, and stops the group sink (the 48-hour log and seen members). The worker and the
`chat_member` reconcile keep running while any `penalty_chats` row is active, so timed bans and bans longer
than 366 days are still lifted on time. Turning the module on again shows everything as it is.
- **`penalty_appeals`**: penalty id, text, created_at, state (`open` | `accepted` | `rejected`), decided_by,
  decided_at, answer.
- **`chat_recent_messages`**: chat id, message id, thread id, from external user id, at. Only for accepted
  chats, only while the module is on; rows older than 48 hours are deleted (Telegram cannot delete older
  messages anyway). No text. Used by "delete their last N hours".
- **`chat_members_seen`**: chat id, external user id, name, username, last_seen_at. Filled from group
  messages; lets an admin pick an unregistered person in the panel. *(Builder's call; owner may revisit.)*

The citation follows the rules spec §7: store `(page_id, edition, anchor)`, validate with
`SimplePageService.Resolve` when the penalty is written, show `ResolvedRef.URL` and "п. 3.1". The rules for
a chat come from `RulesFor(chatID, topicID)`.

### Evidence

When an admin replies to a message, the bot copies that message's text or caption, its kind (text, photo,
sticker, voice, …), date and chat into the penalty before deleting it. No media files are stored. Visible
to admins only. *(Owner chose option B: copy of the punished message + 48-hour id log.)*

## 6. Telegram side

### Commands (reply to the offending message)

```
/warn  [rule] [note…]
/mute  <duration> [rule] [note…]      — reads, cannot write
/media <duration> [rule] [note…]      — can write text, no media/stickers/links
/del   [rule]                         — delete the replied message only
/purge <hours> [rule]                 — delete their messages of the last N hours (≤ 48)
/kick  [rule] [note…]
/ban   [duration] [rule] [note…]      — no duration = forever
/lift                                 — lift this person's active penalties in this chat
```

- Duration: `30m`, `2h`, `1d`, `7d`, `forever`. Minimum 5 minutes (below 30 s Telegram would read it as
  forever). Longer than 366 days is allowed: Telegram gets "forever", our worker lifts it.
- Rule: an item number of the chat's current rules ("3.1"), checked against `RulesFor` + `Resolve`. Unknown
  number → the command is refused with a private explanation. Until the chat rules module is merged
  there is no rule argument: everything after the duration is the note, and no half-filled citation is
  ever stored (builder's call).
- **`/ban` asks first (owner's decision).** In a supergroup every ban deletes all the person's messages in
  the chat, ever. So `/ban` does not act at once: the bot deletes the command and writes to the admin
  privately: "A ban deletes every message of this person in the chat. A mute for the same time instead?"
  with buttons **"Ban"** and **"Mute instead"**. The replied message is copied as evidence at once (it may
  be gone by the time the admin answers). The question expires after 10 minutes *(builder's call)*. The
  panel's issue modal shows the same warning. All other commands act at once. Buttons need
  `callback_query` in `allowed_updates`.
- `mute`, `media`, `kick` and `ban` also delete the replied message. `warn` does not delete by default.
  *(Builder's call.)*
- The bot always deletes the command message itself, so the chat shows nothing.
- The issuing admin gets a private confirmation: who, what, until when, which rule, with buttons
  "Lift" and "Extend" *(builder's call on the exact buttons)*, plus "this person had 2 warnings and 1 mute
  in the last 30 days".
- Commands work as `/mute` and `/mute@botname`. The bot registers no group command menu, so residents do
  not see them.

### Refusals (all answered privately to the sender, the command is deleted)

- Sender is not a Homelander admin → command deleted silently, nothing else.
- Sender is an anonymous admin → command deleted; there is no private chat to answer to, so nothing is
  said. The admin guide says to turn anonymity off. *(If the bot can identify the admin later, e.g. through
  a linked admin's own session, that is a later improvement.)*
- Target is the chat owner, a chat admin, or the bot → refused.
- Chat is a basic group → `mute`, `media`, `kick` and `ban` are refused with "convert the chat to a
  supergroup" (Telegram has no unban, timed ban or restriction there). `warn`, `del` and `purge` work
  (builder's call).
- The bot lacks `can_restrict_members` / `can_delete_messages` → refused with which right to grant.
- Module is off → commands are ignored (deleted only if the sender is a Homelander admin).

### Telling the person

Unless the module setting is off, the person gets a private message: what (mute until 14:30), which rule
(item number, its text from `Resolve`, link), the admin's note if any, and an **"Appeal"** button. If the
person never started the bot, Telegram refuses; the penalty shows "not delivered" and nothing else happens.
Who gave the penalty is **not** shown to the person *(builder's call; owner may revisit)*.

### Private chat with the bot (admins)

`/penalties` lists active penalties in the admin's chats, each with "Lift". Appeal notices arrive here too.

### Rights and updates

- `BotRights` gains `CanRestrict` and `CanDelete`, read from the bot's membership
  (`internal/messenger/telegram/chats.go` `rights`). The Chats page shows a warning on chats where the
  module is on and a right is missing.
- `allowed_updates` gains `chat_member`. When a member with an active mute/ban in our records becomes free
  in Telegram and the change was not made by our bot, the penalty becomes `lifted_in_telegram` with the
  Telegram actor's id in the history. When someone restricts by hand in Telegram, we do **not** create a
  penalty *(builder's call: we only track what we issued)*.
- Group messages from accepted chats go to a new sink that fills `chat_recent_messages` and
  `chat_members_seen` and parses commands. It replaces `NopSink` while the module is on.

## 7. Admin panel

A new section **"Покарання"** in the admin menu, shown when the module is on (`ModuleOff` otherwise),
following existing patterns (PageHeader actions, tabs like the Site page):

- **Active**: person, kind, chats, until, rule, issued by; actions "Lift", "Extend".
- **History**: all penalties with filters (person, chat, kind, period).
- **Appeals**: open first; each opens the penalty with evidence and the appeal text; "Accept" (lifts it)
  or "Reject" with an answer.
- **Issue** (PageHeader button): modal with person (search registered users with a linked Telegram
  account and recently seen chat members), chats (default: all accepted chats where the person was seen;
  can pick several or all), kind, duration, rule item (picker from the outline of the chat's rules), note.
  Panel penalties have no evidence unless an admin pastes a note.
- **Settings** (module settings, stored in the module's `Settings` JSON): notify the person (on), default
  durations offered, where appeal notices go (a label, like notifications for applications).
- **Penalty page**: everything about one penalty: per-chat status from its actions, evidence, citation
  (with "old edition" when `IsCurrent` is false), appeal, its audit entries.

**User card**: a "Penalties" tab (with a count) when the module is on. For an unregistered account, a
**person page** keyed by Telegram id shows the same.

Before handing over any page: screenshots at 1280 and 375 px next to existing pages.

## 8. Resident side

- Cabinet page `/my/penalties`: the resident's active and past penalties, with rule links, and an appeal
  form for active ones. Reached from a card on "My home" that appears only when the resident has a penalty
  in the last 90 days *(builder's call: no permanent nav entry)*.
- Appeal from the bot's "Appeal" button: the bot asks for a few sentences and stores them. Unregistered
  people can appeal only this way.
- One open appeal per penalty.

## 9. MCP and data space

The module owns a data table **`penalties.stats`**: month, kind, rule anchor, count. No names, ids or
texts. Default visibility **admins** *(builder's call: in a small house counts can point at a person; an
admin can widen it)*. The MCP agent reads it like any other data item; it gets no other access.

## 10. Service account and audit

No service-account mechanism exists yet. This module introduces it for all modules. A user row would need a
phone and a rebuilt `users` table, so a module's service account is its **code in the audit log**
(`audit_log.actor_service`, `Actor.Service`, `ModuleActor(code)`); the audit shows "Module «Penalties»".
(Changed while planning phase 1; the owner did not object.) Audit actor:

- an admin acting (panel or Telegram) → the admin, with `via: telegram|panel` in details;
- the module acting by itself (expiry, reconcile from Telegram, delivery failures) → the module's service
  account.

Audit actions: `penalty.issued`, `penalty.extended`, `penalty.lifted`, `penalty.expired`,
`penalty.lifted_in_telegram`, `penalty.failed`, `penalty.messages_deleted`, `penalty.appealed`,
`penalty.appeal_accepted`, `penalty.appeal_rejected`. Target `penalty:<id>`; when the account is linked,
details carry the user id so the user card's audit tab can show them *(builder may instead extend the
audit filter)*.

## 11. Phases

The scope is large; three PRs, each useful on its own.

1. **Core and Telegram.** Service accounts for modules; module registration; bot rights tracking and
   `chat_member` updates; group sink with the 48-hour id log and seen members; `penalties` +
   `penalty_actions` + worker (apply, expire, retry, reconcile); reply commands; private confirmations to
   admins and notices to the person; evidence; the `/ban` confirmation. Admin section with Active and
   History, Lift; Penalties tab on the user card; person page. The citation columns exist but stay empty
   until the rules module is merged.
2. **Panel issuing and rules.** Issue modal with person picker and multi-chat scope; extend; rule picker
   and `Resolve` validation (needs the chat rules module merged); module settings. *Built as designed in
   `2026-11-29-penalties-phase-2-design.md`: the issue form is its own page with a preview, and "extend"
   became "change end" on the same record instead of a replace.*
3. **Appeals, cabinet, stats.** Appeals via bot and cabinet, Appeals tab, appeal notices to a label;
   `/my/penalties`; `penalties.stats` data table. *Built as designed in
   `2026-11-29-penalties-phase-3-design.md`: appeal notices go to admins privately or to chosen labels, and
   an accepted appeal annuls the penalty.*

Later: escalation ladders (option C from the brainstorm: configurable, off by default), Telegram chat admins
as issuers, content filters.

## 12. Constraints

- Docs English; UI and bot texts in i18n, Ukrainian default, English too.
- Every schema change is a new migration. The chat rules branch takes `0012`; whichever merges second
  renumbers.
- The repo is public: no real names or chat ids in fixtures.
- `main` is PR-only; each phase is its own PR.

## 13. Left to the builder

Table and column names; exact command parsing and aliases; button set on confirmations; worker interval
and backoff (reuse the outbox's); how `chat_members_seen` is pruned; page layouts within existing
patterns; the exact texts.

## 14. Calls I made that the owner may revisit

- `chat_members_seen` table, so the panel can find unregistered people.
- `/warn` does not delete the message; the other kinds do.
- The person is not told which admin punished them.
- No permanent cabinet nav entry for penalties.
- `penalties.stats` visible to admins by default.
- Manual restrictions made in Telegram are not turned into penalties; only manual lifts of ours are tracked.
- A Homelander admin who is not a Telegram chat admin can be punished like anyone else.
- State per chat (`penalty_chats`); same kind replaces, different kinds stack.
- In basic groups only `warn`, `del`, `purge`.
- No rule argument before the chat rules module is merged.
- The `/ban` confirmation expires after 10 minutes.

## 15. Owner's decisions (brainstorm 2026-11-29)

- Penalties on Telegram accounts, visible on user cards when linked.
- Only Homelander admins issue penalties.
- No automatic escalation in v1; the bot shows recent history (option B).
- Evidence: copy of the punished message + 48-hour id log without text (option B).
- MCP gets anonymised statistics only.
- Approach B: our database is the source of truth, a worker carries out actions.
- `/ban` asks for confirmation and offers a mute instead.
- Switching the module off lets active penalties run to their end.
