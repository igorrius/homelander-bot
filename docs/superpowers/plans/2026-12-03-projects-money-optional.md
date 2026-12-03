# Projects, step 0: money is optional — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** A project is any common work. The collection from residents and the expenses are parts the Project tick or
an admin switches on (both off by default); progress comes from the stages or an optional percentage. While the
collection is off, no money shows anywhere: cabinet, admin, public pages, `projects.list`.

**Spec:** `docs/superpowers/specs/2026-12-02-projects-design.md` — §4 table, §4.3, anti-goals, §13 step 0, §15 call 0.
Builds on steps 1–2 (`2026-12-03-projects-step1-core.md`, `…-step2-collection.md`).

## Global constraints

- Migration `0027_project_parts.sql`, additive: `projects.collection_on`, `projects.expenses_on` (0/1, default 0),
  `projects.progress` (NULL or 0–100). Collection on for projects with a target on any stage or any contribution;
  expenses off; progress NULL. Merging deploys the Railway test client and runs it.
- Contributions are never deleted by a switch: they stay hidden and come back when it is switched on.
- No money word or number in any response or page while the collection is off (`nothing about money` tests).
- Every new or changed screen at 1280 / 375, UK / EN in `scripts/layout-check.mjs`. Docs EN + UK. No presentation.

## Builder calls (for the PR description)

1. **Names.** `collectionOn`, `expensesOn`, `progressPercent` (the stored setting) and `progress` (what is shown:
   `{kind: "stages", done, total, percent}` or `{kind: "percent", percent}`, null for the status alone).
2. **Switching the collection off** is refused while contributions are pending (`collectionOn: pending`). It also
   closes an open collection, so switching back on never reopens "I contributed" by surprise; targets, the suggested
   amount mode, ways to pay and the open-collection switch are kept. The migration closes the open collections of
   projects it leaves off.
3. **While off**, every money call (record, confirm, reject, edit, cancel, the list, history) answers 409
   `collection_off`; "I contributed" answers `collection: off`; stage money fields (target, open, suggestion) are
   refused (`collection: off`). Withdrawing one's own pending one still works (there can be none). The "To confirm"
   queue leaves such projects out. Deleting the project is still refused while confirmed contributions exist.
4. **Who switches:** the Project tick and admins (the project update, `project.updated` in the audit with
   `collectionOn` / `expensesOn` / `progress` in its changes).
5. **Expenses switch:** in the model, API and `projects.list` (`spent` null while off, 0 while on until step 3).
   Not shown in the cabinet yet: a switch for something that cannot be recorded would only confuse. Step 3 shows it
   with "Show expense lines" under it (that switch is hidden until then too).
6. **Progress.** With stages: Done stages of the stages not Cancelled ("Stages: 2 of 5 done"); all Cancelled → the
   status alone. Without stages: the percentage when set. Setting a percentage while the project has stages is
   refused (`progressPercent: from_stages`); a stored one is kept and used again if the stages are all deleted.
   The percentage is not tied to the status (a Done project keeps what the team set).
7. **DTO:** `totals` is null while off; `counted` moves to the top level (null while off: it only means something for
   the collection); stage money fields are omitted while off; `spent` moves to the top level (null while expenses
   are off); `payWays` is empty while off; `can.money` is false. The open-collection switch moves into the
   collection block of the management view.
8. **`projects.list`:** new columns `collection`, `expenses` (bool), `progress` (0–100 or null), `stages_done`,
   `stages_total` (null without stages). While the collection is off: `target`, `collected`, `other_sources`,
   `contributed`, `counted`, `pay_ways` are null and the stages carry no money.
9. **Page order:** what is being done (title, summary, cover, description), then progress (with the stages), then
   money if on (collection card, ways to pay, who contributed), then polls and team.
10. **Colours:** the work progress bar is blue, the money bar stays green, so the two never read as one.
11. **Demo:** benches (no money, status only), a new yard clean-up (no money, 60 %), cameras (collection), battery
    (stages + collection), radiators (stages + collection, done), barrier draft (no money).

---

### Task 1: Migration, domain, storage

**Files:** `internal/storage/sqlite/migrations/0027_project_parts.sql`, `internal/storage/sqlite/projects.go`
(+ test), `internal/domain/project.go` (fields, `ProjectProgress`), `project_service.go` (input, Update rules),
`project_stages.go` (money fields refused while off), `project_contributions.go` (gates, queue), `project_data.go`
(columns), `project_contrib_bot.go` (button on an off project).

- [ ] Tests: migration rule on existing rows; switch off refused with pending, closes the open collection, keeps
  contributions; money hidden while off (`money()` empty, DTO-level fields); every money call refused while off;
  stage money fields refused; progress maths (stages, cancelled, percentage, none, has-stages refusal, range);
  `projects.list` nulls while off; permissions (Work / Money ticks cannot switch).

### Task 2: HTTP

**Files:** `internal/httpapi/projects.go`, `projects_money.go`, `errors.go` (`collection_off`), tests.

- [ ] Tests: no money keys/values in cabinet, admin and `projects.list` bodies while off; switches by Project tick and
  admin only; progress in DTO.

### Task 3: Web

**Files:** `web/src/api/projects.ts`, `components/ProjectParts.tsx` (`ProjectProgress` = work, `CollectedBar` =
money), cabinet `ProjectsPage`, `ProjectPage`, `ProjectMoney`, `ProjectManagePage` (Parts: collection switch, progress
percentage in the status block, money fields only while on), admin pages, public pages, locales EN + UK.

- [ ] vitest: no money texts for a project without a collection (card, page, manage, admin, public); progress texts;
  the switch and the percentage input; collection fields appear when on.

### Task 4: Demo, layout, docs, PR

- [ ] Demo as in call 10; layout shots for a project without money and with money (card, page, manage, admin, public).
- [ ] Docs EN + UK: `guide/projects.md` (parts, progress, switches), `guide/cabinet.md`.
- [ ] `go test ./...`, `golangci-lint run`, web tsc / vitest / oxlint, `make layout`; PR, CI green, do not merge.
