# Penalties module, phase 2 (panel issuing and rules) — design

Status: draft, agreed in conversation with the owner on 2026-11-29; awaiting approval of this document.
Parent spec: `docs/superpowers/specs/2026-11-29-penalties-module-design.md` (§11 item 2).
Phase 1: merged in PR #86; plan `docs/superpowers/plans/2026-11-29-penalties-phase-1.md`.

## 1. Intent

Phase 1 lets admins punish only by replying in the chat, and the person is told what happened but not
which rule they broke. Phase 2 gives admins the rest of their tools: cite a rule (in chat and in the
panel), issue from the panel, change a penalty's end, see and lift their active penalties from the
private chat with the bot, and switch the notice to the person off. It also fixes the phase-1 leftovers
that are real bugs.

Appeals, the cabinet page `/my/penalties`, `penalties.stats` and MCP stay in phase 3 (owner's decision).

## 2. Goals, non-goals, anti-goals

### Goals

1. **Rule citations** in chat commands, in the panel, in the notice to the person and in the admin's
   confirmation; stored as `(rules_page_id, rules_edition, rules_anchor)`.
2. **Issue from the panel** on its own page with a live preview.
3. **Change the end** of an active penalty ("Змінити строк") on the same record.
4. **Cancel a ban waiting for confirmation** from the penalty page.
5. **`/penalties`** in the admin's private chat with the bot.
6. **Module settings**: notify the person (on/off), quick durations for the panel.
7. **Leftovers**: kick whose unban fails; a confirmed `/ban` (or its mute) runs from the confirmation; `via`
   on lift audits; paging instead of the 200 cap.

### Non-goals (this phase)

- Appeals, `/my/penalties`, stats, MCP tools (phase 3).
- A system timezone setting: bot texts keep UTC (a system-wide change, not this module's).
- Deleting admins' commands while the module is off; feedback to people posting as a channel; keeping
  formatting on callback edits. (Deferred minors that stay deferred.)
- Escalation ladders, Telegram chat admins as issuers.
- "Extend" or "change end" from the bot.

### Anti-goals

- A citation that silently points at the wrong item: an unknown rule number refuses the command; a stored
  citation always names the exact edition.
- The bot writing in groups (unchanged).
- A form that sprawls: the issue page must sit level and tidy at 1280 and 375 px (owner's words: "щоб
  рівненько все було, щоб UX там не розповзався").

## 3. Approaches

- **Issue form — A. Own page `/admin/modules/penalties/new` with a preview (chosen by the owner).** Two
  columns at desktop width (form, preview of what the person and the admin will get), one column on a
  phone. Opened from the section header, from a person page and from the user card with the person
  prefilled. More code than a modal.
- B. A modal like "Add resident", full-screen on phones. Quicker to open, but eight fields plus the ban
  warning make it tall and leave no room for a preview.
- **Change end — on the same record (chosen by the owner)**, instead of the parent spec's "extend is a
  replace". The penalty keeps one record; each `penalty_chats.ends_at` changes; `penalties.ends_at` stays
  "as issued"; audit `penalty.extended` with old and new end. One record in the history, not two.
- Rule picker data: the panel reads the outline of the live edition of each chat's rules page through a
  new endpoint (below) rather than shipping every page's body to the browser.

## 4. Rule citations

### 4.1 In chat commands

```
/warn  [rule] [note…]
/mute  <duration> [rule] [note…]
/media <duration> [rule] [note…]
/del   [rule]
/purge <hours> [rule]
/kick  [rule] [note…]
/ban   [duration] [rule] [note…]
```

- The rule is the first token after the duration (or hours), when that token **looks like an item
  number**: `^\d+(\.\d+)*$` (`3`, `3.1`, `12.4.2`). A token that does not look like one starts the note,
  as today. Numbered list items (`3.1`) and numbered headings (`## 3. Шум` → `3`) can both be cited;
  heading-slug anchors cannot (readers see numbers, not slugs). A number readers see but that has no
  anchor of its own (`pagemd` drops duplicate anchors) is refused as unknown (builder's call).
- The number is checked against the rules of **this chat and topic**: `RulesLink`'s lookup of external
  chat/thread ids → `RulesFor(chatID, topicID)` → the page's live edition → `Resolve(PageRef{page,
  edition, anchor})`.
- Unknown number, or the chat has no rules page, or the Pages module is off → the command is refused
  (deleted, nothing done) and the admin gets a private explanation (`bot.penalty.error.rule_unknown` with
  the number; `bot.penalty.error.no_rules` when there is no page). Owner agreed: a wrong number is not
  silently kept as a note.
- `/purge 6 3.1` keeps `6` as hours (purge takes no duration), `3.1` as the rule.
- `/ban 3.1` (no duration): `3.1` is not duration-like, so it is the rule; ban is forever. `/ban 7d 3.1`
  as expected. `/ban 3` — a bare integer is a rule number, never hours (durations always carry a unit).

### 4.2 Storage and validation

- `IssueRequest` gains `Rule *PageRef`. `Issue` validates it inside the same transaction (builder's call,
  so the API cannot cite an FAQ page or an old edition):
  - the page is the rules page of at least one of the penalty's chats — the chat's own page
    (`RulesFor(chat, nil)`) or one of that chat's topic overrides;
  - the edition is that page's **live** edition at the time of issuing;
  - the anchor resolves with `Resolve` and is a numbered item or numbered heading.
  Anything else → `*ValidationError{Fields: {"rule": "invalid"}}`. A stored citation always has all three
  columns or none.
- The service needs `Pages *SimplePageService` (nil-safe: nil or module off → any rule is invalid).
- The `/ban` confirmation and "mute instead" keep the citation.

### 4.3 Where the citation shows

- **Notice to the person**: after the "what/until" line, `п. 3.1 — <item text>` and the link
  (`ResolvedRef.URL`, the exact edition). If the page is admins-only, the person gets the number and the
  text but no link. Note as today. No admin name (unchanged).
- **Admin confirmation** (private): `п. 3.1` with the link.
- **Panel**: list rows show `п. 3.1` as a link; the penalty page shows the item text, the page title, the
  link and a badge "стара редакція" when `IsCurrent` is false, "сторінку знято" when `PageGone`.
- **Text of the item at the time** is not copied into `penalties`: `Resolve` reads it from the stored
  edition, which never changes once published.

## 5. Issuing from the panel

### 5.1 Page `/admin/modules/penalties/new`

```
PageHeader: Видати покарання                                   [← Покарання]
┌ form (left, ~60%) ──────────────────────┐ ┌ preview (right, sticky) ─────────┐
│ Людина  [search: name, @nick, phone  ▾] │ │ Людина отримає:                   │
│ Чати    ☑ Будинок 1  ☑ Паркінг  ☐ ...   │ │  «Вам заборонено писати в …       │
│ Вид     [Мут|Без медіа|Попер.|Кік|Бан]  │ │   до 30.11 14:30 UTC.             │
│ Строк   [1 год][1 д][7 д][назавжди][__] │ │   п. 3.1 — Без образ…  (посилання)│
│ Пункт   [3.1 Без образ і переходу… ▾]   │ │   Нотатка: …»                     │
│ Нотатка [______________________________]│ │ (або «Пояснення вимкнено»)        │
│ ☐ Видалити їхні повідомлення за [6] год │ │ Історія за 30 днів: 2 попер., 1 мут│
│ ⚠ Бан видаляє всі повідомлення людини…  │ │                                   │
│                     [Скасувати][Видати] │ └───────────────────────────────────┘
└─────────────────────────────────────────┘
375 px: one column — form, then preview; buttons full width at the bottom.
```

- **Person**: one searchable select over (a) active users with a linked Telegram channel and (b) seen
  chat members (`chat_members_seen`), deduplicated by Telegram id; registered people show name + flat,
  unregistered show name + `@username` + "не зареєстрований". New endpoint
  `GET /api/v1/admin/penalties/people?q=` (limit 20). The issuing admin cannot pick themselves (refused
  server-side too); other Homelander admins can be punished, as in the parent spec §14.
- **Chats**: checkboxes of accepted supergroups and groups. Default: chats where the person was seen; when
  none, nothing is ticked and the admin picks. A chat that cannot take the chosen kind (basic group for
  mute/media/kick/ban, missing right) is shown disabled with the reason. When a person is picked, the
  server asks Telegram whether they are a chat admin in each chat (`IsChatAdmin`, one call per chat; a
  house has a few chats) and those chats are disabled with "адміністратор чату". `Issue` repeats the check
  for `via: panel` and refuses with `*ValidationError{Fields: {"person": "chat_admin"}}`.
- **Kind**: segmented control `warning, mute, no_media, kick, ban`. `delete` is not a kind here; deleting
  is the checkbox.
- **Duration**: quick chips from settings + "назавжди" + a free field (`30m`, `2h`, `1d`), parsed by the
  same rules (min 5 min). Hidden for warning and kick.
- **Rule**: a select of the numbered items and numbered headings (indented by level) of the rules pages of
  the ticked chats: each chat's own page plus its topic overrides' pages. One page → its items. Several →
  grouped by page title (Mantine grouped select). No rules → the field shows "правил для цих чатів немає"
  and is disabled. Optional.
- **Delete their messages for N hours** (1–48): uses the 48-hour id log per chat, like `/purge`.
- **Ban**: the warning is always visible when "Бан" is picked; issued at once (no bot question).
- **Preview**: rendered by the server (`POST /api/v1/admin/penalties/preview`), so it is the exact text the
  bot sends to the person (same i18n keys), plus the person's 30-day history. Debounced. With several
  chats the notice names the first one, as phase 1 does.
- **No Telegram confirmation to the admin** for panel issues: they are looking at the result already
  (builder's call). Chat commands keep their private confirmation.
- After "Видати": redirect to the new penalty's page.
- Entry points: `+ Видати` in the section header; "Видати покарання" on the person page and on the user
  card's Penalties tab (`?messenger=telegram&externalId=…`).

### 5.2 Service

`Issue` already takes several chats and `Via: panel`. Additions: `Rule`, `PurgeHours` (the service reads
the log per chat; panel only), and the panel ban is active at once (already so in phase 1).

## 6. Change end ("Змінити строк")

- On the penalty page, for an **active** penalty of a lasting kind (mute, no_media, ban): a small modal
  with the same duration chips/field (from now) or "назавжди", and an optional reason.
- `PenaltyService.ChangeEnd(ctx, id, newEnd *time.Time, reason string, a Actor)`: every **active** row
  gets the new `ends_at`; `apply` is queued again so Telegram gets the new `until_date`; audit
  `penalty.extended` with `old_ends_at`, `new_ends_at`, `reason`, `via: panel`. The end may be earlier
  (shortening), but at least 5 minutes from now.
- `penalties.ends_at` stays as issued; lists show the rows' current end.
- The person is **not** re-notified (builder's call; owner may revisit).

## 7. Cancel a waiting ban

A ban from `/ban` waits up to 10 minutes for the admin's answer. Its penalty page shows "Чекає
підтвердження до 14:40" and a **"Скасувати бан"** button → existing `Lift` (pending → cancelled),
audit `penalty.lifted` with `via: panel`.

## 8. `/penalties` in the private chat

- An admin (same `Issuer` check) sends `/penalties` to the bot privately → one message listing up to 20
  active penalties across all chats, newest first: person, kind, chats, until, rule. Each with an inline
  button "Зняти: <name>" (`pen:lift:<id>`, already handled). More than 20 → "ще N — у панелі" with the link.
- Non-admins get the usual unknown-command answer (whatever the bot does today for unknown commands).
- `/penalties` is not added to the bot's command menu: Telegram scopes menus per chat type, not per user,
  so residents would see it too (builder's call). The admin guide documents it.

## 9. Module settings

Stored in the module's `Settings` JSON, edited on a "Налаштування" tab of the section (pattern of the
Pages and Feed settings):

```json
{ "notifyPerson": true, "quickDurations": ["1h", "1d", "7d"] }
```

- `notifyPerson: false` → no `notify` action is queued; the penalty page shows "пояснення вимкнено"
  instead of delivery state. Existing queued notices are not cancelled.
- `quickDurations`: 1–6 items, each a valid duration (not `forever`, which is always offered).
- Saved with `ModuleService.SaveSettings` (audit `module.settings_saved`).

## 10. Leftovers fixed

1. **Kick whose unban fails.** Today `Kick` = ban + unban in one call; if the unban never succeeds the
   person stays banned forever. Fix: the worker does a kick as two steps — `apply` bans; on success it
   queues a `lift` action on the kick's row (for a kick, `lift` means unban), which retries with backoff
   **without** the action age limit. A refused unban marks the row `failed` with reason
   `refused:unban` and audits `penalty.failed`, so the admin sees it on the penalty page. Reusing the
   `lift` op needs no migration.
2. **Confirmed `/ban` runs from the confirmation.** `ConfirmBan` sets `starts_at = now` and recomputes
   `ends_at = now + (ends_at − starts_at)` for both "Ban" and "Mute instead".
3. **`via` on lift audits**: `Lift` takes `via` (telegram for `/lift` and buttons, panel for the API).
4. **Paging**: list endpoints take `limit` (≤ 100) and `offset` and return `total`; the History tab, the
   person page and the user card tab page with Mantine `Pagination` (50 per page). Active tab too.

## 11. API (new or changed)

- `GET  /api/v1/admin/penalties/people?q=` → `{items: [{messenger, externalId, name, username, userId?, flat?, chats: [chatId]}]}`
- `GET  /api/v1/admin/penalties/rules?chatId=1&chatId=2` → `{pages: [{pageId, edition, title, chatIds, items: [{anchor, text, level, kind}]}]}` (numbered items and numbered headings of the live edition)
- `GET  /api/v1/admin/penalties/people/{messenger}/{externalId}/chats` → `[{chatId, title, kind, disabledReason?: "chat_admin"|"needs_supergroup"|"no_restrict"|"no_delete"}]` (calls `IsChatAdmin`)
- `POST /api/v1/admin/penalties/preview` body = issue body → `{notice: string|null, recent: {warnings, mutes}}` (`notice` null when notices are off)
- `POST /api/v1/admin/penalties` body `{kind, messenger, externalId, chatIds, duration?: "1d"|"forever", rule?: {pageId, edition, anchor}, note?, purgeHours?}` → `PenaltyDTO`
- `POST /api/v1/admin/penalties/{id}/end` body `{duration: "1d"|"forever", reason?}` → `PenaltyDTO`
- `GET/PUT /api/v1/admin/penalties/settings` (same shape as `/admin/feed/settings`)
- `PenaltyDTO` and detail gain `rule: {pageId, edition, anchor, text, url, isCurrent, pageGone}|null`;
  detail gains `noticeOff: bool`.

## 12. Constraints

- Every schema change is a new migration. Phase 2 needs none: the citation columns exist, settings are
  module JSON, a kick's unban reuses the `lift` op. If the builder finds one is needed it is `0014_…`;
  another open branch (chat mute switch) may also take `0014`, and whichever merges second renumbers.
- UI and bot texts through i18n, Ukrainian default, English too. Docs in English.
- No real names, phones or chat ids in fixtures.
- Screenshots of the issue page, the penalty page (citation, change end, waiting ban), settings tab and
  the paged History at 1280 and 375 px next to existing pages before hand-over; nothing misaligned.
- `main` is PR-only; the owner merges.

## 13. Left to the builder

Exact texts; component split; debounce interval; how the person search ranks results; the shape of the
settings route (follow existing modules); test layout.

## 14. Calls made in this design that the owner may revisit

- Commands and the picker accept numbered items (`3.1`) and numbered headings (`3`), not heading slugs.
- A citation must be the live edition of a rules page of one of the penalty's chats.
- Panel issues send no Telegram confirmation to the admin.
- The admin cannot punish themselves; chats where the person is a chat admin are disabled.
- A person on an admins-only rules page gets the item text but no link.
- Changing the end does not send the person a new notice.
- `/penalties` lists up to 20 and is not in the bot's command menu.
- Kind "delete" is not offered in the panel as a kind; deleting is a checkbox next to any kind.
- The preview is rendered by the server so it matches the bot's text exactly.
