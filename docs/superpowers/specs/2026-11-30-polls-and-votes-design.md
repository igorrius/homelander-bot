# Polls and votes — design

- **Date:** 2026-11-30
- **Status:** Direction agreed with the owner in a brainstorm (2026-11-30). Calls the designer made
  without the owner are marked **(call)** and listed in §13.
- **Owner:** Igor Artasevych
- **Builds on:** [resident cabinet and feed](2026-11-28-resident-cabinet-and-feed-design.md),
  [user labels](2026-11-28-user-labels-design.md),
  [important posts in the Feed](2026-11-30-important-announcements-design.md) (pinned messages in
  the core, PR #111)

## 1. Intent

A community often has to ask itself a simple question: "do we buy an extra battery for the lift?",
"do we put up cameras in the yard?", "which Saturday do we clean the yard?". Today that happens in a
Telegram or Viber poll inside the house chat, where anyone in the chat can vote (tenants, relatives,
people who moved out), one flat can vote three times, and the result is lost in the chat history.

Homelander knows who is a resident, in which apartment and with which status. A built-in **Polls
and votes** module uses that: only the right people vote, a flat can count as one vote, everyone
votes in a private chat with the bot with buttons that react, the house chat sees a pinned message
with live turnout, and the result is published neatly when the poll ends. The same polls are in the
cabinet, the admin panel and (as numbers) on the site.

This is for **everyday decisions of a house without formalities**, including houses with no
residents' association at all. It is often the first step of a simple project: "do we want it?",
then a money collection (projects are a separate later module, #107).

It is **not** a legally binding general meeting of an ОСББ: that has its own regulations, votes are
weighted by area and signed with a personal key (Diia in Ukraine). That is a separate extension
(#109) on top of a premises register (#110). Here every user has signed in with their phone and a
Telegram code, which is trusted enough for internal decisions; no signature is needed.

It is a **core module** shipped with Homelander, like Feed, Pages and Penalties: Go code in the
module registry, switched on and off in **Settings → Modules**.

## 2. Goals, non-goals, anti-goals

### Goals

1. Admins create polls: a question, an optional description, answer options, who votes, how votes
   are counted, an end date, and where the announcement goes.
2. **Who votes** is a choice of residency statuses (ticks over the statuses dictionary) and houses.
3. **How votes count**: one apartment = one vote, or one person = one vote.
4. Voting happens **in the private chat with the bot**, with inline buttons that disappear on press,
   a "⏳ accepting" state, and a final "✅ vote accepted" with a **Change vote** button. No double
   behaviour: a second press, a stale message or a closed poll never changes anything by accident.
5. When a flat already voted, the next person from it is told so and asked whether to change it.
6. The **house chats** get an announcement that is **pinned** while the poll runs and **edited in
   place** with turnout (and results, if the poll shows them live); at the end it is unpinned and a
   formatted **results message** is posted.
7. Results are formatted with monospace pseudo-tables and progress bars.
8. The same polls work in the **cabinet** (vote there with the same rules) and the **admin panel**
   (create, follow, close, cancel, see who voted how, export CSV).
9. The site gets results as numbers through the data space.
10. The statuses dictionary gets a third default status, **Registered** ("Зареєстрований").
11. Everything goes to the audit log, every vote and every change of a vote included.

### Non-goals

- Area-weighted voting, quorum rules of a general meeting, e-signatures, protocols (#109).
- Apartment areas, owners' shares, non-residential premises (#110).
- Polls created or proposed by residents. Only admins manage polls.
- Free-text answers ("other: …").
- An "abstain" option in the standard set (see §4).
- Native Telegram polls (`sendPoll`).
- Voting with one tap inside the group chat.
- MCP tools to create or manage polls (an agent reads results through the data space).
- Images in a poll.
- A poll in several languages: like a feed post, the admin writes it in one language **(call)**.

### Anti-goals

- A flat that ends up with two contradicting votes, or a person who votes twice.
- A button that silently does nothing, or that changes a vote the person did not mean to change.
- Spamming: one private message per voter per poll, one reminder, no notification for every vote.
- A pinned poll that stays pinned after it ended.
- Showing who voted how to people who should only see totals; names never leave the admin panel.
- Hitting Telegram's edit limits by editing the group message on every single vote.

## 3. Approaches

1. **A built-in Go module (chosen).** Same shape as Feed and Penalties: domain service, SQLite
   tables, the outbox for Telegram, the pinned-messages core from PR #111, labels for chats, the data
   space for the site, a cabinet section, an admin page. Ships now.
2. **A WASM module on the module runtime (#4).** The runtime does not exist yet; polls would wait
   for it, and the owner wants base modules built in so the product does not get stuck in a generic
   constructor. Rejected.
3. **Native Telegram polls sent to each voter privately.** Pretty, but Telegram owns the state: no
   "your flat already voted, change it?", no "which apartment do you vote for?", votes retracted
   outside our control, nothing to show in the cabinet. Rejected.

Inside approach 1 the designer chose **(call)** to make the richer bot interaction (edit a message
step by step, replace its buttons, toggle tiles) a **general bot mechanism**, not poll-only code,
because projects and collections will need the same.

## 4. The poll

| Field | Notes |
|---|---|
| Question | required, up to 300 characters |
| Description | optional, up to 2000 characters, plain text |
| Options | **Standard: "For / Against"** (translated at render time, the admin types nothing), or **own options**: 2–10 texts, up to 100 characters each |
| Choice | single (default) or multiple, with an optional "at most N" |
| Houses | all houses (default) or chosen ones |
| Who votes | residency statuses, ticks over the dictionary; all ticked by default |
| Count | **one apartment = one vote** (default) or **one person = one vote** |
| Ends at | required date and time, in the future, at most 90 days ahead **(call)** |
| Live results | off (default): while it runs, only turnout is shown to residents and chats; on: live results |
| Open vote | off (default): residents see totals only; on: residents also see how each apartment voted (never names). **Apartment mode only** **(call)**: in person mode a per-person list would come close to naming people |
| Decision rule | optional, single choice only: option X passes when it gets ≥ N % of **all eligible units** or of **votes cast** |
| Announce to | labels whose chats and topics get the pinned announcement (like the Feed's "Also post to"); empty = no group message |
| Show on site | on (default) / off: whether the poll appears in the data item `polls.list` |

There is no "abstain": the owner's position is that residents should make up their mind about their
own house. Custom options can still include anything the admin wants.

**Eligible voter**: an active user who is a resident and has a residency in one of the poll's
houses with one of the poll's statuses. A person with residencies in two flats of those houses can
vote for each flat in apartment mode; in person mode they vote once.

**Unit**: an apartment (house + number) in apartment mode, a user in person mode.

**Eligibility is checked when a vote is cast**, not frozen at publication **(call)**: a resident
approved during the poll can vote; a residency removed during the poll leaves the votes already cast
by it in place. Someone who becomes eligible mid-poll gets **no automatic ballot** **(call)**: they
find the poll through `/polls`, the cabinet, the group's **Vote** button or the reminder, so the
module does not hook into user approval and residency changes. Turnout's denominator ("of 40 apartments") is the number of units that currently
have at least one eligible voter; at closing it is frozen into the result.

**Who sees a poll** (owner's decision): **every resident of the community** sees every published
poll — its existence, rules, turnout, results when the poll's settings allow them, and in an open
vote the per-apartment list — whatever their house or status, matching the community-wide data
visibility. Only eligible voters can vote. Per-house filters can be added later if communities ask.

## 5. Life of a poll

```
draft ──publish──▶ open ──(ends_at passes | admin closes)──▶ closed
                    │
                    └──admin cancels (reason)──▶ cancelled
```

- **Draft**: everything is editable; a draft can be deleted. Publishing checks the fields and that
  `ends_at` is in the future.
- **Open**: only the description can be corrected and `ends_at` moved **later** (extend); options,
  houses, statuses, count mode, choice and the decision rule are frozen, because votes were cast
  against them. Live results / open vote / show on site can be switched on but not off **(call)**:
  hiding something already shown is a promise broken.
- **Closed** by the scheduler at `ends_at` (a worker like the penalties worker) or early by an admin.
  Results are frozen: counts per option, turnout, denominator, decision outcome.
- **Cancelled**: results are not counted or published; the chats get a short "poll cancelled:
  <reason>" message.

## 6. Votes

- A **ballot** belongs to a unit: one row per (poll, apartment) or (poll, user). It holds the chosen
  option(s), who cast it, when, and a `version` that grows with every change.
- Every cast and change is also written to a **vote history** table (who, which unit, from what, to
  what, via Telegram / cabinet, when) and the audit log.
- **Changing a vote** is allowed until the poll closes.
- **The flat already voted.** In apartment mode, when person B from flat 12 opens the ballot and flat
  12 already has a ballot cast by A, B sees: "Flat 12 already voted: **Against** (Olena, yesterday
  18:40). Change to …?" Pressing an option then asks **"Change the flat's vote to For?" [Yes] [No]**.
  On Yes the last vote counts; A is not notified **(call)**; the history keeps both.
- **No double behaviour**, enforced on the server, not by hiding buttons:
  - pressing a button carries the poll id, the unit, the option and the ballot `version` the person
    saw; the write is a compare-and-set on that version. If someone else changed the flat's vote in
    between, nothing is written and the person gets the fresh state ("Flat 12's vote was just changed
    to For by Olena. Change it?");
  - pressing the same option twice is a no-op;
  - presses on a closed or cancelled poll, or on an old message, write nothing and replace the
    buttons with the current state;
  - presses are handled one at a time per unit (the SQLite write lock plus the version check is
    enough; no extra queue) **(call)**.

## 7. Telegram

### 7.1 What the bot needs that it does not have

Today the bot can send a message (optionally pinned, PR #111), unpin it, and answer a button under
a private message by appending one line and removing the buttons. Messages are plain text.

Polls need:

1. **Edit a message**: replace its text and buttons (`Messenger.Edit(to, messageID, OutMessage)`),
   through the outbox for group messages, directly for an answer to a press.
2. **Formatted text**: `OutMessage` gets a format flag; poll messages use Telegram HTML (`<b>`,
   `<i>`, `<pre>`), with every admin-written text escaped.
3. **Interactive answers**: instead of "a line to append", a callback handler returns what the
   message should become (new text, new buttons, or keep) plus an optional toast. The bot edits the
   message to that.
4. **Callback routing**: today one handler (penalties) gets every press. A small router by data
   prefix (`pen:`, `poll:`) lets several modules answer buttons.
5. **Deep link**: `/start poll_<id>` from a linked user opens that poll's ballot; from an unknown
   person the bot keeps today's behaviour (asks for the phone).
6. A **`/polls`** command in the private chat, in the bot's command menu.

All of it stays behind the messenger-agnostic domain interfaces, so Discord can implement it later.

### 7.2 Private ballot

On publish, every eligible voter gets one private message (through the outbox, like Feed copies to
people):

```
📊 Do we put up cameras in the yard?
Owners vote · 1 apartment = 1 vote · until 5 Dec, 20:00
Flat 12

[ For ]  [ Against ]
```

- On press, the bot first edits the message to **"⏳ Accepting your vote…"** without buttons, then
  stores the vote, then edits it to **"✅ Your vote: For"** plus **[Change vote]** (and the turnout
  line if allowed). Telegram's own button spinner covers the first moment.
- Multiple choice: options are tiles that toggle **☑ / ☐**, with **[Done]** at the bottom; the vote
  is stored on Done.
- A person with two flats first gets **[Flat 12] [Flat 47]**; the ballot message then follows that
  flat, with **[Other flat]** after voting.
- The bot records each voter's ballot message id (`poll_messages`) **(call)**, so that when the poll closes it edits
  the ballot into a short result card instead of sending a new message, and so an old ballot can be
  told from the current one.
- **Reminder**: 24 hours before `ends_at`, one private reminder to eligible voters whose unit has not
  voted yet (in apartment mode, every eligible person of a flat that has not voted). No reminder for
  polls shorter than 48 hours **(call)**.
- `/polls` lists open polls the person may vote in, each with a button that sends a fresh ballot
  (the old ballot message then answers "this is an old message" and points to the new one).

### 7.3 Group announcement

For each label in **Announce to**, its chats and topics get:

```
📊 Do we put up cameras in the yard?
Owners vote · 1 apartment = 1 vote · until 5 Dec, 20:00
Voted: 14 of 40 apartments
[ 🗳 Vote ]   ← URL button: t.me/<bot>?start=poll_<id>
```

- It is **pinned** without a sound; the pin is recorded in the core pinned-messages table (PR #111),
  origin `poll:<id>`, so unpinning reuses that code.
- Independently of the pin, the module records the **message id of every announcement and ballot it
  sends** in its own table (`poll_messages`) **(call)**: a chat where the bot may not pin still gets
  live edits, "Voting has ended" and the results. This is the module's own record of its own
  messages, not the core storing every message the bot sends (an anti-goal of the important-posts
  design). The outbox needs a general way to hand the sent message id back to the origin.
- The bot keeps editing it with turnout (and live results when on). Edits are **batched**: a poll
  whose counts changed is marked dirty, and a worker edits its group messages at most once every
  **30 seconds** **(call)**; an edit is skipped when the text did not change.
- At close: the announcement is edited into its final state ("Voting has ended"), unpinned, and a
  new **results message** is posted to the same places (not pinned **(call)**). At cancel: unpinned
  and a short "cancelled" message is posted.

### 7.4 Results message

```
📊 Results: Do we put up cameras in the yard?
Owners voted · 1 apartment = 1 vote
Voted 31 of 40 apartments (78%)

For       ███████████░░░░  24 · 77%
Against   ███░░░░░░░░░░░░   7 · 23%

Decision: passed ✅
```

- The table and bars are in a `<pre>` block so columns stay aligned on phones; the question and the
  decision line are outside it. Bars are 15 cells; long option texts are cut with "…" inside the
  table and listed in full above it when cut **(call)**.
- The decision line is there only when the poll has a decision rule.
- In an open vote the per-apartment breakdown is **not** posted in chats; it stays in the cabinet
  **(call)**.

## 8. Cabinet

- A **Polls** section (module nav entry) with tabs **Open** and **Finished**.
- A poll page shows the question, description, rules (who votes, count, until when), the person's
  ballot(s) and buttons to vote or change, with the same "your flat already voted, change it?"
  confirmation and the same version check.
- Turnout always; results when live results are on or the poll is closed; the per-apartment list
  ("Flat 12 — For") only in an open vote. Never names.
- The cabinet home shows open polls the person has not voted in yet **(call)**.

## 9. Admin panel

**Community → Polls**, next to Feed and Pages, following their patterns (PageHeader actions, tabs,
section cards):

- List with tabs **Drafts / Open / Finished** (finished = closed and cancelled).
- **New poll** / edit form with the fields of §4. Statuses are ticks over the dictionary; labels are
  the same picker as the Feed's.
- A poll page: turnout overall and per house, results (admins always see them live), a table of
  units with their vote, who cast it and when, expandable history of changes; actions **Publish**,
  **Extend**, **Close now**, **Cancel** (asks for a reason), **Export CSV** (unit, vote, who, when).
- **Telegram delivery** on the poll page, as on a feed post: how many ballots and group messages are
  sent, queued or failed.
- Screens checked at 1280 px and 375 px next to the Feed pages before handing over.

## 10. Site (data space)

The module owns the data item **`polls.list`** (a table, visibility **residents** by default, which
an admin can change like any owned item). One row per poll with **Show on site** on, published or
finished, newest first, last 20 **(call)**:

`id, question, state, ends_at, closed_at, count_mode, voted, eligible, results` — `results` is the
option texts with counts and percents, present only when the poll is closed or shows live results.
No apartments, no names. The item is refreshed by the module's service account when a poll is
published, closed or cancelled, and by the batching worker of §7.3 while it runs.

## 11. Residency statuses

A migration adds a third default status to the dictionary: code `registered`, names
`{"uk":"Зареєстрований","en":"Registered"}`, sort order 3 — a person who lives in or is registered
at the flat but does not own it. `INSERT OR IGNORE` on the code, so an install whose admin already
created it is untouched. The dictionary stays free: admins can still add, rename and archive
statuses, and polls simply list whatever is there.

## 12. Module, audit, data model

- Module code `polls`, on by default **(call)**, nav entry for the cabinet, `Ensure` creates
  `polls.list`. While the module is off: the panel menu item and cabinet section are hidden,
  `/polls` answers like an unknown command, the scheduler does not close polls, and presses on poll
  buttons answer "polls are off". Turning it on again resumes; overdue polls close right away.
- Audit actions: `poll.created`, `poll.updated`, `poll.published`, `poll.extended`, `poll.closed`
  (by admin or by the module), `poll.cancelled`, `poll.deleted`, `poll.vote_cast`,
  `poll.vote_changed` (unit, from, to, via).
- Tables (one new migration): `polls`, `poll_options`, `poll_houses`, `poll_statuses`,
  `poll_labels`, `poll_ballots` (unique per poll + unit, with `version`), `poll_vote_history`,
  `poll_messages` (kind ballot / announcement, user and unit for ballots, messenger, chat, thread,
  message id). Pins also go to the core pinned-messages table; outbox origin `poll:<id>`.

## 13. Calls the designer made (owner may revisit)

1. One language per poll, like feed posts.
2. Rich bot interaction built as a general mechanism, not poll-only.
3. `ends_at` at most 90 days ahead.
4. Eligibility checked at vote time; the denominator is live and frozen at closing.
5. Live results / open vote / show on site can be turned on but not off after publishing.
6. The person whose flat vote was overridden is not notified.
7. No extra per-unit queue: SQLite write lock + ballot version.
8. Ballot message ids are recorded, so closing edits ballots instead of sending new messages.
9. One reminder 24 h before the end; none for polls shorter than 48 h.
10. Group messages edited at most every 30 s.
11. Results message not pinned.
12. Per-apartment breakdown never posted in chats, only in the cabinet.
13. Cabinet home lists open polls the person has not voted in.
14. `polls.list` keeps the last 20 polls, residents-only by default; per poll only a "show on site"
    switch (visibility is per data item, not per row).
15. Module on by default.
16. Open vote only in apartment mode.
17. No automatic ballot for someone who becomes eligible mid-poll.
18. The module records the ids of its own sent messages (`poll_messages`), whether or not the pin
    worked.

## 14. Testing and verification

- Domain tests: eligibility by houses and statuses; apartment vs person mode; two flats; the "flat
  already voted" flow; version conflicts; same-option no-op; presses after close / cancel / module
  off; extend; decision rules on both bases; frozen results; history and audit rows.
- Storage tests for the migration (including `registered` with an existing code).
- Telegram adapter tests with the fake API: edit text and buttons, HTML escaping, callback routing,
  `/start poll_<id>`, `/polls`, ballot → accepting → accepted, tiles + Done.
- Worker tests: closing at `ends_at`, reminder once, batched group edits (no edit when unchanged,
  at most one per 30 s), unpin and results at close.
- Web tests for the admin pages and the cabinet section; screenshots at 1280 and 375 px.
- An end-to-end check with the dev bot: publish to a test group, vote from two accounts of one flat,
  close, check the pinned message and the results.

## 15. Docs (part of the work)

In the same PRs, EN and UK (`docs/` and `docs/uk/`, same paths): a **Polls** section in
`docs/guide/modules.md` (or its own page in both sidebars), the cabinet guide, bot commands
(`/polls`, the deep link), people/statuses (the new **Registered** status), README feature list.
Demo content in `cmd/homelander/demo.go` (both languages) and new shots in
`scripts/screenshots.mjs` for the admin poll page, the cabinet poll and, if possible, the results
message. Bold UI labels must match the locale files.

## 16. Left to the builder

- How to split the work into PRs (a natural cut: statuses + domain + admin; bot mechanics + Telegram;
  cabinet + site + docs).
- Exact table columns, API routes and query keys, following existing modules.
- The general interaction mechanism's exact shape in the messenger interface.
- Telegram text wording in both locales, emoji choice, bar rendering details.
- How the batching worker and the closing scheduler share a loop with the existing workers.
