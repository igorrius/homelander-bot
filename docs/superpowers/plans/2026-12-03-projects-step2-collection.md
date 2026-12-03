# Projects, step 2: the collection — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.
> Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Money for a project is recorded per premise or other source: residents say "I contributed" from the cabinet and
the Money team confirms it (in the cabinet or with bot buttons); the team records what it received itself; totals,
"contributed N of M" and the suggested amount show everywhere §6 allows.

**Architecture:** Contributions live in the projects module (migration 26): `project_contributions` (one row per
contribution, always on a stage — the hidden one when the project has no stages), `project_contribution_history`
(every version, with who, when and why), `project_contribution_messages` (the team's bot messages, so a decision edits
them all) and `project_reason_waits` (the bot waiting for a reject reason). The domain code is
`internal/domain/project_contributions.go` (state machine, totals, suggestions, visibility) and
`project_contrib_bot.go` (notifications, buttons, the reason text); every call goes through the step-1 permission
check (`authorize` + `ProjectAccess.Can`), extended with `OpMoneyView` (see who gave how much). HTTP adds cabinet
routes under `/api/v1/projects/{id}/contributions…` and `/api/v1/projects/queue`; the project DTO gains totals,
"mine", the open collection and the open-collection list, each filled only for viewers §6 allows.

**Tech Stack:** Go (domain, sqlite, httpapi, telegram), SQLite migration, React + Mantine + TanStack Query, vitest,
Playwright layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-02-projects-design.md` — §13.2 (this step), §5 (collection), §5.2–5.4, §6,
§8 (Money tick), §9 (team notifications only), §12 (audit).

## Global Constraints

- Migration `0026_project_contributions.sql` only adds tables and indexes. Merging deploys the Railway test client.
- Who gave how much (amounts per premise or person, pending, history, names of who recorded) only for the Money and
  Project ticks and admins. A Work-only member sees what residents see. Residents: their premises' confirmed totals,
  their own submissions, the suggested amount; with **Open collection** the list of premises that contributed (no
  amounts, no names). Nothing per premise in `projects.list`, the public pages, MCP or chats.
- No debt wording anywhere: "suggested", "you contributed", never "owe", "debt", "unpaid".
- Amounts are integers in minor units (`0 < amount ≤ 10^12`); the suggestion is rounded **up** to whole currency units.
- Every write is audited (`contribution.*`, target `project:<id>`, the contribution in details), the module must be on.
- Bot messages: only to the Money team (or admins when the project has no Money member) about a new "I contributed",
  and to the resident about the result. Nothing else in step 2.
- Every new screen at 1280 and 375 px in UK and EN in `scripts/layout-check.mjs`. No presentation changes.
- Public repo: made-up names, places and amounts only.

## Builder calls (for the PR description)

1. **States.** `pending` → `confirmed` | `rejected` | `withdrawn`; `confirmed` → `cancelled` (with a reason) or edited
   (with a reason). Withdrawn rows stay (the bot's Confirm under them answers "withdrawn"), shown to no one but the audit.
   Rejected and cancelled are final; the resident sees their own with the reason.
2. **Who does what.** Money tick or admin: record, confirm, reject, edit, cancel. Money or Project tick or admin: see the
   contributions list, pending totals and history (`OpMoneyView`). A Done or Cancelled project is read-only for the team
   as in step 1 (an admin may still fix it).
3. **"I contributed"** needs: an active resident, a published project that is not finished, an open collection, and a
   residency in a premise that counts for the project. It always goes to the open collection's stage. Date defaults to
   today and may not be in the future; amount, way (jar / account / cash / other), optional note (≤ 300). Up to 5
   pending per person per project, 10 submissions per hour, 30 per day.
4. **Recorded by the team** picks the stage (default: the open collection, else the last stage not finished; any stage
   is allowed, also a closed one, because money arrives late) and a premise by type-ahead over the whole stock (any
   type) or another source by name (≤ 120). Confirmed at once.
5. **Pending after a collection closes** stays pending: the team can still confirm or reject it.
6. **Deleting.** A project with confirmed contributions is not deleted (cancel it). A stage with contributions (any
   state but withdrawn) is not deleted, except the last stage, which becomes the hidden stage again with its
   contributions. A premise with contributions is "in use" and the stock does not delete it (like Property records).
7. **Contributed N of M** counts distinct premises that count for the project (scope + types, live) with a confirmed
   contribution; per stage the same within the stage. Outside premises and other sources count in "collected" only.
8. **Suggested amount.** Equal: ⌈target ÷ M⌉ in whole units. By area: ⌈target × area ÷ Σ area⌉ over counted premises with
   a total area; premises without area get none and the team sees how many. Computed with `math/big`. Only for the open
   collection, only with a target, only for the resident's counted premises.
9. **What a resident sees of a premise:** its confirmed total in this project (also what the team recorded) and their
   own submissions; not which flatmate submitted what, nor others' pending or rejected ones.
10. **Open collection** shows residents (and Work-only members) the premises that contributed to the project, grouped by
    house, as labels ("House 1 · flat 17"); in the cabinet only.
11. **Other sources** show by name with their sums to everyone in the cabinet ("of which: Sponsor 5 000"); the site and
    `projects.list` get only the sum (`other_sources`), as in step 1's columns. `projects.list` stages also get
    `collected` and `contributed`.
12. **Bot.** A new "I contributed" goes to every active Money member with a linked account; with no Money member, to the
    admins. Buttons **Confirm** / **Reject**; Reject turns the message into "write the reason" with **Cancel**, and the
    person's next private text within 10 minutes is the reason. Every decision (bot or cabinet) edits all those team
    messages to the outcome, without buttons, through the outbox. The resident gets "confirmed" / "rejected: reason"
    with a button to the project in the cabinet. Plain text, the recipient's language.
13. **Queue.** `/my/projects?tab=queue` ("To confirm") lists pending contributions of the projects where the person has
    the Money tick, oldest first; an admin's holds the projects without an active Money member (owner's decision,
    2026-12-03: the same rule as the bot); an admin still confirms any project's from its page. A Money member may
    confirm their own "I contributed" (owner's decision: allowed, audited). The
    management page's **Contributions** block lists every contribution of the project with filters and history.
14. **Money in bot texts** is formatted on the server like the cabinet: grouped digits, a comma (uk) or a point (en)
    before kopecks only when there are any, and the currency's sign (₴, $, €) or its code.

## Review Focus

1. Visibility matrix: resident, flatmate, Work-only, Money, Project, admin, outsider — every new DTO field (`totals.pending`,
   `mine`, `contributors`, the contributions list, history, recorder names).
2. State machine: every transition allowed / refused, history rows, audit actions, bot messages queued in the same
   transaction.
3. N of M with outside premises, other sources, pending and rejected ones; per stage and per project.
4. Suggested amounts: equal, by area, missing areas, rounding up, no target, big numbers.
5. No per-premise data in `projects.list` / public pages / MCP.

---

### Task 1: Migration 26 and the repo

**Files:** Create `internal/storage/sqlite/migrations/0026_project_contributions.sql`,
`internal/storage/sqlite/project_contributions.go`, `…_test.go`; modify `internal/domain/project.go` (types and
`ContributionRepo`), `internal/storage/sqlite/repos.go`, `premises.go` (`InUse`).

**Schema:**
- `project_contributions` (id, project_id → projects CASCADE, stage_id → project_stages CASCADE, premise_id → premises
  (restrict), other_name, amount > 0, day, way, note, state, reason, origin `resident|team`, created_by / confirmed_by /
  updated_by → users SET NULL, created_at, decided_at, updated_at; CHECK exactly one of premise and other name);
  indexes (project_id, state), (stage_id, state), (premise_id), (created_by).
- `project_contribution_history` (id, contribution_id CASCADE, at, by_user, action, snapshot JSON, reason).
- `project_contribution_messages` (contribution_id CASCADE, messenger, chat_id, message_id, user_id, created_at).
- `project_reason_waits` (messenger, external_id PK, contribution_id CASCADE, chat_id, message_id, until).

**Interfaces:** `Contribution`, `ContributionState`, `ContributionWay`, `ContributionEvent`, `ContributionFilter`,
`ContributionRepo{Create, Update, Get, List(filter), AddEvent, Events, Sums(projectID) []StageSums,
Contributed(projectID, scope…) (perStage map, total), CountedAmong(scope…, premiseIDs), CountedAreas(scope…),
PremiseTotals(projectID, premiseIDs), Contributors(projectID), AddMessage, Messages, SetWait, Wait, DropWait}`.

- [ ] Round-trip tests (every field, history, sums by state and stage, contributed with outside premises, counted among,
      areas, waits replace and expire, premise in use) → implement → pass. Commit.

### Task 2: Domain — contributions, totals, suggestions

**Files:** Create `internal/domain/project_contributions.go`, `project_contributions_test.go`, `project_money.go`
(formatting); modify `project_perms.go` (`OpMoneyView`), `project_service.go` (Delete refused with confirmed money,
detail carries totals), `project_stages.go` (DeleteStage refused with contributions), `project_data.go` (totals in
`projects.list`), `project.go` (audit actions).

**Interfaces:** `Submit(id, u, ContributionInput, a)`, `Withdraw(id, cid, u, a)`, `Record(id, u, in, a)`,
`Confirm(id, cid, u, a)`, `Reject(id, cid, reason, u, a)`, `EditContribution(id, cid, in, reason, u, a)`,
`CancelContribution(id, cid, reason, u, a)`, `Contributions(id, u, filter)`, `ContributionHistory(id, cid, u)`,
`Queue(u)`, `Money(ctx, d ProjectDetail, u) (ProjectMoney, error)` — totals per stage and project, pending only for
`OpMoneyView`, the viewer's premises with suggestion and confirmed total, their submissions, contributors with Open
collection, area warning for the team. Errors: `ErrNotPending` ("contribution_not_pending", 409),
`ErrProjectHasMoney` ("project_has_contributions", 409).

- [ ] Tests: state machine and history; permission matrix per tick; visibility per field; N of M; suggestions (equal,
      area, missing area, rounding, no target, huge); limits; delete rules; `projects.list` totals without private
      fields. Commit.

### Task 3: Bot notifications

**Files:** Create `internal/domain/project_contrib_bot.go`, `…_test.go`; modify
`internal/messenger/telegram/buttons.go` + `telegram.go` (`HandleText`: private texts offered to modules before the
penalties' appeal), `internal/domain/messenger.go` (`TextHandler`), `cmd/homelander/main.go` (wiring:
`HandleButtons("prc:")`, `HandleText`, `OnSent("contribution:")`), `locales/en.json`, `locales/uk.json`.

- [ ] Tests: who gets the team message (Money members / admins, only active and linked), buttons confirm and reject
      with a reason, cancel, stale presses, lost permission, cabinet decision edits the bot messages, resident result
      message. Commit.

### Task 4: HTTP

**Files:** Create `internal/httpapi/projects_money.go`, `projects_money_test.go`; modify `projects.go` (DTO fields,
routes).

Cabinet: `GET /projects/queue`, `GET /projects/premises?q=` (type-ahead for the Money team),
`POST /projects/{id}/contribute`, `POST /projects/{id}/contributions/{cid}/withdraw`,
`GET|POST /projects/{id}/contributions`, `GET /projects/{id}/contributions/{cid}` (with history),
`POST /projects/{id}/contributions/{cid}/confirm|reject|cancel`, `PATCH /projects/{id}/contributions/{cid}`.

- [ ] Table test of every endpoint × {resident, flatmate, outsider, work, money, project, admin, other project's lead};
      residents never see others' amounts (grep of bodies); `projects.list` and public data carry no premises or names.
      Commit.

### Task 5: Web

**Files:** `web/src/api/projects.ts` (types, hooks), `components/ProjectParts.tsx` (totals, other sources),
`pages/cabinet/projects/ProjectPage.tsx` (collection card, "I contributed", mine, contributors),
`ContributeModal.tsx`, `ContributionsBlock.tsx` (team list, record form, history, edit / cancel),
`QueueList.tsx` (queue tab), `ProjectsPage.tsx` (queue tab), `ProjectManagePage.tsx`, admin project page totals,
public pages (stage collected), locales.

- [ ] vitest: contribute form (one / several premises, validation), withdraw, residents see no amounts of others,
      queue confirm / reject with reason, team record with premise picker and other source, edit / cancel with reason,
      Work-only sees no list, totals and suggestion texts. Commit.

### Task 6: Demo, layout check, docs, PR

- [ ] Demo: contributions on the cameras (confirmed premises, a sponsor, the resident's pending one), the battery
      (stage 1 collected, stage 2 by area with pending ones in the resident's queue), radiators.
- [ ] `scripts/layout-check.mjs`: contribute form, queue, project with totals and open collection, contributions
      block, record form, admin totals. `make layout`, look at every new shot at 1280 / 375, UK / EN.
- [ ] Docs EN + UK: `guide/projects.md` (collection, I contributed, queue, suggested amount, open collection, privacy,
      bot), `guide/cabinet.md`, bot messages in `guide/bot-commands.md`, audit actions. No presentation changes.
- [ ] `go test ./...`, `go vet`, web `tsc`, `vitest`, `oxlint`, docs build. PR "Projects, step 2: collection"; CI green;
      do not merge.
