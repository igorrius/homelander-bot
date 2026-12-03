# Reports, step 1: the poll report (#132) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A poll's report at both levels: one domain function builds the `domain.Report` of a poll (open for
residents, closed for admins); the admin panel gets a **Report** tab (SVG preview, Open / Closed, PDF, PNG, CSV), the
cabinet a **Report** button (open level, PDF) for residents in the poll's scope; closing a poll now keeps who could
vote, so a closed poll's report never drifts.

**Architecture:** `internal/domain/poll_report.go` turns a poll, its ballots and the units that could vote into a
`domain.Report` at a level; every privacy rule of §5.1 is decided there and tested field by field. Sections come from
a new `PollService.TurnoutBySection` (entrances where premises have them, else houses, community premises their own
section). A new table `poll_eligible` stores the units that could vote at closing (migration 0032). HTTP renders
through one `report.Renderer` per server (`API.Reports`), into a buffer, so busy / timeout errors become JSON with
friendly texts; closed-level downloads go to the audit log as `report.exported`.

**Tech Stack:** Go (domain, sqlite, httpapi), the step-0 renderer `internal/report`, React + Mantine (admin tab,
cabinet button), Vitest, Playwright layout check, VitePress docs EN + UK.

**Spec:** `docs/superpowers/specs/2026-12-03-reports-design.md` — §5 (sections, small sections), §5.1, §6, §9, §12,
§13 calls 1, 5, 7, 10, 11, 12. Engine: `docs/superpowers/plans/2026-12-03-reports-step0-engine.md`.

## Global Constraints

- No names or phones anywhere in a report, closed level included (§2, call 10). A report is about premises.
- Open level = what residents may see today: results only when `Poll.ResultsVisible()`; grid and per-flat rows only
  with `Poll.OpenVote` **and** visible results (call 11, the cabinet's `toCabinetPoll` rule).
- Open-level rankings fold a section with fewer than 3 premises (people in person mode) in scope into "Інші" / "Other".
- Person mode: no grid, no per-flat table at either level (call 5).
- No report on the public site (call 4); `/api/v1/public/*` and `/site/*` gain nothing.
- A download is in the reader's language: `User.Locale`, else the community's (`SiteSettings.DefaultLocale`) (call 7).
- Migrations additive only; the next free number is 0032 (main took 0031).
- Repo is public: demo data only.

## Builder calls (for the PR description)

1. **Which polls have a report:** open and closed ones. A draft has nothing to show and a cancelled poll has no
   results; both answer 404 / 409 and show no tab or button.
2. **Sections:** a premise with an entrance counts in "House · entrance N"; a premise of a house without one counts
   in the house; community premises are "Спільні приміщення" / "Community premises". With one house in scope the
   house name is left out ("Під'їзд 2"). Ranking title: by entrance / by house / by house and entrance, after what
   the sections are.
3. **Person mode sections:** a person counts once, in the section of their first residency in the poll's scope (by
   house, then number, as voting orders them). A ballot of someone who no longer lives in scope counts in the donut
   (the tally) but in no section.
4. **Eligible units at closing:** `poll_eligible(poll_id, unit, premise_id)` + `polls.eligible_kept`. `premise_id` is
   the unit's premise (person mode: the premise of the section above), so a closed person-mode poll keeps its
   sections too. Polls closed earlier (`eligible_kept = 0`) use today's residents and the report says so in a note.
5. **Grid = the poll's units:** premises that could vote plus premises that voted, not every premise of the house;
   the legend's counts then add up to the donut. Single choice paints each flat by its option; multiple choice paints
   voted / not voted (one colour per flat would hide the other answers) and the table lists every answer.
6. **"Інші" of fewer than 3 is left out too:** folding a lone flat into "Інші" would still show "0 / 1"; when the
   folded sections together have fewer than 3 units the row is dropped (the donut still counts them) and a note says
   why.
7. **KPIs:** voted of eligible; with visible results, the rule's option against its base (or, without a rule, the
   leading option against the votes cast); the decision ("passed" / "not passed") is the rule bar's note.
8. **Per-flat table rows** include flats that did not vote (the grid shows them too). Closed level adds when (in the
   community's time zone, `PollService.Location`) and channel (Telegram / cabinet).
9. **Language:** the page passes its own language (`?lang=`, the web keeps it in the browser only), then
   `User.Locale`, then the community's. A person reading the cabinet in English gets an English PDF.
10. **Report in scope (cabinet):** a resident who may vote in the poll now, or, for a closed poll with kept units, one
   whose premise (person mode: themself) is among them. Admins always get the button. Everyone else: no button and
   403 on the endpoint.
11. **Endpoints:** `GET /api/v1/admin/polls/{id}/report/{format}?level=open|closed` (`svg`, `pdf`, `png`, `csv`) and
    `GET /api/v1/polls/{id}/report/pdf` (cabinet, open level). Busy → 503 `report_busy`, timeout → 503
    `report_timeout`. Audit `report.exported` on the poll's target with `{kind: "poll", level: "closed", format}`
    for closed PDF / PNG / CSV downloads (the preview is not a download).

## Review Focus

- A poll whose results are hidden (secret, running, no live results) at the open level: no bars, no grid, no table,
  no option KPI — test `TestPollReportOpenHidesSecretRunning`.
- Open vote but results not yet visible (running, no live results): still no grid and no table — same test, variant.
- A section of 1–2 flats at the open level never shows on its own — `TestPollReportFoldsSmallSections`.
- People moving after a poll closed: the closed poll's report keeps its donut, sections and grid —
  `TestPollReportUsesKeptUnits`.
- A resident of another house opening the cabinet: no button, 403 — `TestPollReportCabinetRoles`.

---

## Tasks

### Task 1: Keep who could vote (storage + closing)

**Files:** `internal/storage/sqlite/migrations/0032_poll_eligible.sql`, `internal/storage/sqlite/polls.go`,
`internal/storage/sqlite/polls_test.go`, `internal/domain/poll.go`, `internal/domain/poll_service.go`,
`internal/domain/poll_service_test.go`.

**Interfaces:**
- Produces: `type EligibleUnit struct{ Unit PollUnit; PremiseID int64 }`; `PollRepo.KeepEligible(ctx, pollID int64,
  units []EligibleUnit) error` (sets `eligible_kept = 1`); `PollRepo.KeptEligible(ctx, pollID int64) ([]EligibleUnit,
  bool, error)`; `PollService.EligibleAt(ctx, p Poll) (units []EligibleUnit, kept bool, err error)` — kept units of a
  closed poll that has them, else today's (kept false).

- [ ] Migration: `CREATE TABLE poll_eligible (poll_id INTEGER NOT NULL REFERENCES polls(id) ON DELETE CASCADE, unit
  TEXT NOT NULL, premise_id INTEGER, PRIMARY KEY (poll_id, unit)) WITHOUT ROWID;` and `ALTER TABLE polls ADD COLUMN
  eligible_kept INTEGER NOT NULL DEFAULT 0`.
- [ ] Repo test `TestPollEligibleKept`: unknown poll → `kept false`; after `KeepEligible` with an apartment and a
  person unit → both back with premise ids, `kept true`; an empty list still sets `kept true`.
- [ ] Domain test `TestPollCloseKeepsEligible`: close a poll with residents in flats 1, 2; then a third resident moves
  in and flat 1's resident moves out; `EligibleAt` returns flats 1, 2 with `kept true`, and `Result.Eligible == 2`.
  Person mode: the unit is the user, its premise their first residency in scope.
- [ ] `eligibleUnits` gains the person's premise (first residency in scope); `close` stores the units in the same
  transaction. Run `go test ./internal/storage/... ./internal/domain/ -run 'Eligible|Close'`. Commit.

### Task 2: Turnout by section

**Files:** `internal/domain/poll_read.go`, `internal/domain/poll_report_test.go`.

**Interfaces:**
- Consumes: `EligibleAt`.
- Produces: `type SectionTurnout struct{ HouseID, EntranceID int64; EntranceNumber int; EntranceName string; Voted,
  Eligible int }`; `PollService.TurnoutBySection(ctx, p Poll) ([]SectionTurnout, error)` — by house order (id),
  entrances by number, the house's premises without an entrance after its entrances, community premises last. Works in
  both modes.

- [ ] Test `TestTurnoutBySection`: a house with two entrances (premises made with `EntranceID`), a house without, a
  community premise; voted / eligible per section; person mode counts a person with two flats once.
- [ ] Implement; `TurnoutByHouse` stays as is. Commit.

### Task 3: The poll report model

**Files:** `internal/domain/poll_report.go`, `internal/domain/poll_report_test.go`, `internal/domain/audit.go`,
`locales/en.json`, `locales/uk.json`.

**Interfaces:**
- Consumes: `EligibleAt`, `TurnoutBySection`, `BuildGrid`, `SortRanking`.
- Produces: `PollService.Report(ctx, p Poll, level ReportLevel, lang string) (Report, error)` (draft → `ErrNotFound`,
  cancelled → `ErrConflict`); `PollService.InReportScope(ctx, p Poll, u User) (bool, error)`;
  `PollService.ReportExported(ctx, a Actor, id int64, level ReportLevel, format string) error` (audits only the closed
  level); `ActReportExported = "report.exported"`; `PollService.Locale(ctx) string` (the community's language);
  texts `report.poll.*` in both locales.

- [ ] Tests, field by field against §5.1 (each a `t.Run` per level):
  - `TestPollReportClosedLevel`: Title = question; Subtitle has state, dates, who votes, count mode; KPIs voted of
    eligible; Donut voted / not voted; Ranking by section; Bars = options with counts and the rule's note; Grids per
    house painted by option (single choice); Table columns flat, voted, option, when, channel.
  - `TestPollReportOpenVisible` (open vote, closed): same Bars and grid; Table columns flat, voted, option only.
  - `TestPollReportOpenHidesSecretRunning`: secret running poll and open-vote running poll without live results —
    no Bars, no Grids, no Table, one KPI, a note why; live results on + open vote → grid and table appear.
  - `TestPollReportFoldsSmallSections`: open level folds sections with < 3 units into one "Інші" row; closed shows them.
  - `TestPollReportPersonMode`: no Grids, no Table at both levels; Ranking counts people.
  - `TestPollReportUsesKeptUnits` and the legacy note for a closed poll without kept units.
  - `TestPollReportNoNamesOrPhones`: residents with distinctive names and phones; the report's JSON at both levels
    contains none of them.
  - `TestPollReportMultipleChoice`: grid tones done / none; the table lists all answers.
- [ ] Implement. Texts (UK / EN) for title parts, KPIs, donut parts, ranking titles, "Інші", community premises,
  results, passed / failed, table columns, channels, notes (secret, results later, multiple choice, legacy). Commit.

### Task 4: HTTP

**Files:** `internal/httpapi/poll_report.go`, `internal/httpapi/polls.go` (route, cabinet DTO `report`),
`internal/httpapi/public.go` (`API.Reports *report.Renderer`), `cmd/homelander/main.go`,
`internal/httpapi/apitest_test.go`, `internal/httpapi/poll_report_test.go`.

**Interfaces:**
- Consumes: `PollService.Report`, `InReportScope`, `ReportExported`, `report.Renderer`, `domain.WriteReportCSV`.
- Produces: the endpoints of call 11; `cabinetPollDTO.Report bool` (JSON `report`).

- [ ] Tests `TestPollReportAdmin` (each format and level: status, content type, disposition; closed PDF writes one
  `report.exported` entry, the SVG preview none; bad level / format → 422 / 404; draft → 404),
  `TestPollReportCabinetRoles` (resident in scope 200 PDF + `report: true`; out of scope 403 + `report: false`;
  `?level=closed` ignored — always open; admin route 403 for residents; anonymous 401; no `/api/v1/public` or
  `/site/` route), `TestPollReportBusy` (a renderer with its slot held → 503 `report_busy`).
- [ ] Implement; the reader's language is `?lang=` (supported ones), else `User.Locale`, else `Polls.Locale(ctx)`.
  Commit.

### Task 5: Web

**Files:** `web/src/api/client.ts` (`apiBlob`), `web/src/api/polls.ts`, `web/src/lib/download.ts`,
`web/src/components/PollReport.tsx`, `web/src/pages/admin/PollPage.tsx` (tabs Overview / Report via `?tab=`),
`web/src/pages/cabinet/PollPage.tsx` (button), `web/src/locales/{en,uk}.json`, tests next to the pages.

- [ ] Tests: admin tab shows the preview `<img>` from the SVG blob, switching to Closed refetches with
  `level=closed`, the three downloads call the right paths, a 503 `report_busy` shows the friendly text; cabinet
  shows the button only with `report: true` and downloads `/polls/{id}/report/pdf`.
- [ ] Implement; `errors.report_busy` / `errors.report_timeout` texts. `npm test`, `npm run lint`, `npm run build`.
  Commit.

### Task 6: Demo, docs, layout, walkthrough, PR

- [ ] Layout check: shots `poll-report` (admin tab) and `cabinet-poll` (button) at 1280 / 375, UK and EN
  (`ONLY='poll'`, `PW_CHANNEL=chrome`).
- [ ] Docs EN + UK: new `guide/reports.md` (what reports are, levels, the poll report, where to find it), sidebar,
  the polls guide links to it, README feature line; `docs/development.md` Reports section gets "the poll report"
  paragraph; screenshots at 1280 / 375.
- [ ] Walkthrough on the demo with screenshots (admin tab Open / Closed, PDF first page and PNG for the open-vote
  closed poll and the secret running poll, UK; resident in scope from the cabinet; resident out of scope; both CSVs);
  images on `claude/pr-<n>-walkthrough`.
- [ ] `go test -race ./...`, `golangci-lint run`, web checks; PR "Reports, step 1: the poll report"; CI green; no
  merge.
