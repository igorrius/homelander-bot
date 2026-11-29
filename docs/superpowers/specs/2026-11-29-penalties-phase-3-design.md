# Penalties module, phase 3 (appeals, cabinet, statistics) — design

Status: draft, agreed in conversation with the owner on 2026-11-29; awaiting approval of this document.
Parent spec: `docs/superpowers/specs/2026-11-29-penalties-module-design.md` (§8, §9, §11 item 3).
Phase 2: `docs/superpowers/specs/2026-11-29-penalties-phase-2-design.md`, merged in PR #88.

## 1. Intent

Phases 1–2 are for admins. Phase 3 is for the punished person: they can see their penalties and say "this
was unfair", and an admin answers. The community also gets anonymised numbers on how moderation goes.

## 2. Goals, non-goals, anti-goals

### Goals

1. **Appeals** from the bot ("Оскаржити" under the notice) and from the cabinet; decided by an admin in the
   panel (accept / reject with an answer); the person gets the decision from the bot.
2. **Notices about new appeals** to admins privately or to chats with chosen labels (module setting).
3. **Cabinet** page `/my/penalties` and a card on "My home" while there was a penalty in the last 90 days.
4. **Statistics**: the module's data table `penalties.stats` (month, kind, rule, count), admins-only by
   default, readable by the MCP agent like any data item.

### Non-goals

- New MCP tools. The agent reads `penalties.stats` through the existing data tools (`data_catalog`,
  `data_get`); it gets nothing else (parent spec §9).
- Escalation ladders, Telegram chat admins as issuers, content filters.
- The phase-2 deferred minors (listed in PR #88).
- Appeals by anyone other than the punished account.

### Anti-goals

- The person learning who punished them or who decided the appeal.
- Personal data in `penalties.stats` (no names, ids, texts).
- The bot writing in groups (unchanged; label notices go through the outbox, which respects chat mute).
- A text the person sends the bot for another reason being taken as an appeal.

## 3. Approaches

- **Appeal state in the database (chosen).** One table `penalty_appeals` holds the appeal and the "the bot
  waits for this person's text until T" state. Survives restarts; one migration (`0015`), needed anyway.
- In-memory wait state in the bot: lost on restart, so a person who pressed "Оскаржити" before a deploy
  would have their text answered with the help message. No saving: the table is needed for appeals anyway.
- Cabinet page and card follow the feed module's cabinet pieces; the stats table follows `pages.list`
  (`DataService.EnsureOwnedTable` / `ReplaceOwnedRows`).

## 4. Appeals

### 4.1 Who may appeal what (owner's decisions)

- Only the punished account (`messenger`, `external_user_id`): in the bot by that Telegram account, in the
  cabinet by a user whose linked channel is that account.
- Any kind of penalty, within **14 days** of `created_at`; a penalty that is **still active** (any row
  `active`) can be appealed at any time (so a ban or mute "forever" always can).
- Not appealable: a `/ban` still waiting for the admin's answer or cancelled, and a penalty Telegram refused
  in every chat (all rows `failed`): nothing happened to the person (builder's call).
- **One appeal per penalty** (builder's call; owner may revisit): after a decision there is no second appeal,
  so a rejected person cannot flood the admins. An appeal that expired before any text was written does not
  count.

### 4.2 Through the bot

```
Notice (phase 1/2 text) + inline button [Оскаржити]   (data pen:appeal:<id>; only when appealable)
Person presses → bot answers the callback and writes privately:
  «Напишіть одним повідомленням, чому покарання несправедливе (до 1000 символів). Чекаю 30 хвилин.»
Person writes any non-command text within 30 min → appeal stored as open:
  «Апеляцію прийнято до розгляду. Відповідь прийде сюди.»
```

- The callback is answered with an empty toast and the prompt goes as a separate private message:
  `handleCallback` strips a message's buttons whenever it shows an answer, and the button must stay usable.
  `pen:appeal` is routed before the admin check in `OnCallback` (the presser is the punished person).
- Pressing creates a `waiting` appeal row with `waiting_until = now + 30 min`. Pressing again while waiting
  just repeats the prompt; pressing when the penalty is no longer appealable answers a short refusal.
- In the private chat, a **non-command** text message from an account that has a `waiting` appeal not past
  its time becomes that appeal's text (trimmed; 1–1000 characters; longer → the bot asks to shorten and keeps
  waiting). Commands (`/start`, `/cabinet`, `/rules`, `/penalties`) keep working as today and do not end the
  wait. Without a waiting appeal, text gets today's help answer.
- A `waiting` row past its time becomes `expired` (worker round), and the button works again.
- The notice button is added only when the notice is sent; it lives on the message, so it may be pressed
  late — the server decides appealability at press time.

### 4.3 Through the cabinet

`/my/penalties` shows, under each appealable penalty, a textarea and "Оскаржити"; submitting creates an
`open` appeal directly, or turns a `waiting` one (from a bot press) into `open`. States shown: "Апеляція на розгляді", "Прийнято" (with the answer
if any), "Відхилено: <answer>".

### 4.4 Deciding

- Panel: a new tab **"Апеляції"** in the Penalties section — open first (oldest first), then decided (newest
  first), paged by 50. Columns: person, penalty (kind, chats), submitted, via, state. A row opens the penalty
  page.
- Penalty page: an **"Апеляція"** card with the text, when and how it came, and for an open appeal two
  actions:
  - **Прийняти** (answer optional): every `active`/`pending` row → `lifted`, `LiftReason "appeal"`, `lift`
    queued (its own path, not `Lift`: no `penalty.lifted` audit, no conflict when nothing is active); the penalty gets `annulled_at = now` ("скасовано за апеляцією"); for kinds already carried out
    (warning, kick, delete, or an expired mute) only the mark is set.
  - **Відхилити** (answer required, 1–1000 characters).
- An annulled penalty: badge "Скасовано за апеляцією" in lists and on its page; it is not counted in the
  "last 30 days" line of admin confirmations and the preview, nor in `penalties.stats`.
- The person gets the decision privately from the bot even when the "notify the person" setting is off,
  since they asked (`penalty-appeal:<id>` outbox origin; not delivered if
  they never started the bot — the panel shows delivery like the notice). The text never names the admin.
- Audit: `penalty.appealed` (actor: the person's user if linked, else the module actor, details `via`),
  `penalty.appeal_accepted`, `penalty.appeal_rejected` (actor: the admin, details `via: panel`, answer).
- Any active Homelander admin may decide, including the one who issued the penalty (small communities).

### 4.5 Notices about new appeals (owner: option C)

Module setting `appealsTo`:
- `"admins"` (default): each active admin with a linked Telegram account gets a private message;
- `"labels"` with `appealLabelIds` (one or more): one message per label through `Notifier.SendToLabel`, as
  applications do. When every chosen label is gone, it falls back to `"admins"`.

Message: who (name snapshot), what penalty, the appeal text (cut to 500 characters), and a URL button
"Відкрити в панелі" to the penalty page. Only an admin chat should carry the label: the settings say so.

## 5. Cabinet

- `GET /api/v1/me/penalties` (signed-in user; module off → 404): penalties of the user's linked accounts,
  newest first, up to 50, each with kind, chats (titles), start, current end, state (incl. annulled), rule
  citation (number, text, URL; no URL for an admins-only rules page), note, and `appeal` (state, answer,
  dates) plus `appealable` and `appealUntil`. No evidence, no issuer.
- `POST /api/v1/me/penalties/{id}/appeal` body `{text}` → the appeal; refusals: not yours → 404, not
  appealable → 409 `not_appealable`, text → 422.
- Home card `PenaltiesCard` (registered in `cabinetHomeCards` after `feed`): shown only when the module is on
  and the user has a penalty created in the last 90 days, **or** a penalty still active, **or** an open appeal
  (so a four-month-old mute "forever" can still be appealed from the cabinet; builder's call); shows the latest one or two lines and "Переглянути".
  No permanent nav entry (parent spec §8).
- The bot's notice keeps the button and gets no cabinet link (unregistered people cannot open it).

## 6. Statistics

- Data table `penalties.stats`, owner `penalties`, created by the module's `Ensure`, default visibility
  **admins** (admins may widen it; parent spec §9).
- Columns: `month` (text `2026-11`), `kind` (text: warning, mute, no_media, kick, ban, delete), `rules`
  (text: the rules page's slug or "" — "3.1" of two different pages are different rules), `rule` (text: the
  item number or ""), `count` (number).
- Counted: penalties that took effect (not a waiting or cancelled `/ban`, not failed in every chat), not
  annulled, grouped by the month of `created_at` (UTC), kind, rules page and `rules_anchor`. The same
  penalties are the ones counted in the admins' "last 30 days" line. Last 24 months; if that still exceeds the 1000-row table
  limit, the oldest months are dropped first.
- Rewritten whole (`ReplaceOwnedRows`) after every change that moves a count: issue (non-waiting), ban
  confirmation, appeal accepted, and a worker round that marked rows failed (the worker gets a hook).

## 7. Data model

Migration `0015_penalty_appeals.sql`:

```sql
ALTER TABLE penalties ADD COLUMN annulled_at TEXT;
CREATE TABLE penalty_appeals (
  id INTEGER PRIMARY KEY,
  penalty_id INTEGER NOT NULL REFERENCES penalties(id) ON DELETE CASCADE,
  via TEXT NOT NULL CHECK (via IN ('telegram','cabinet')),
  state TEXT NOT NULL CHECK (state IN ('waiting','open','accepted','rejected','expired')),
  text TEXT NOT NULL DEFAULT '',
  waiting_until TEXT,
  answer TEXT NOT NULL DEFAULT '',
  decided_by INTEGER REFERENCES users(id),
  decided_at TEXT,
  created_at TEXT NOT NULL
) STRICT;
CREATE UNIQUE INDEX penalty_appeals_one ON penalty_appeals(penalty_id) WHERE state <> 'expired';
CREATE INDEX penalty_appeals_state ON penalty_appeals(state, created_at);
```

Settings JSON gains `appealsTo` (`"admins"` | `"labels"`) and `appealLabelIds` (`[]`).

## 8. Bot texts (keys; exact copy left to the builder)

`bot.penalty.button.appeal`, `bot.penalty.appeal.prompt`, `.tooLong`, `.received`, `.notAppealable`,
`.already`, `.accepted` (with optional answer), `.rejected` (with answer), `bot.penalty.appeal.toAdmins`
(name, penalty, text) with `bot.penalty.button.openPanel`. Ukrainian and English.

## 9. Constraints

- Every schema change is a new migration: `0015` (main has `0014_chat_mute.sql`).
- UI and bot texts through i18n, Ukrainian default; docs in English; no real names or ids in fixtures.
- New pages (Appeals tab, the appeal card on the penalty page, settings additions, `/my/penalties`, the home
  card): screenshots at 1280 and 375 px next to existing pages; nothing misaligned.
- PR into `main` (#88 is merged); the owner merges.

## 10. Left to the builder

Exact texts; component split; the outbox origin names; how the cabinet card words one vs several penalties;
test layout.

## 11. Calls made in this design that the owner may revisit

- One appeal per penalty in total (no second appeal after a decision).
- An active penalty can be appealed at any time, not only a ban forever.
- The bot waits 30 minutes for the appeal text; texts up to 1000 characters.
- Any admin may decide, including the issuer.
- Annulled penalties drop out of the 30-day counts and the statistics.
- Stats keep 24 months; months are UTC; a stats row names the rules page by slug.
- A penalty refused by Telegram in every chat is not appealable and not counted.
- The home card also shows while a penalty is active or an appeal is open.
- The cabinet home card shows only while there was a penalty in the last 90 days; no nav entry.
