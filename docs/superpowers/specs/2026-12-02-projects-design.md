# Projects (#107)

- **Date:** 2026-12-02
- **Status:** Agreed 2026-12-02; amended 2026-12-03: money and expenses are optional parts (§4.3); admins
  manage every project in the admin panel (§8).
- **Issue:** #107. Reports for every module are split out to #132; this design takes only a CSV and a
  live status message in chats from it (§11).
- **Builds on:** premises register (#110: premises, entrances, areas), polls (#114), Feed with
  important posts and pins (#111), Property's file store with backups (#125), module registry, data
  space and MCP.

## 1. Intent

A residents' community does most of its common work as **projects**: cameras in the yard, a battery
and inverter for the entrance lights, a barrier, radiators replaced in several stages. Almost every
project needs money, and in practice that money is **voluntary**: in an old house with many
pensioners people give what they can; even in an ОСББ with an estimate, the last project (radiators)
was paid "who can, how much". A compulsory share per flat is rare.

Today all of this lives in chat messages and someone's notebook: how much is collected, who gave,
what was bought, what is done. The module gives each project one place, visible to residents, kept
by the people who actually run it, with the bot as an equal channel.

Who runs a project depends on the community. In an ОСББ it is the board, with an official bank
account and documents. In a house without one, it is a few volunteers: some collect money, others
buy and install. One person may do both.

Who contributed can matter later: when the barrier went up, the flats that paid got access first.
So the module records contributions **per premise**, not just a total.

## 2. Goals, non-goals, anti-goals

### Goals

1. An admin creates a project, sets its scope (community, houses or entrances) and a **team** of users
   with per-project permissions; the team runs it from the resident cabinet, admins from the admin panel.
2. Optional **stages**, each with its own target, collection, expenses and status; the project sums
   them up.
3. A **voluntary collection** with a target, ways to pay, an optional **suggested amount** per premise
   (equal or by area), "**I contributed**" from residents confirmed by the team, and contributions
   recorded by the team (premise or another source: sponsor, state aid, ОСББ funds).
4. **Expenses** with receipts; a **closing record** for each stage (who, when, note, photos/acts).
5. Everyone sees totals; who gave how much only the team and admins; each resident their own; an
   optional **open collection** shows residents which premises gave (no amounts, no names).
6. A default project page in our own design (cabinet and public site), live numbers in the data
   space for an AI page built through MCP.
7. Telegram as a full channel: a live status message in chats; `/projects` and project cards in the bot; "I contributed" as a bot dialog; the team records contributions, expenses with receipt photos and stage closings from the bot (§9.1).
8. CSV of contributions and expenses for the team and admins.
9. Everything audited.

### Non-goals

- **Taking money.** We never process payments; a collection is bookkeeping. Importing payments from a
  monobank jar or a bank statement is a later extension.
- **Compulsory contributions with debts and reminders.** The suggested amount is a hint only (§5.4);
  debts can be added later on the same data.
- **Residents creating projects or proposing ideas in the system.** They propose in the chats; a
  future Requests module handles proposals and dispatchers.
- **Legally binding votes** (#109). A project only links to ordinary polls.
- **PDF, images, the painted premises grid, report engine:** #132.
- **Access rights derived from contributions** (barrier access). The data allows a future module to ask
  "did this premise contribute to project X"; nothing here grants access.
- **Per-object roles as a core feature.** The team lives in this module (see §3, option C).

### Anti-goals

- A small project must stay small: a title and a status, nothing else required. **A project is not
  about money** (owner, 2026-12-03): one without a collection shows no money anywhere — no "collected
  0", no "contributed 0 of 102", no ways to pay.
- Who gave how much must never reach the public site, the data space, MCP, chats or other residents.
  The open collection shows premises only, never amounts or names, and only in the cabinet.
- No pressure on people who cannot pay: no debt wording, no lists of who did not pay, no reminders.
- No status zoo: five statuses cover every project and stage.

## 3. Approaches

- **A. One built-in module "Projects"; parts switched on per project (chosen by the owner).** Stages,
  collection, expenses, team and updates are parts of one module with its own tables, like Property
  and Polls; the team's permissions belong to the module. Fastest, consistent, a small project stays
  small. A collection cannot exist without a project, which matches practice ("we always collect for
  something").
- **B. Core Projects plus separate "Collections" and "Budget" modules that attach to it.** Closer to a
  future marketplace (#108), but there is no contract for one module extending another; it would be
  invented ahead of a second real case. Rejected.
- **C. As A, with "a team with rights on an object" as a core feature.** Useful later for Requests
  (dispatchers), maybe polls. Rejected for now as scope; the team is built so it can move to the core
  when Requests needs it (own table, permission checks in one place).

## 4. The project

| Field | Notes |
|---|---|
| Title | required, up to 120 characters |
| Summary | optional, up to 300 characters; for lists, cards and the status message |
| Description | optional, up to 5000 characters, plain text with line breaks |
| Cover | optional image (JPEG / PNG / WebP), stored as a data-space asset like a Feed image |
| Status | `idea` → `preparation` → `execution` → `done`, or `cancelled` (§4.1) |
| Scope | the whole community, chosen houses, or chosen entrances (§4.2) |
| Premise types | which premises count (§4.2); default apartment + non-residential, as in polls |
| Planned start / end, actual end | optional dates |
| Ways to pay | a list (§5.1) |
| Collection from residents | **off (default)** / on (§4.3). Off: no money is shown anywhere. On: open / closed, target, suggested amount mode (§5) — on the project when it has no stages |
| Expenses | **off (default)** / on (§4.3, §7), independent of the collection |
| Progress | optional percentage 0–100 set by the team, used only when the project has no stages (§4.3) |
| Open collection | off (default) / on (§6) |
| Show expense lines to residents | off (default) / on (§7) |
| Show on site | on (default) / off: whether the project is in `projects.list` and has a public page |
| Site page | optional link to a custom page an AI agent built (§10) |
| Linked polls | zero or more existing polls ("Do we do it?") shown on the project page |
| Announce to | labels for the status message (§9) |
| Team | users with permissions (§8) |

A project is a **draft** until an admin publishes it **(call)**: a draft is seen only by admins and its
team. Publishing makes it visible to residents in any status, including `idea` ("we plan cameras").
A published project cannot go back to draft; it can be cancelled or deleted by an admin (deletion asks
for a reason and is refused while it has confirmed contributions **(call)**: cancel it instead).

### 4.1 Statuses

The same five for a project and for each stage (owner's decision): **Idea, Preparation, Execution,
Done, Cancelled**. "Execution" covers works, a purchase or anything else. The collection is **not**
a status: it is a separate open / closed switch, because money may be collected during preparation,
during execution, or not at all (paid from ОСББ funds).

Statuses are set by hand, by the team with the **Project** permission or an admin, in any direction
**(call)**. When every stage is Done or Cancelled, the project page suggests "All stages are finished —
mark the project Done?". Done and Cancelled projects are read-only except for an admin, who can reopen
one.

### 4.2 Scope

- **Community** (default), **houses** (one or more), or **entrances** (one or more, from any houses).
- The scope decides the **premises that count**: premises in the scope whose type is among the
  project's premise types. They are the denominator of "contributed: 23 of 40 apartments" and the base
  of the suggested amount. A community premise (no house) counts only in a community-wide project.
- The scope does **not** limit who sees the project **(call)**: every resident sees every published
  project, matching community-wide visibility (as polls do). It decides who gets the **I contributed**
  button (residents with a residency in a counted premise).
- The team may record a contribution from **any** premise, also one outside the scope (a neighbour
  from the next house) **(call)**: it counts in "collected" and is listed with the others, but "contributed:
  N of M" counts only counted premises, so N never exceeds M. Narrowing the scope later works the same way.
- The counted premises are computed live, not frozen; a premise added to the stock later counts from
  then on. A premise removed from the stock keeps its contributions in totals and history.

### 4.3 Parts: money is optional (owner's decision, 2026-12-03)

A project is any common work of a community, and many need no money from residents: an internal ОСББ
project paid from its own funds, a clean-up day, an agreement with the city, a community abroad where
collections are done differently. So money is a part an admin or the Project team switches on, never
the base of the project:

- **Collection from residents** — off by default. While off: no "Collected", no "Contributed N of M",
  no ways to pay, no suggested amount, no "I contributed", no open-collection list, no money columns
  in `projects.list` (empty) or on the public pages, no money line in the status message. Switching it
  off later hides all of that again; recorded contributions stay in the database and the audit log and
  come back when it is switched on **(call)**. It cannot be switched off while contributions are
  pending **(call)**.
- **Expenses** — off by default, independent of the collection (§7). An internal project can keep
  expenses paid from the ОСББ's funds without collecting anything.
- **Progress comes from the work, not from money.** With stages: "Stages: 2 of 5 done" with a bar
  (Cancelled stages are left out of both numbers). Without stages: the optional percentage the team
  sets, with a bar; without it, the status alone. Money, when on, is a separate block below the
  progress, never in its place.
- Words: nothing in the module's texts may assume a project is a collection ("project" pages lead with
  what is being done, then progress, then money if any).
- Migration of what exists: the collection stays on for projects that already have a target or any
  contribution; it is off for the rest. Expenses start off everywhere (none exist yet).

## 5. Collection

A collection belongs to a **stage**, or to the project when it has no stages. A project with stages
has no project-level collection of its own **(call)**; its totals are the sum of its stages.

**One open collection per project at a time** (owner's decision: stages collect one after another).
Opening a stage's collection is refused while another stage's is open. "I contributed", the suggested
amount and the status message always refer to the open collection; with none open, the project shows
its totals and no button.

| Field | Notes |
|---|---|
| Open | on / off. While off, no "I contributed" and the status message shows no button |
| Target | optional amount; without it the page shows "collected X" with no bar |
| Suggested amount | none (default) / equal / by area (§5.4) |

### 5.1 Ways to pay

On the project (shared by its stages), a list of up to 5 entries **(call)**, each with a kind and text:

- **Jar** — a link (e.g. a monobank jar);
- **Bank account** — recipient, IBAN, purpose of payment (copy buttons in the cabinet);
- **Cash** — to whom (a team member or free text);
- **Other** — free text.

### 5.2 Contributions

A contribution: **source**, amount, date, way (jar / account / cash / other), optional note, state,
who recorded it, who confirmed it.

- **Source** (owner's decision): a **premise** (the normal case) or **another source** with a name the
  team types: "State programme", "Sponsor: the shop on the corner", "ОСББ funds". Another source counts
  in the total and is shown as a separate line ("of which state aid 10 000"), but not in "contributed: N
  of M premises".
- **States:** `pending` (a resident's "I contributed", not counted yet), `confirmed` (counted),
  `rejected` (with a reason, kept in history). A contribution the team records itself is confirmed at
  once.
- **I contributed:** a resident picks the premise (if they have several counted ones), the amount and
  the way, adds an optional note, and sends. Team members with the **Money** permission get a bot
  message with **Confirm** / **Reject** buttons and a cabinet queue. The resident sees "waiting for
  confirmation", can withdraw it while pending, and gets a bot message when it is confirmed or rejected.
- **Recorded by the team:** "Flat 9 — 300, cash, 3 Dec". Premise picker with type-ahead, like the stock.
- A confirmed contribution can be **edited or cancelled** by the Money team or an admin, with a reason;
  the history keeps every version.
- **Amounts** are integers in minor units (kopecks / cents); the currency is a module setting, default
  **UAH** **(call)**, shown with the interface language's number format.
- A premise **contributed** to a collection when it has at least one confirmed contribution there; to a
  project when it contributed to any of its collections.

### 5.3 Totals

Per collection and per project: target, collected (confirmed), of which from other sources, pending
(team and admins only), premises contributed / counted, spent (§7), balance = collected − spent
(team and admins only **(call)**: residents see collected and spent).

### 5.4 Suggested amount (owner's choice: a hint, no debts)

- **Equal:** target ÷ counted premises, rounded up to whole currency units.
- **By area:** target × premise area ÷ total area of counted premises, rounded up. Premises without an
  area get no suggestion; the team's page warns "12 premises have no area: suggestions shown to the
  rest" **(call)**.
- The resident sees "Suggested for your flat 17: 625 · you contributed 500". Nothing more: no "owes",
  no lists of who did not pay, no reminders.
- Without a target there is no suggestion.

## 6. Who sees what

| | Public site / data space / MCP | Residents (cabinet) | Team (its project) & admins |
|---|---|---|---|
| Project, stages, statuses, dates, ways to pay | yes (if Show on site) | yes | yes |
| Collected, target, %, from other sources, spent | yes | yes | yes |
| Premises contributed (count) | yes | yes | yes |
| Their own contributions and suggested amount | — | yes | yes |
| Which premises contributed (no amounts) | never | only with **Open collection** | yes |
| Who gave how much, pending, history, balance | never | never | Money and Project team, admins |
| Expense lines and receipts | never | only with **Show expense lines** | Money and Project team, admins |
| Team members (names, permissions) | no **(call)** | names and permission words | yes |
| Stage closing notes and photos | no **(call)** | yes | yes |

A team member with only **Work** sees what residents see plus the stages' management **(call)**.

"Their own contributions" **(call)**: residents of a premise see the premise's confirmed total ("your
flat contributed 500") and their own submissions with their states; they do not see which flatmate
submitted what, nor others' pending or rejected ones. This follows the register's rule (a resident sees
"verified 1 of 2 owners" without the other owners' details).

Never phones. People appear only as team members and as "recorded by / confirmed by" to the team.

## 7. Expenses and stage closing

- **Expense:** what (up to 200 characters), amount, date, stage (or the project when it has no
  stages), 0–5 files (receipts, invoices, acts). Recorded by the Money team or an admin; edits and
  deletions keep history with a reason.
- **Closing a stage** (status → Done by the Work or Project team): an optional note and 0–10 photos or
  acts; recorded as who and when.
- **Files** use the same store as Property's documents: on the volume, PDF / JPEG / PNG / WebP up to
  10 MB, each backed up once, encrypted (S3 or the Telegram backup chat) **(call)**. They are served
  only through the module's authorised endpoints, never as public assets.

## 8. Team

- An admin adds users to a project's team with any combination of **permissions** (owner's choice:
  ticks, not one role):
  - **Money** — contributions (record, confirm, reject, edit), expenses, the confirmation queue;
  - **Work** — stage statuses, closing records, photos and acts;
  - **Project** — title, description, cover, dates, scope, ways to pay, stages, collection settings,
    switches, linked polls, updates, the status message. All three ticks = the project's lead.
- Admins of the community can do everything in every project without being in the team, and they do it
  **in the admin panel** (owner's decision, 2026-12-03): a project's admin page has the full management
  (about, status and progress, scope, dates, ways to pay, stages, the collection, contributions with
  their history, linked polls, switches) next to the team, publish, delete and reopen. The management
  screens are one set of components used in both places; the admin panel calls the same handlers under
  `/admin/projects`.
- In the cabinet an admin is a resident: a project of their own team shows with their ticks, every other
  project as residents see it (no Manage, drafts hidden, not under **My projects**). The cabinet's
  routes see an admin without admin rights; the permission check stays in one place.
- When a project has no Money member, "I contributed" notifications go to the admins **(call)**, with a
  link to the admin panel's **To confirm** (those projects' pending contributions). The cabinet's **To
  confirm** holds the projects of the person's Money ticks.
- Only admins change the team and publish, delete or reopen a project **(call)**.
- A team member must be an active user. A blocked or deleted user loses team rights; their past actions
  keep their name.
- The team works **in the resident cabinet** (owner's direction: the admin panel stays for admins).
  Every action is in the audit log as that user, whichever place it came from.
- Permission checks live in one place in the module, so the team can later move to a core
  "rights on an object" feature (§3 C).

## 9. Telegram (an equal channel)

- **Status message.** The Project team or an admin presses **Post status to chats**; the chats and
  topics of the project's **Announce to** labels get:

  ```
  🏗 Battery and inverter for the entrance lights
  House 2 · Execution
  Collected 18 400 of 25 000 ₴  ▓▓▓▓▓▓▓░░░ 74%
  Contributed: 23 of 40 apartments
  Stages: 1 of 2 done
  How to pay: jar · account · cash to Olena
  [ I contributed ]  [ More ]
  ```

  Optionally pinned without sound (core pins, origin `project:<id>`). The module records its messages
  (as polls do with `poll_messages`) and **edits them as numbers change**, batched like poll turnout
  (at most every 30 seconds, skipped when the text is the same). When the collection closes the button
  disappears; when the project is Done or Cancelled the message gets its final state and is unpinned.
  Posting again replaces the previous message in those chats **(call)**.
- **Buttons:** both are URL buttons to `t.me/<bot>?start=project_<id>`. Until step 5 the bot answers in
  private with a one-time login link to the project's cabinet page (the existing login links); from
  step 5 it opens the project card in the bot (§9.1), where "I contributed" runs as a dialog.
- **Team notifications** in the bot: a new "I contributed" to Money members, with Confirm / Reject.
  The resident gets the result.
- **Updates.** The Project team or an admin writes an update on the project page; it is published as a
  **Feed post linked to the project** (with the Feed's labels and the important flag), shown on the
  project page and in the Feed **(call)**. While the Feed module is off, the update button is hidden.
- **No private broadcasts** to residents (owner's agreement): the status message in the chats informs
  everyone; private messages go only to the person concerned (their contribution's result) and to the
  team (what needs their action).

### 9.1 The bot as a full channel (step 5, owner's decision)

The bot can do everything a resident and a team member need from a phone, like voting in polls,
without opening the cabinet. Dialogs are step-by-step in private chat, with **Cancel** at every step
and a timeout, like the poll ballot flow; each ends in the same domain call as the cabinet, so rules,
audit and visibility are the same.

**Residents**

- **`/projects`** lists active published projects with a one-line progress each ("Battery and inverter
  · 74% · Execution"); tapping one opens its **card**: status, open stage, collected of target,
  contributed N of M, ways to pay (links, IBAN as copyable text), the suggested amount for the person's
  counted premises and their own contributions with states, linked poll, and buttons **I contributed**
  and **Open in cabinet** (login link).
- **I contributed:** premise (asked only when the person has several counted premises) → amount
  (number, validated) → way (jar / account / cash / other) → optional note (or **Skip**) → summary and
  **Send**. The contribution is `pending`; the bot confirms "Waiting for the team to confirm" and later
  sends "Confirmed" or "Rejected: reason". **Withdraw** is offered on the card while pending.
- Without an open collection the card shows totals and no button.

**Team (by permission)**

- The card shows the team member a **Team** row of buttons for their permissions.
- **Money:** the confirmation messages with **Confirm** / **Reject** (reject asks for a reason);
  **Record contribution**: premise number (type-ahead by text: the bot offers matches as buttons,
  scoped to the community) or **Other source** with a name → amount → way → optional date (default
  today) → **Save** (confirmed at once); **Add expense**: a photo or PDF of the receipt (or **No file**)
  → amount → what → **Save**; it goes to the open stage, or asks which stage when the project has
  several not finished **(call)**.
- **Work:** **Close stage**: pick the stage (only stages not done) → photos / acts (send several, then
  **Done**, or **Skip**) → optional note → **Close** (status → Done with the closing record).
- **Project:** **Post status to chats** (§9) and **Open / close collection** for the next stage.
- Files sent to the bot go through the same checks as uploads (types, 10 MB, up to 5 / 10) and into
  the module's file store with backup.
- A user who is not in the team (and not an admin) never sees team buttons; a press after losing the
  permission answers "you no longer have access".

## 10. Pages and the site

- **Cabinet:** a **Projects** section (module nav entry): tabs **Active** (idea, preparation,
  execution) and **Finished**; a project page as sketched below; and, for team members only, a **My
  projects** view with the management actions their permissions allow and the confirmation queue.
  Admins manage in the admin panel: **Community → Projects** with Active, Drafts, Finished and To
  confirm, and each project's page with everything (§8).

  ```
  Battery and inverter for the entrance lights        Execution
  House 2 · team: Olena (money), Petro (work)
  Collected 18 400 of 25 000 ₴  ▓▓▓▓▓▓▓░░░ 74%   of which state aid 10 000
  Contributed: 23 of 40 apartments
  Suggested for your flat 17: 625 · you contributed 500 ✓
  Stages
   ✓ 1. Battery and inverter      Done        12 000
   ▸ 2. Wiring in the entrances   Execution   collection open
  How to pay: jar · account · cash to Olena
  [ I contributed ]
  Updates · Expenses (totals) · Who contributed (open collection) · Poll "Do we do it?"
  ```

- **Public site:** default pages in our own design at `/projects` (list) and `/projects/<id>`, for
  projects with **Show on site**, showing only what §6 allows the public **(call)**. They read
  `projects.list` and follow its visibility: if an admin makes it "residents", the pages show only to
  signed-in residents **(call)**. `projects` becomes a reserved page name for new site pages; a site that
  already publishes a `projects` page keeps it, and that page wins over the default list **(call)**. A project with a
  **Site page** link points its list entry and cabinet page to that custom page instead.
- **Data space:** the module owns **`projects.list`** (table, visibility **all** by default because
  totals are public by the owner's decision; an admin can change it). One row per published project
  with Show on site: `id, title, summary, status, scope, cover, dates, target, collected, other_sources,
  spent, contributed, counted, stages` (stages as a JSON list of title, status, target, collected,
  spent), `page`. No premises, no names. Refreshed by the module's service account on changes and by
  the batching worker.
- **AI page:** an agent connected through MCP builds a site page that reads `projects.list` at view
  time; numbers stay live. Nothing new in MCP beyond the data item.

## 11. Reports now (owner's choice: option 2 of #132's scope)

- **CSV** for the team (Money or Project) and admins: `contributions.csv` (collection, source, premise,
  amount, way, date, state, recorded by, confirmed by, note) and `expenses.csv` (stage, what, amount,
  date, files, recorded by). UTF-8 with BOM, separators as the stock CSV. Audited.
- **Status message** in chats (§9).
- Everything else (PDF, images, painted grid, one-button graphic card) comes with #132 for all modules.

## 12. Module, audit, data model

- Module code `projects`, **on by default** **(call)**, cabinet nav entry, `Ensure` creates
  `projects.list`. Settings: currency. While off: menu and cabinet section hidden, buttons answer
  "projects are off", the batching worker stops; turning it on resumes.
- Audit actions with the project or record as target: `project.created|updated|published|deleted`,
  `project.status_changed`, `project.team_changed`, `stage.created|updated|deleted|status_changed|closed`,
  `contribution.submitted|withdrawn|recorded|confirmed|rejected|updated|cancelled`,
  `expense.created|updated|deleted`, `project.file_uploaded|file_deleted`, `project.exported`,
  `project.status_posted`. Updates store before / after.
- Tables (sketch; names left to the builder): `projects`, `project_houses`, `project_entrances`,
  `project_premise_types`, `project_team`, `project_pay_ways`, `project_polls`, `project_labels`,
  `project_stages` (collection fields live on the stage; a project without stages has one hidden
  default stage **(call)**, so contributions and expenses always point at a stage), `project_contributions`
  (+ history), `project_expenses` (+ history), `project_files` (links to stage closing or expense),
  `project_messages`. Feed posts get a nullable `project_id`.
- Migrations take the next free numbers (latest is 0024). Additive only: merging deploys to the test
  client.

## 13. Steps

Each in its own session, coordinated from the brainstorm session, as with the register:

0. (After steps 1–2 were merged.) **Money optional (§4.3):** the collection and expenses switches,
   progress from stages or the team's percentage, money blocks hidden while off, texts, migration of
   existing projects. Done before step 3.
1. **Core:** projects, scope, premise types, statuses, stages, team and permissions, ways to pay,
   linked polls; admin panel (create, team, publish); cabinet list and page (read-only for residents,
   management for the team); `projects.list`; public `/projects` pages.
2. **Collection:** contributions, other sources, suggested amounts, "I contributed" with confirmation
   and bot notifications, open collection, totals everywhere.
3. **Expenses and closing:** expenses, stage closing records, files with backup, CSV export.
4. **Telegram and updates:** the live status message, deep link with login link, team notifications,
   updates as Feed posts.
5. **The bot as a full channel (§9.1):** `/projects` and cards, "I contributed" in the bot, team
   dialogs (record a contribution, add an expense with a receipt photo, close a stage with photos,
   post the status, open / close the collection).

Then the presentation once (Projects from "next" to "works today"), as with the register.

## 14. Testing and docs

- Domain tests: scope → counted premises (community / houses / entrances, types, community premises),
  suggested amounts (equal, by area, missing areas, rounding), totals and "contributed N of M" with
  other sources and pending, permissions per tick and for admins, state changes and history,
  visibility of every field per §6 (no amounts or names in the data space, MCP, chats, or other
  residents' cabinet).
- HTTP tests: every team endpoint refuses users without the permission and residents of other
  projects; file endpoints authorised.
- Web tests for forms, the cabinet page, the confirmation queue.
- Layout check at 1280 and 375, UK and EN, for every new screen.
- Docs EN + UK with each step: a Projects guide page, the cabinet page, configuration (currency),
  README.

## 15. Calls the designer made (owner may revisit)

0. (2026-12-03) Contributions are kept, hidden, when the collection is switched off; switching off is
   refused while contributions are pending. The progress percentage is optional and only for projects
   without stages.

1. Draft before publish; a published project is visible in any status, including Idea.
2. Deletion refused while confirmed contributions exist; cancel instead.
3. Statuses set by hand in any direction; a suggestion when all stages are finished.
4. Scope limits counting and the "I contributed" button, not visibility.
5. A project with stages has no project-level collection; a project without stages uses one hidden stage.
6. Up to 5 ways to pay, on the project.
7. Currency as a module setting, default UAH; amounts in minor units.
8. Balance (collected − spent) shown to the team and admins only.
9. Premises without area get no suggestion in "by area" mode, with a warning to the team.
10. Team members' names shown to residents in the cabinet, not on the public site; closing photos and
    notes in the cabinet only.
11. Only admins change the team, publish, delete and reopen.
12. Files in the Property file store, same limits and backups.
13. Status message posted by hand, live-edited, posting again replaces it; its buttons open the bot card
    (step 5; before that, a login link to the cabinet).
14. Updates are Feed posts linked to the project; hidden while Feed is off.
15. Bot dialogs: an expense goes to the open stage, or the bot asks which stage when several are not
    finished; a recorded contribution's premise is found by typed number with matches as buttons.
16. Public default pages `/projects` and `/projects/<id>`; `projects.list` visibility "all" by default.
17. Module on by default.
18. (2026-12-03, owner's decision) Admins manage every project in the admin panel, team or not; the cabinet
    is for the team and shows an admin outside a team the resident's view. Builder's calls with it: the
    admin panel reuses the cabinet's handlers under `/admin/projects` and its management components; the
    cabinet's routes drop admin rights instead of adding a second permission check; the admins' To confirm
    (no active Money member, finished projects included) is in the admin panel and the bot links there;
    an admin with a Money tick confirms that project in the cabinet; the project's cover keeps one URL
    for both places.
19. (2026-12-03, step 3, builder's calls) Expenses are recorded, corrected and deleted by the Money **or
    Project** tick and admins (the coordinator's brief; §6 already gave both ticks the lines). Corrections and
    deletions need a reason; a deleted expense stays for the team (struck through, receipts kept) and stops
    counting. Closing a stage = its status becoming Done however it is set (who and when always recorded,
    audited as `stage.closed`); the note and photos can be changed while it is Done and stay when it is
    reopened. A stage with live expenses is not deleted (except the last one); a project with live expenses is
    not deleted (cancel it). Files live in `project_files`, in the documents folder as `p<id>-…`, backed up by
    the documents' worker as `homelander-pfile-…`. `expenses.csv` lists deleted expenses with their state.

## 16. Left to the builder

- Exact table and column names, indexes, the hidden default stage's handling.
- Component structure of the cabinet management views and the bottom sheet on phones.
- How the batching worker is shared with polls.
- How bot dialog state is kept (reuse of the poll / registration flow state), timeouts and texts.
- The premise picker reuse (registration / stock type-ahead).
