# Reports, step 5: MCP report tools (#132) — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** An admin's AI model makes custom, beautiful reports and presentations (§1, owner's split point 2). The MCP
server (admin-only, `User.MCPEnabled()`) gets three read tools over the four basic reports — `report_list`,
`report_data`, `report_file` — and a **report guide** (resource + `report_guide` tool) that the model reads first. The
guide makes the visible **"Powered by Homelander"** credit with the repository link a requirement on everything the
model makes, keeps per-flat data off the public site, and explains levels and privacy.

**Architecture:**

- **`domain.ReportLibrary`** (`internal/domain/report_library.go`): one place that knows which reports the
  community has now and builds any of them by `(kind, id, level, lang)` for an active admin.
  - `List(ctx, u)`: polls that are open or closed (no drafts, no cancelled — as the admin panel's Report tab), every
    published project (finished and cancelled too, as the Report tab and posting allow), the register while Property
    is on, coverage always; a module that is off contributes nothing. Each entry lists its levels and, per level,
    its formats: `pdf`, `png`, `svg` always, `csv` only when that level has the per-flat table. The table rules are
    the builders' own, moved into small predicates the builders now call too (`Poll.reportPerFlat`,
    `Project.reportTable`; register and coverage: closed only).
  - `Build(ctx, kind, id, level, lang, u)`: the builders of steps 1–3 (`PollService.Report`,
    `ProjectService.BuildReport`, `CommunityReportService.Build`); non-admins get `ErrForbidden`.
  - `Exported(ctx, a, action, kind, id, level, format)`: the audit row on the report's target (poll, project,
    `premises`), at any level — the caller decides when to log: `report.exported` for a file, the new `report.read`
    for the data.
- **`internal/mcpserver/report_tools.go`**: the tools, registered when `Deps.Reports` is set; `Deps.Render` is the
  server's one renderer (`internal/report.Renderer`, one render at a time).
  - `report_list` → `{reports: [{kind, id, title, state, levels: [{level, formats, table}]}]}`.
  - `report_data(kind, id, level, lang?)` → `{kind, id, level, lang, report}`: `report` is `domain.Report` as JSON
    (it has no field for a name or a phone). Default language: the community's.
  - `report_file(kind, id, level, format, lang?)` → a text line (file name, size, what it is) plus the file: PNG as
    image content, PDF as an embedded resource with a base64 blob, SVG and CSV as embedded text resources.
    A busy or slow renderer (`domain.ErrReportBusy`) is a tool error that says to try again in a minute; a CSV of a
    level without the table is a tool error that says which level has one.
- **Guide:** `internal/mcpserver/report_guide.md` (embedded, `{{repo_url}}` filled from `buildinfo.RepoURL`), resource
  `homelander://guide/report`, tool `report_guide`; the page guide and the server instructions point to it.

**Spec:** `docs/superpowers/specs/2026-12-03-reports-design.md` — §2 anti-goals, §6, §10, §11 step 5, §12.

## Global Constraints

- MCP stays admin-only; the library refuses non-admins too (defence in depth).
- No names or phones in any tool output (the models guarantee it; tested again through MCP with a JSON scan).
- Nothing new on the public site; the guide forbids per-flat data on site pages.
- No migration. No new HTTP endpoints.

## Builder calls (for the PR description)

1. **Audit.** `report_data` writes a new action **`report.read`** ("Report data read by an AI agent", details
   `{kind, level, format: "json"}`) at **every** level: a model reading the data out is worth a line even at the open
   level, and `report.exported` is labelled "Closed report downloaded" in the panel, so reusing it for open reads
   would mislabel them. `report_file` writes `report.exported` for the closed level only, exactly like downloads in
   the panel. Both carry `via: mcp` and the agent's name (`Actor.AuditDetails`).
2. **Which reports are listed:** as the panel — polls open or closed, published projects of any status, register
   only with Property on, coverage always; modules that are off list nothing.
3. **File content:** PNG → `image` content (every client shows it to the model); PDF → embedded resource with a
   base64 `blob` (`application/pdf`); SVG and CSV → embedded text resources (`image/svg+xml`, `text/csv`, CSV without
   the BOM the download has). Every result starts with a text line naming the file, its size and that it already
   carries the Homelander footer.
4. **Language:** `lang` is optional; default the community's language (`SiteSettings.DefaultLocale`), as cards in
   chats — the guide says to use it unless the admin asks otherwise.
5. **Errors** say what to do: `report_busy` (try again in a minute), `module_off` (which module), a draft or
   cancelled poll has no report, `no_table` (which level has the CSV).

6. **Credit words:** "Powered by Homelander" in English in every language (a name; the site credit is also the same
   in both languages), linked to the repository where a link can be clicked, as text in a picture or on paper; on
   every page and every slide. Our own Ukrainian files keep "Працює на Homelander".
7. **Site pages:** the guide forbids per-flat data (grids, the per-flat table) on site pages at every level, not only
   the closed one: the design gives the public site no reports, and an open grid is for residents only. A site page
   may show the open level's headline numbers, donut, ranking and bars. The page guide got section 9 pointing here.
8. **Demo dates:** the demo seeded contribution and plan days in local time while the server checks them in UTC, so
   between local midnight and UTC midnight `homelander demo` (and `TestDemoSeeds`) failed with `day: future`; the
   seeder now uses UTC.

## Review Focus

- `TestMCPReportList` (kinds, levels, formats, module off), `TestMCPReportData` (each kind and level),
  `TestMCPReportDataNoPeople` (JSON scan for names and phones), `TestMCPReportFile` (PNG / PDF / SVG / CSV),
  `TestMCPReportBusy`, `TestMCPReportAudit`, `TestMCPReportAccess` (non-admin / non-MCP), `TestMCPReportGuide`.

---

## Tasks

### Task 1: ReportLibrary

**Files:** `internal/domain/report_library.go` (tested through the MCP tools), `poll_report.go`, `project_report.go`.

- [ ] `List`, `Build`, `Exported`; table predicates shared with the builders.

### Task 2: MCP tools and guide

**Files:** `internal/mcpserver/report_tools.go`, `report_guide.md`, `guide.md` (pointer), `server.go` (deps,
instructions, errors), `report_tools_test.go`, `cmd/homelander/main.go` (wiring).

### Task 3: Docs, walkthrough, PR

- [ ] `docs/mcp.md` + `docs/uk/mcp.md`: the report tools and the guide; `docs/guide/reports.md` +
  `docs/uk/guide/reports.md`: "Custom reports with an AI model"; `docs/development.md` (Reports); README.
- [ ] Walkthrough on `./homelander demo --lang uk`: `report_list`, `report_data` (poll open / closed, project),
  `report_file` (PNG) through the go-sdk client; the guide text; a custom poster made by following only the guide,
  rendered with Playwright; images on `claude/pr-<n>-walkthrough`.
- [ ] PR, CI green, no merge.
