# Projects, step 1: core, scope, stages, team, pages — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An admin creates a project and its team; the team runs it from the resident cabinet (details, scope, stages,
statuses, ways to pay, linked polls); residents see published projects in the cabinet; the public site gets default
`/projects` pages fed by the data item `projects.list`.

**Architecture:** A new built-in module `projects` (like Polls and Property): its own tables (migration 25), a
`ProjectService` in `internal/domain/project*.go` whose every call goes through **one permission check**
(`project_perms.go`), a repo in `internal/storage/sqlite/projects.go`, admin routes under `/api/v1/admin/projects`
and cabinet routes under `/api/v1/projects`. Management screens are built once, in the cabinet; the admin panel only
lists, creates, sets the team, publishes, deletes and reopens. A project without stages keeps one **hidden default
stage**, so the collection fields (and, from step 2, contributions) always live on a stage.

**Tech Stack:** Go (domain, sqlite, httpapi), SQLite migration, React + Mantine + TanStack Query, vitest, Playwright
layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-02-projects-design.md` — §13.1 (this step), §4, §5 (fields only), §5.1, §6,
§8, §10, §12, §14.

## Global Constraints

- Migration `0025_projects.sql` only adds tables. Merging deploys the Railway test client and migrates on start.
- Nothing private in the data space or on the public pages: no team names, no premises, no user ids (§6).
- Residents see published projects only; drafts only admins and the project's team.
- Every write is audited with the person as actor; the module must be on (`ModuleService.Require`).
- Amounts are integers in minor units (kopecks); the currency is a module setting (default UAH).
- Dates are days (`YYYY-MM-DD`), entered with `DayInput`, shown with `formatDay`.
- Every new screen at 1280 and 375 px in UK and EN in `scripts/layout-check.mjs`.
- Public repo: made-up names and places only.
- Contributions, expenses, files, CSV, Telegram, Feed updates and the bot are steps 2–5: not built here.

## Builder calls (for the PR description)

1. **Draft is separate from status.** `published_at` NULL = draft; the five statuses (§4.1) apply to drafts too.
   Publishing needs only a title.
2. **Who changes what.** Project permission: everything of the project in step 1 (details, cover, dates, scope,
   premise types, ways to pay, switches, site page, linked polls, project status, stages and their collection
   settings). Work permission: stage statuses only. Money: nothing yet in step 1 (it gets contributions and expenses
   in steps 2–3). Admins: everything, plus team, publish, delete, reopen (§8).
3. **Done and Cancelled** projects are read-only for the team; an admin may still edit them and reopens one by
   choosing Idea, Preparation or Execution.
4. **Hidden default stage.** Every project has at least one stage row. While its only stage is the hidden one, the
   project "has no stages" and its collection fields are edited on the project. Adding the first stage turns the
   hidden stage into that stage (it keeps the collection settings, and from step 2 its contributions); deleting the
   last stage turns it back into the hidden one. A stage with an open collection cannot be deleted.
5. **One open collection per project** is checked in step 1 already (a unique index plus a friendly validation error).
6. **Ways to pay** are a JSON list on the project (up to 5): jar (link), account (recipient, IBAN, purpose), cash
   (to whom, free text), other (free text). Cash "to whom" is free text, not a user link.
7. **Linked polls** may be any poll that is not a draft; residents see them as links to the cabinet poll.
8. **Site page link** is a site path (`/cameras`) or an `https://` address.
9. **`projects.list`** has the design's columns plus `description`, `pay_ways`, `currency` and `updated_at` (all
   allowed for the public by §6) so the default project page needs nothing else. Amounts there are in currency
   units (`250.5`), not kopecks, because AI-built pages read them as they are. Stages are a JSON text column.
10. **Counted premises** (the "of M" of §4.2) are computed in step 1: premises in the scope whose type is ticked;
    archived houses' premises do not count. They refresh with every project change and at startup; step 2's
    batching worker will also refresh after stock changes.
11. **Who sees the cabinet section.** Residents and admins see published projects (Active / Finished). A team member
    who is not a resident sees only **My projects**. Team members appear to residents by name with their
    permission words; never on the site.
12. **Cover** is an image asset like a Feed image; team members upload it from the cabinet
    (`POST /api/v1/projects/{id}/cover`), served to viewers through `GET /api/v1/projects/{id}/cover`, and publicly
    only through `projects.list` when that item is public.
13. **Audit target** is always the project (`project:<id>`); stage actions name the stage in details, so one project's
    history is one filter.
14. **Page name `projects`.** New site drafts may not add `projects.html` unless the published site already has it;
    a site with one keeps it and that page wins over the default list (`ModulePageNames`, separate from
    `ReservedPageNames`).
15. **No stage reordering** in step 1: stages are added in order; delete and add again to change it.

## Review Focus

1. Permission matrix: each tick alone (Money / Work / Project), none, admin, a resident of another project — every
   cabinet write refused or allowed as §8 says (Task 6 HTTP table test).
2. Drafts never leak: not in `/api/v1/projects`, not in `projects.list`, 404 to a resident by id.
3. `projects.list` and the public pages carry no team names, user ids or premises (Task 3 and Task 6 grep tests).
4. Hidden stage: add first stage, add second, delete back to one, delete last → back to hidden; never two hidden.
5. Module off → every route answers `module_disabled`, cabinet nav entry gone, `projects.list` blocked.

---

### Task 1: Migration 25 and the repo

**Files:**
- Create: `internal/storage/sqlite/migrations/0025_projects.sql`, `internal/storage/sqlite/projects.go`,
  `internal/storage/sqlite/projects_test.go`, `internal/domain/project.go`
- Modify: `internal/domain/users_service.go` (`Repos.Projects`), `internal/storage/sqlite/repos.go`

**Schema:** `projects` (title, summary, description, cover_asset_id → assets SET NULL, status, scope
community|houses|entrances, premise_types JSON, planned_start / planned_end / actual_end, pay_ways JSON,
show_contributors, show_expenses, show_on_site, site_page, published_at, created/updated by/at);
`project_houses`, `project_entrances`, `project_polls` (FK cascade both ways); `project_team` (user, money, work,
manage, added_by, added_at; index on user_id); `project_stages` (project, position, hidden, title, status, target,
collection_open, suggest none|equal|area, created/updated at; unique partial indexes "one hidden" and "one open").

**Interfaces:** `Project`, `ProjectStage`, `PayWay`, `TeamMember`, `ProjectPerms{Money, Work, Manage}`;
`ProjectRepo{Create, Update, Get, Delete, List(ProjectFilter), Stages, CreateStage, UpdateStage, DeleteStage, Team,
SetTeam, TeamOf(userID), CountPremises(scope, houseIDs, entranceIDs, types)}`.

- [ ] Round-trip test (every field, links, team, stages, both unique indexes, cascade on delete) → FAIL → implement → PASS.
- [ ] Commit `feat(projects): tables and repository`.

### Task 2: Domain — permissions in one place, projects, stages, team

**Files:** Create `internal/domain/project_perms.go`, `project_service.go`, `project_stages.go`,
`project_service_test.go`; modify `audit.go` (actions), `page.go` / `page_service.go` (`ModulePageNames`).

**Interfaces:**
- `type ProjectOp` (`OpView`, `OpEdit`, `OpStageStatus`, `OpAdmin`); `ProjectAccess{Admin, Resident, InTeam, Perms}`
  with `Can(p, op) error` — the single check (drafts, finished projects, ticks).
- `ProjectService{R, Now, Modules, Data, I18n, DefaultLocale}`: `Def()`, `Create`, `Get(id, u)`, `View(id, u)`,
  `List(tab, u)`, `Mine(u)`, `Update(id, ProjectInput, u, a)`, `SetStatus`, `Publish`, `Delete(reason)`, `Reopen`,
  `SetTeam`, `SetCover`, `AddStage`, `UpdateStage`, `DeleteStage`, `Counted`, `Settings/SaveSettings` (currency),
  `Refresh`.
- Audit: `project.created|updated|published|deleted|status_changed|team_changed`, `stage.created|updated|deleted|status_changed`.

- [ ] Tests: permission matrix per tick and admin; drafts hidden; finished read-only for team; hidden stage rules;
  one open collection; counted premises (community incl. community premises, houses, entrances, types, archived);
  validation (lengths, pay ways, site page, polls not draft, IBAN); audit before/after; `ModulePageNames`.
- [ ] Commit `feat(projects): domain with permissions, stages and team`.

### Task 3: Data space `projects.list`

**Files:** `internal/domain/project_data.go`, test in `project_service_test.go`.

- [ ] Ensure creates the table (visibility public), Refresh writes one row per published project with Show on site;
  test that drafts, hidden-from-site projects, team names and user ids never appear. Commit.

### Task 4: Wiring

**Files:** `cmd/homelander/main.go` (service, registry after property), `internal/httpapi/public.go` (`API.Projects`),
`cmd/homelander/demo_projects.go` (made-up demo projects; the demo resident in one team).

- [ ] Build, `go test ./cmd/...`, commit.

### Task 5: HTTP

**Files:** Create `internal/httpapi/projects.go`, `projects_cabinet.go`, `projects_test.go`; modify `modules.go`,
`cabinet.go`.

Admin: `GET/POST /admin/projects`, `GET /admin/projects/{id}`, `PUT /admin/projects/{id}/team`,
`POST /admin/projects/{id}/publish|reopen|delete`, `GET/PUT /admin/projects/settings`.
Cabinet: `GET /projects?tab=active|finished|mine`, `GET /projects/options`, `GET/PATCH /projects/{id}`,
`POST/DELETE/GET /projects/{id}/cover`, `POST /projects/{id}/stages`, `PATCH/DELETE /projects/{id}/stages/{stageId}`.

- [ ] Table test over every cabinet write × {none, money, work, project, admin, other project's lead}; drafts 404;
  module off; bodies grep-checked for private fields. Commit.

### Task 6: Web — API, admin, cabinet, public pages

**Files:** `web/src/api/projects.ts`, `web/src/lib/money.ts`, `web/src/pages/admin/projects/*`,
`web/src/pages/cabinet/projects/*`, `web/src/pages/projects/*` (public), `App.tsx`, `AdminLayout.tsx`,
`cabinet/sections.ts` (icon), `lib/reservedPages.ts` (`modulePages`), locales.

- [ ] vitest: admin list/create/team/publish/delete; cabinet list tabs, page read-only for residents, Manage only with
  permissions, Work-only sees stage statuses only; public list and page read `projects.list`, site page wins;
  money formatting. Commit.

### Task 7: Layout check, docs, PR

- [ ] `scripts/layout-check.mjs`: admin list, admin project, settings; cabinet list, page, mine, manage (lead and
  work-only); public list and page. `make layout` (UK + EN, 1280 / 375), look at every shot.
- [ ] Docs EN + UK: `guide/projects.md` (+ sidebar), cabinet page, configuration (currency), modules table, audit
  actions, README line. No presentation changes.
- [ ] `go test ./...`, `go vet`, web `tsc`, `vitest`, `oxlint`, docs build. PR "Projects, step 1: core, scope, stages,
  team, pages"; CI green; do not merge.
