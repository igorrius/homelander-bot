# Reports, step 2: the project report (#132) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A project's report at both levels, about the whole project as the chat status message shows it: with the
collection on, the collection report (§5.2: collected of the stages' targets, who contributed by section, bars per
stage, the grid and the per-flat table by level, expenses); with it off, the progress report (§5.2.1). The admin
panel gets a **Report** tab on the project page, the cabinet a **Report** button on the project page (open PDF for
residents and Work; the level switch with PDF / CSV for the Money and Project team).

**Architecture:** `internal/domain/project_report.go` builds the `domain.Report` of a project at a level from
`ProjectService.detail` (the same totals as `StatusMessage`, so the two always agree) plus two new reads of the
contributions repo: the premises that count for the project and each premise's money per stage. Every privacy rule
of §5.2 / §6 is decided there; who gets which level and file is in `project_perms.go` (`ProjectAccess.ReportLevels`,
`ReportFormats`). One HTTP handler serves both places (`/api/v1/admin/projects/{id}/report/{format}` with the
admin's rights, `/api/v1/projects/{id}/report/{format}` as `CabinetUser`), through step 1's `writeReport`.

**Tech Stack:** Go (domain, sqlite, httpapi), the step-0 renderer `internal/report`, React + Mantine (shared
component in `web/src/components/projects/`), Vitest, Playwright layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-03-reports-design.md` — §5 (sections, small sections), §5.2, §5.2.1, §6,
§9, §12, §13 calls 2, 7, 10, 13. Pattern: step 1 (`internal/domain/poll_report.go`, `internal/httpapi/poll_report.go`,
`web/src/components/PollReport.tsx`).

## Global Constraints

- No names or phones anywhere, closed level included (call 10). Other sources are shown as one total, never by
  their names (a source's name may be a person's).
- Open level: no per-flat amounts; the grid (and the yes / no table) only with **Open collection**
  (`ShowContributors`), and then only the premises residents may see listed (`listedContributors`, consent).
- Open level rankings fold sections with fewer than 3 premises in scope into "Інші" (an "Інші" under 3 is left
  out); a section's sum shows only when at least 3 of its premises contributed, else "—" (call 2) — and, so the
  hidden sums cannot be worked out from the total, more sums are hidden until the money nobody can see is from at
  least 3 premises or none.
- Expense lines only at the closed level or with **Show expense lines**; the total always (when expenses are on).
- Drafts have no report; nothing on the public site (call 4).
- A download is in the reader's language (`?lang=` → `User.Locale` → community) (call 7).
- The totals equal the status message's (#143): collected, the sum of all stages' targets, contributed of counted,
  "Зараз збираємо на" for the open (not hidden) stage.
- No migration.

## Builder calls (for the PR description)

1. **Levels and files.** Admins: both levels, PDF / PNG / CSV (+ SVG preview). Team with Money or Project: both
   levels, PDF / CSV (+ preview) in the cabinet. Work-only and residents who see the project: the open PDF. Drafts:
   none (409 `project_draft`). Rules in `ProjectAccess.ReportLevels` / `ReportFormats`.
2. **Complementary hiding of section sums.** The open level hides a section's sum under 3 contributors (call 2);
   because the total and other sources are shown, the hidden sums together are total − shown sums. When that
   remainder is the money of 1–2 premises, the shown sum of the section with the fewest contributors is hidden as
   well, until the remainder is from 0 or at least 3 premises.
3. **Other sources** are one number (a donut part), without their names.
4. **Grid with consent.** With Open collection the open grid paints only the premises residents may see listed;
   when consent hides some, the other tone reads "No mark" instead of "Not contributed" and a note says why.
5. **Open per-flat table** with Open collection: premise and "contributed" yes / — (the grid as rows; the CSV).
   Closed table: premise, contributed, pending, and with an open stage that suggests amounts its suggested and
   still-suggested (suggested − the premise's confirmed money to that stage, not below 0).
6. **Premises out of scope** that gave money count in the total (as the status message) but not in sections or
   the grid; the closed table lists them after the scope with a mark.
7. **Stage bars:** collected of the stage's target (relative bars without one), the note is the stage's status
   ("Збір відкрито" for the open one). Progress report: a bar per stage painted by state with its state and closing
   date in words (a new `Bar.Text`, shown instead of the numbers).
8. **Donut:** with a target, money: from premises / other sources / still to collect, the centre the share of the
   target; without one, premises contributed / not. Progress report: stages by state (or the team's percentage).
9. **Expenses** are a bars block (each line: what · date, amount) after the stages.
10. **Endpoints:** `GET /api/v1/admin/projects/{id}/report/{format}?level=&lang=` and
    `GET /api/v1/projects/{id}/report/{format}?level=&lang=` (`svg`, `pdf`, `png`, `csv`). The cabinet project DTO
    gets `report: {levels, formats} | null`. Audit `report.exported` on `project:<id>` with
    `{kind: "project", level: "closed", format}` for closed downloads (not the preview).

## Review Focus

- Open level: no money per premise anywhere (`TestProjectReportOpenNoPerFlatMoney`), no grid / table without Open
  collection, small sections folded, sums hidden under 3 and their complement (`TestProjectReportHidesSmallSums`).
- Totals equal the status message (`TestProjectReportAgreesWithStatus`).
- Work-only member, resident, outsider, anonymous, draft (`TestProjectReportRoles`).

---

## Tasks

### Task 1: Reads

**Files:** `internal/domain/project_contribution.go`, `internal/storage/sqlite/project_contributions.go`,
`internal/storage/sqlite/project_contributions_test.go`.

- [ ] `ContributionRepo.CountedPremises(ctx, q ScopeQuery) ([]int64, error)` — ids of the premises that count.
- [ ] `ContributionRepo.PremiseMoney(ctx, projectID) ([]PremiseStageMoney, error)` — `{PremiseID, StageID,
  Confirmed, Pending}` for premise contributions.
- [ ] Repo test for both. Commit.

### Task 2: Levels in perms

**Files:** `internal/domain/project_perms.go`, `internal/domain/project_report_test.go`.

- [ ] `ProjectAccess.ReportLevels(p) []ReportLevel` (nil for a draft or someone who cannot see the project; open for
  viewers; open + closed for `SeesMoney`); `ReportFormats(p)` (admin: svg pdf png csv; closed-level team: svg pdf
  csv; others: pdf); `CanReport(p, level, format) error`.

### Task 3: The model

**Files:** `internal/domain/project_report.go`, `internal/domain/project_report_test.go`, `internal/domain/report.go`
(`Bar.Text`), `internal/report/layout.go`, `locales/{en,uk}.json`.

- [ ] Tests field by field: collection closed, collection open (with / without Open collection), progress report
  both levels, small sections and hidden sums (with the complement), no names / phones / other source names,
  expense lines by switch, agreement with `StatusMessage`, suggested / still suggested.
- [ ] Implement `ProjectService.Report(ctx, id, level, format, lang, u)` (authorize + `CanReport`),
  `ProjectService.BuildReport(ctx, p, level, lang)`, `ProjectService.ReportExported`, `Locale`.

### Task 4: HTTP

**Files:** `internal/httpapi/project_report.go`, `internal/httpapi/projects.go` (routes, DTO `report`),
`internal/httpapi/project_report_test.go`.

- [ ] Tests per role (admin; Money, Project, Work members in the cabinet; resident; outsider; anonymous; draft) and
  format; closed PDF audited, preview not; busy → 503; no public route.

### Task 5: Web

**Files:** `web/src/api/projects.ts`, `web/src/components/ReportPanel.tsx` (shared with polls),
`web/src/components/projects/ProjectReport.tsx`, `web/src/pages/admin/projects/ProjectAdminPage.tsx` (tabs Overview
/ Report), `web/src/pages/cabinet/projects/ProjectPage.tsx` (button), locales, tests.

### Task 6: Docs, layout check, walkthrough, PR

- [ ] Reports guide (EN + UK) gets "The project report"; the Projects guide links to it; screenshots 1280 / 375.
- [ ] Layout check shots for the tab and the button, UK / EN.
- [ ] Walkthrough per role with screenshots on `claude/pr-<n>-walkthrough`; PR; CI green; no merge.
