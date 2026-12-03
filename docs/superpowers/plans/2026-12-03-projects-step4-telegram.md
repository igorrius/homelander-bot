# Projects, step 4: Telegram and updates (#107)

> Design: `docs/superpowers/specs/2026-12-02-projects-design.md` §4.3, §6, §8, §9 (not §9.1, that is step 5), §10,
> §12, §13 step 4, §14–§16. Builds on step 2 (team notifications in the bot, `project_contrib_bot.go`), #140
> (admin routes reuse the cabinet's handlers; shared screens in `web/src/components/projects/`), step 3 (spent
> totals), polls (`poll_messages`, batched announcement edits) and the Feed's important posts and core pins (#111).

**Today:** a project has no "Announce to" labels, nothing goes to the chats about it, the bot does not know
`/start project_<id>`, Feed posts know nothing about projects, and the "all stages finished" hint shows when every
stage is Cancelled too and has no button on the cabinet's project page.

## Calls

1. **Announce to** is a project field (labels, like a poll's): the Project tick and admins set it on the management
   page. Only chats and topics of the labels get the status message (`SendToLabelChats`), never people carrying a
   label (no private broadcasts, §9).
2. **Who posts:** the Project tick and admins (`OpProjectEdit`). Refused on a draft (`project_draft`, 409: a draft is
   not visible to residents) and on a Done or Cancelled project (`project_finished`, also for admins: the message is
   for running work; the finish is announced with an update). No labels → `labelIds: required`; labels that reach no
   accepted chat → `labelIds: no_chats`.
3. **The text** is one public rendering in the site's language (the chats are shared): it uses only what §6 gives the
   public — `detail(…, ProjectAccess{})`. Lines:
   `🏗 <b>Title</b>` · `scope · Status` · summary (if any) · progress (`Stages: 1 of 2 done ▓▓▓▓▓░░░░░ 50%`, or
   `Progress: 40% ▓▓▓▓░░░░░░` from the team's percentage, or nothing) · money (collection on only): with an open
   collection `Collecting for: <stage>` (stages only), `Collected A of T ₴ ▓▓▓░ 74%` (or `Collected A` without a
   target) and `Contributed: N of M premises` of that collection; without one the project's totals, no button and no
   ways to pay · `Spent S ₴` (expenses on only, the total only) · `How to pay: jar · account · cash` (an open
   collection only; kinds only, the details are in the cabinet).
   Buttons (URL, `https://t.me/<bot>?start=project_<id>`): **I contributed** (collection on, open, published, not
   finished) and **More**. No bot username → no buttons.
4. **Final state** (Done / Cancelled): `🏗 Title` · `scope · ✅ Done` (or `Cancelled`) · progress and money as they
   ended, no ways to pay, no I contributed; **More** stays. The messages are edited once and unpinned (core
   `Notifier.Unpin("project:<id>")`), then never touched again.
5. **Recording and edits** (like `poll_messages`): the outbox's `OnSent("project:")` hook stores each chat copy in
   `project_messages` with the text it carries. A worker (`ProjectStatusTimer`, every 10 s) renders each project with
   live messages and edits the copies whose text differs, at most every 30 s per project (`status_edited_at`);
   same text → nothing. Rendering per copy also fixes copies that were still queued when the numbers changed.
   While the module is off the worker does nothing; turning it on resumes (it compares text, so nothing is lost).
6. **Posting again replaces** the previous message: its copies are edited to a short "this status is out of date —
   the current one is below" without buttons, unpinned, and marked replaced; the new message goes to the current
   labels. Copies of an earlier posting that are sent after the repost (still queued) are recognised by their outbox
   id (`< first_outbox_id` of the current posting) and replaced the same way when they are recorded. Deleting old
   copies was rejected: bots may delete only messages younger than 48 hours.
7. **Pin**: a switch on Post status (off by default); `OutMessage.Pin` (silent) with origin `project:<id>`, so the
   core pins table records and unpins them. Audit `project.status_posted` {labelIds, chats, pin, replaced}.
8. **Deep link** `/start project_<id>` (`bot.HandleStart("project_", projects)`): a person the bot does not know
   gets the bot's usual /start (registration), as polls do. A known active user: module off → "Projects are turned
   off"; project missing, a draft, or not visible to them as the cabinet sees them (`CabinetUser`) → "This project
   is not available" (one text for all three: no leak); otherwise "🏗 Title — open the project in your cabinet" with a
   one-time login link (`AuthService.CreateLoginLink`, next `/my/projects/<id>`), as a button when https. Rate
   limited → the bot's usual "too many requests".
9. **Team notifications** (§9): step 2 already sends a new "I contributed" to the Money members (or admins, linking
   to the admin panel's To confirm when there is none) with Confirm / Reject, closes them on every decision and
   tells the resident the result. Gaps filled: the resident is told when the team **cancels** a confirmed
   contribution (with the reason) — it changes their result; corrections of amounts are not sent (the cabinet shows
   them). No other private messages.
10. **Updates are Feed posts** with a nullable `project_id`: `POST …/projects/{id}/updates {body, labelIds,
    important}` by the Project tick or admins, published at once (`FeedService.PublishProjectUpdate`: the Feed's
    checks, labels, important flag with its pin, audit `feed.post_created` + `feed.post_published` as the person,
    `projectId` in the details). Text only (≤4000), no image in this step. Refused on a draft (`project_draft`) and
    while the Feed is off (`module_off`); allowed on a finished project for admins only (team: `project_finished`).
    The Telegram copy starts with `🏗 Project title` so a chat knows what it is about. Admins edit or delete them in
    the Feed like any post. `GET …/projects/{id}/updates` lists the project's published posts, newest first (20),
    for anyone who sees the project; empty while the Feed is off. The Feed shows a "Project: Title" link on them.
11. **Hint** (owner): `readyToFinish` = the project has stages, every stage not Cancelled is Done, at least one is
    Done, and the project is not Done / Cancelled. Shown with **Finish the project** (status → Done through the same
    `Update` call, audit `project.status_changed`) to `can.edit` only: the admin panel (status block) and the Project
    team in the cabinet (project page and management). Not to residents, not on the public page.
12. **Both places:** the new routes are in `projectManageRoutes()` (admin) and the cabinet's registration
    (`asCabinetUser`); reading updates is a cabinet route for every viewer and an admin route.

## Data (migration `0029_project_telegram.sql`, additive)

- `project_labels (project_id CASCADE, label_id CASCADE, PK both)` — Announce to.
- `project_status_posts (project_id PK CASCADE, posted_at, posted_by SET NULL, pin, first_outbox_id, edited_at,
  final_at)` — the current posting.
- `project_messages (id, project_id CASCADE, messenger, chat_id, thread_id, message_id, text, state live|replaced|
  final, created_at, edited_at)`; index (project_id, state).
- `feed_posts.project_id INTEGER REFERENCES projects(id) ON DELETE SET NULL`; index.

## Domain

- `project.go`: `Project.LabelIDs`; `ProjectInput.LabelIDs` (checked like the Feed's).
- `project_status.go`: `StatusPost`, `ProjectMessage`, repo methods on `ProjectRepo`; `StatusMessage` (render, live
  and final), `PostStatus`, `StatusSent` (OnSent hook), `editStatus`, `ProjectStatusTimer`.
- `project_start.go`: `OnStart` for `project_`.
- `project_updates.go`: `PostUpdate`, `Updates`; `FeedService.PublishProjectUpdate`, `FeedPost.ProjectID`,
  `FeedRepo.ByProject`.
- `ProjectDetail.ReadyToFinish()` replaces `AllStagesFinished()`.
- Notifications: `notifyCancelled` from `CancelContribution`.

## HTTP

- Shared (cabinet + admin): `GET /{id}/status` (preview text and buttons, the current posting: when, by whom, chats,
  pin, final), `POST /{id}/status {pin}`, `POST /{id}/updates`; options gain `labels` and `feedOn`.
- Cabinet + admin: `GET /{id}/updates`.
- Project DTO: `labelIds`, `readyToFinish` (was `allStagesFinished`), `feedOn`, `can.post` (status and updates).
- Feed post DTO: `project {id, title}` when linked and the projects module is on.

## Web

- `components/projects/StatusMessageBlock.tsx`: Announce to + Post status (pin switch, confirm, preview of the
  exact text, last posting) — in `ProjectManageBlocks` for `can.edit`.
- `components/projects/ProjectUpdates.tsx`: the list and **Write an update** (modal: text, labels, important) — on
  the cabinet project page and the admin page; button only for `can.post` while the Feed is on.
- `components/projects/FinishHint.tsx`: the hint with its button; in the status block and the cabinet project page.
- Feed card: "Project: Title" link to `/my/projects/<id>`.

## Checks

Domain tests (text per state and per switches, buttons, final state + unpin, batching and same-text skip, replace
on repost incl. late copies, module off, deep-link visibility, cancel notification, update rules, hint), storage
test for the migration, HTTP permission tests, web tests, `golangci-lint`, `oxlint`, `tsc`, vitest, layout shots
(admin-project-telegram, cabinet-project-updates, cabinet-manage-telegram, feed with a project update) at 1280/375,
UK and EN. Docs EN + UK: Projects guide (status message, updates, notifications, hint), cabinet page, bot commands
(deep link), README. Role walkthrough with screenshots and the rendered bot texts in the PR.
