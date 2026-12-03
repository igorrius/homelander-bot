# Reports, step 3: the register and coverage reports (#132) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Two reports about the whole community at both levels: the **register (ownership)** report (§5.3), only
while the Property module is on, and the **coverage** report (§5.4: premises with at least one registered resident).
The admin panel gets a **Reports** tab on **Community → Housing stock** (both) and a **Report** tab on **Property**
(the register report); the cabinet's **My home** shows both as counts with the open-level PDFs.

**Architecture:** a small `CommunityReportService` (`internal/domain/community_report.go`) reads the community's
premises once (`PremiseRepo.List`, active houses, with the counted residents), the pending applications per premise
(a new `PremiseRepo.PendingApplications`), and with Property on the ownership states (`PropertyRepo.PremiseStates`)
and records (`PropertyRepo.ExportOwnerships`, for owners and shares). It builds the `domain.Report` of a kind at a
level; every privacy rule of §5.3 / §5.4 / §6 is decided there. HTTP:
`GET /api/v1/admin/reports/{kind}/{format}` (admins, both levels, svg / pdf / png / csv),
`GET /api/v1/reports` (the cabinet's counts) and `GET /api/v1/reports/{kind}/pdf` (the open PDF), through step 1's
`writeReport`.

**Tech Stack:** Go (domain, sqlite, httpapi), the step-0 renderer `internal/report`, React + Mantine (the shared
`ReportPanel`), Vitest, Playwright layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-03-reports-design.md` — §5 (sections, small sections), §5.3, §5.4, §6, §9,
§12, §13 calls 1, 3, 7, 10, 14. Pattern: steps 1–2 (`poll_report.go`, `project_report.go`, `ReportPanel.tsx`).

## Global Constraints

- No names, phones or owner identity anywhere, closed level included (call 10): the register table has the number of
  verified owners and their shares' sum, never who they are.
- Open level: counts, the donut and the ranking only — no grid, no per-flat table, no CSV (call 3).
- Open rankings fold sections with fewer than 3 premises in scope into "Other" (an "Other" under 3 is left out).
- The register report needs Property: off → `ErrModuleOff` (HTTP 404 `module_disabled`), no tab, no cabinet line
  (call 14). Coverage works without it.
- Nothing on the public site (call 4). A download is in the reader's language (call 7).
- No migration.

## Builder calls (for the PR description)

1. **Scope: the whole community**, no house filter: sections already split it by house and entrance, and the PDF
   has a grid page per house. Archived houses are left out (as the stock's own lists).
2. **Coverage counts apartments** (the premises people live in, as the house page's coverage by entrance does);
   other types with residents are a facts block ("Non-residential: 2 of 5"); a community without apartments counts
   every premise. At the open level a type with fewer than 3 premises is left out of the facts.
3. **Coverage tones (closed):** has residents (someone active or awaiting activation), only an application waiting
   (everyone counted is awaiting approval), nobody. The donut at both levels is covered / not, as the counting rule
   says (an application counts, as in house statistics); the closed donut splits "only an application".
4. **Register premises:** every premise of every type. Donut and ranking: verified / pending / none
   (`PropertyRepo.PremiseStates` today); the ranking's share is verified, its note the pending count.
5. **Premises by type** are bars (count per type); **areas** are facts (total, living, known for N of M, missing).
6. **Register table (closed):** premise, total area, state, verified owners (distinct owners of verified records held
   today), shares sum ("2/3"; "—" without verified records). **Coverage table (closed):** premise, residents
   (counted), applications waiting.
7. **Endpoints** as above; kinds `register`, `coverage`. Audit `report.exported` on target `premises` with
   `{kind, level: "closed", format}` for closed downloads (not the preview).
8. **Cabinet:** a "Community in numbers" block at the bottom of **My home**, for every resident: coverage (and
   ownership with Property on) as counts with a **Report (PDF)** button each.

## Review Focus

- `TestRegisterReportOpen` / `TestCoverageReportOpen`: no grid, no table, folded sections, no names / phones.
- `TestRegisterReportClosed`: table columns, owners and shares, no owner names.
- `TestRegisterReportPropertyOff`: ErrModuleOff; HTTP 404; summary without register.
- HTTP per role: admin, resident, non-resident user, anonymous.

---

## Tasks

### Task 1: Read

**Files:** `internal/domain/premise.go`, `internal/storage/sqlite/premises.go`, `premises_test.go`.

- [ ] `PremiseRepo.PendingApplications(ctx) (map[int64]int, error)`: per premise, residents awaiting approval.

### Task 2: The models

**Files:** `internal/domain/community_report.go`, `internal/domain/community_report_test.go`,
`locales/{en,uk}.json`.

- [ ] Tests field by field for both kinds at both levels, property off, small sections, anti-goals.
- [ ] `CommunityReportService{R, Now, Modules, I18n, DefaultLocale, Location}`: `Build(ctx, kind, level, lang)`,
  `Summary(ctx)`, `Kinds(ctx)`, `ReportExported`, `Locale`.

### Task 3: HTTP

**Files:** `internal/httpapi/community_report.go`, `community_report_test.go`, `admin.go`, `cabinet.go`,
`public.go` (API field), `apitest_test.go`, `cmd/homelander/main.go`.

### Task 4: Web

**Files:** `web/src/api/communityReports.ts`, `web/src/components/CommunityReports.tsx`,
`pages/admin/stock/StockHeader.tsx` + `StockReportsPage.tsx`, `pages/admin/property/PropertyHeader.tsx` +
`PropertyReportPage.tsx`, `App.tsx`, `pages/cabinet/MyHomeCard.tsx`, locales, tests.

### Task 5: Docs, layout check, walkthrough, PR

- [ ] Reports guide (EN + UK) gets both sections; Housing stock, Property and cabinet guides link; screenshots.
- [ ] Layout check shots, UK / EN, 1280 / 375.
- [ ] Walkthrough per role on the demo with screenshots on `claude/pr-<n>-walkthrough`; PR; CI green; no merge.
