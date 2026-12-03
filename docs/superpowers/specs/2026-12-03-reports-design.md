# Reports (#132)

- **Date:** 2026-12-03
- **Status:** Draft for the owner (builder check done)
- **Issue:** #132
- **Builds on:** polls (#114), projects (#107, v0.3.0), premises register with entrances and property
  (#110), the outbox with pins, the bot as a full channel, MCP (admin-only, OAuth).

## 1. Intent

A community that collects something (votes, money, documents, sign-ups) wants to **see how it is
going**, and wants everyone else to see it too. The owner's examples:

- Sections compete: which entrance or house has collected more, which has voted more. A picture of
  that in the chat moves people more than a line of numbers.
- Per flat: who has voted, who has contributed, whose ownership is confirmed. Organisers need it to
  know whom to remind.
- Visual: donuts, bars, the grid of flats painted by state. As a **PDF** to keep, print or send, and
  as an **image in the chat**.

The owner's split (2026-12-03):

1. **Basic reports out of the box**, so Homelander can say "reports are there": per flat, per
   section, overall.
2. **Custom, beautiful reports and presentations are made by an AI model through MCP.** MCP stays
   admin-only. It gets read access to the data behind the reports, and a guide that asks the model to
   credit "Powered by Homelander" on what it makes.

## 2. Goals, non-goals, anti-goals

### Goals

1. Four basic reports (§5): **poll**, **project collection**, **register (ownership)** and
   **coverage (who is in the system)**.
2. Each report in two **levels** (§6): **open** (for residents and chats) and **closed** (for admins
   and the team).
3. Each report as **PDF** (A4, several pages), **PNG card** (one picture for a chat) and **SVG**
   (shown on the page in the admin panel and cabinet), plus a **CSV** of its per-flat table.
4. **Post the card to chats** with one button, from the admin panel, the cabinet (team) and the bot.
5. **MCP read tools** that give an admin's model the same data as the reports, with a guide for
   custom reports (§10).
6. One **engine**: a module describes a report as data; one renderer draws every report the same way.

### Non-goals

- A report builder in the UI (choose columns, charts, filters). Custom reports are the model's job.
- Charts over time (history, trends). Reports show the state now. (A later version may add it.)
- Reports for penalties, Feed, chats. Only the four above in this design; the engine makes adding one
  later a module's job.
- Opening MCP to non-admins. Separate topic.
- Self-updating cards in chats. A card is a snapshot; posting again replaces it (§8).

### Anti-goals (a failure even if it works)

- A report that shows a resident **how a flat voted** in a secret poll, **how much a flat gave**, or
  **which flats gave** when the project has no open collection.
- **Names or phones** in any report, open or closed. A report is about premises, never people.
- Per-flat data on the **public site**.
- A report that runs the server out of memory on a 0.5 GB Railway service.
- A PDF and a chat card that look like two different products.

## 3. Constraints

- Most communities run on Railway with 0.5 GB of memory. No headless browser, no external service.
- Ukrainian and English everywhere.
- The repo is public: demo data only, no real addresses.
- Merging to main deploys to the test client with migrations: migrations additive only.
- Every step ships docs (EN + UK) and screenshots at 1280 and 375 px; every step PR walks each role's
  path on the demo with screenshots.

## 4. Approaches (owner chose A, 2026-12-03)

- **A. Draw on the server in pure Go (chosen).** One drawing → PDF, PNG and SVG through a pure-Go
  vector library (for example `github.com/tdewolff/canvas`, MIT) with an embedded font that has
  Cyrillic. Light, same look everywhere, the bot can make a report without a browser. Charts are
  drawn by our own code, so they are simpler than web chart libraries; fancy work goes to MCP.
- B. Headless Chromium on the server: any HTML/CSS, but +~300 MB image and 200–400 MB memory per
  render — a crash risk on 0.5 GB, plus keeping Chromium patched.
- C. Draw in the admin's browser: nothing new on the server, but no report without an open admin
  panel, the bot cannot make one, and the look depends on the browser.

## 5. The basic reports

"Sections" are **entrances** when the houses in scope have entrances, otherwise **houses**; a
community premise (no house) is its own section "Спільні приміщення" **(call)**. Rankings sort by
share, then by count.

### 5.1 Poll

| | Open | Closed |
|---|---|---|
| Question, state, dates, who votes | yes | yes |
| Turnout donut (voted of eligible) | yes | yes |
| Turnout by section, ranked (bars) | yes | yes |
| Results by option (bars; passed or not) | only when results are visible (`Poll.ResultsVisible()`) | always |
| Grid of flats: voted / not | only with **Open vote** (`Poll.OpenVote`) **and** visible results | always |
| Grid: how each flat voted (colour per option) | only with Open vote and visible results | always |
| Per-flat table (CSV, last PDF pages) | with Open vote and visible results: flat, voted, option | flat, voted, option, when, channel |

Per-flat information in the open level follows today's cabinet rule (`toCabinetPoll`: Open vote and
results visible): a running poll without live results shows no grid, so nobody is pressed by a
public list of who has not voted yet **(call)**.

Person-mode polls (`CountPerson`) have no flats: no grid and no per-flat table; sections count people
by their residency **(call)**. Turnout by entrance is new (today only `TurnoutByHouse`).

**Closed polls keep who could vote.** Today only the counts are frozen at closing (`Poll.Result`), and
who may vote is computed from today's residents, so after people move a closed poll's sections and
grid would not match its donut. From step 1 on, closing a poll also stores its eligible units (an
additive table); a report of a poll closed earlier uses today's residents and says so in a note
**(call)**.

### 5.2 Project collection

Only for a project with the collection on. With it off, the project report is the **progress
report** (§5.2.1).

The report is about the **whole project**, like the status message in chats since #143: collected
against the sum of the stages' targets (no target when no stage has one), "contributed" means a
confirmed contribution to any stage, and the grid and per-flat table use the project's totals. A
project with stages also gets **bars per stage** (collected of target, status) and the line "Зараз
збираємо на: <stage>" while a collection is open. Suggested and still-suggested amounts (closed level)
are the open stage's, as in the cabinet **(call)**.

| | Open | Closed |
|---|---|---|
| Title, status, progress (stages / %) | yes | yes |
| Collected of target donut; other sources; spent | yes | yes |
| Contributed: N of M premises | yes | yes |
| By section, ranked: share of premises that contributed, and sum collected | yes **(call: section sums are open, because the owner wants sections to compete on money)** | yes |
| Grid: contributed / not | only with **Open collection** (`ShowContributors`) | contributed / pending / not |
| Per-flat amounts | never | yes |
| Expenses | total; lines only with **Show expense lines** | total and lines |
| Suggested amount per flat and what is still suggested | never | yes |

**Small sections (open level).** So that a section's number never points at one flat:

- every open-level ranking (poll turnout, collection, coverage, ownership) folds a section with
  fewer than 3 premises in scope into "Інші";
- a collection section's **sum** is shown only when at least 3 of its premises contributed; with
  fewer, the section shows its share of premises and "—" for the sum **(call; see §13)**.

#### 5.2.1 Progress report (collection off)

Title, status, progress, stages with their states and closing dates, spent when expenses are on.
Same at both levels except expense lines (as above).

### 5.3 Register (ownership)

Needs the Property module; while it is off the register report is hidden (coverage still works). **Closed only for the grid** (owner's #110 decision: residents see counts).

| | Open | Closed |
|---|---|---|
| Premises by type; areas known / missing | counts | counts |
| Ownership: verified / pending / none, by section | counts and bars | counts and bars |
| Grid painted by ownership state | never | yes |
| Per-flat table: area, state, number of verified owners, shares sum | never | yes |

### 5.4 Coverage (who is in the system)

Premises with at least one registered resident (the existing `countedResidents` rule).

| | Open | Closed |
|---|---|---|
| Coverage donut; by section, ranked | yes | yes |
| Grid painted: has residents / not | never **(call)** | yes |
| Per-flat table: residents count, pending applications | never | yes |

## 6. Levels and who gets which

- **Open:** what residents may see by the module's own rules. No names, no phones, no per-flat
  amounts, no grids unless the module's switch allows (§5).
- **Closed:** everything about premises, still no names or phones.

| Report | Open level for | Closed level for |
|---|---|---|
| Poll | residents of the poll's scope (cabinet), chats | admins |
| Project | residents who see the project (cabinet), chats | admins; the project's team with **Money** or **Project** |
| Register | residents (cabinet **My home**), chats | admins |
| Coverage | residents, chats | admins |

Work-only members get the open level. The **public site** gets no reports **(call)**: it already shows
totals; a report's open level may contain a grid allowed for residents only.

Downloads of the closed level and every card posted are written to the audit log.

## 7. The engine

### 7.1 Report model

A module turns its state into a **report model** at a level; the renderer never reads module data.
Sketch (names left to the builder):

```
Report{ Kind, Title, Subtitle, Community, Generated, Level, Lang,
        KPIs[]   {Label, Value, Of?, Percent?},
        Donut?   {Parts[]{Label, Value, Tone}},
        Ranking? {Title, Rows[]{Section, Percent, Value?, Note?}},
        Bars?    {Title, Rows[]{Label, Value, Tone}},          // poll options, expenses by stage
        Grids[]  {House, Entrances[]{Name, Floors[]{Floor, Cells[]{Number, Tone}}}, Legend[]{Tone, Label, Count}},
        Table?   {Columns[], Rows[][]},                          // per-flat; also the CSV
        Notes[] }
```

Tones are semantic (done, partial, pending, none, option-1…option-N), not colours; the renderer maps
them to the palette (§7.3). Privacy is decided where the model is built, per level, in the module —
one function per report, tested field by field against §5.

### 7.2 Renderer

- One drawing per format from the model:
  - **PDF**: A4 portrait. Page 1: header, KPIs, donut, ranking. Then results/bars. Then one grid page
    per house (or per entrance when a house is large). Then the per-flat table, paginated.
  - **PNG card**: 1280 × 1280, page 1 only, plus a small grid when the scope has at most 120 premises
    **(call)**; otherwise the ranking. Sized for Telegram (well under its 10 MB photo limit).
  - **SVG**: the card's drawing, for the admin panel and cabinet previews.
- Grid drawing follows the admin floor grid (#119, #122): floors top-down, premises left to right per
  entrance; premises without a floor in a row "без поверху".
- Pure-Go vector library with PDF, PNG and SVG output and TrueType fonts. The builder picks it
  (`tdewolff/canvas` is the candidate) and checks memory: a 500-premise PDF must render within 64 MB
  of extra heap.
- At most **one render at a time** per server (a queue with a short wait, then "try again in a
  minute"), and a 20 s time limit **(call)**.
- No cache in the first version: renders are on demand **(call)**.

### 7.3 Look

- Font: one open-licence family with Cyrillic, embedded (Inter or Noto Sans, OFL), regular and bold
  only. The web uses the system font stack; the reports need a fixed font to look the same
  everywhere.
- Colours: the brand teal (`#0ca678`) for "done", the logo blue (`#228be6`) for accents, a neutral
  grey for "none", amber for "pending"; option colours from a colour-blind-safe set. Tones also differ
  in lightness so a grey-scale print still reads, and every grid has a legend with counts.
- Header: the logo (`favicon.svg`), community name, report title, date and time. Footer on every page
  and card: "Працює на Homelander" / "Powered by Homelander" with the repo address, and page numbers.
- Language: a report opened or downloaded by a person is in **their** language; a card posted to
  chats is in the **community's** language (`SiteSettings.DefaultLocale`) **(call)**.

## 8. Cards in chats

- **Post report to chats** sends the PNG card with a short caption (title + one line, e.g. "Явка 64%,
  попереду під'їзд 2") and **one button**: the deep link that opens the poll / project card in the bot
  (step 5 of #107), for register and coverage the cabinet's page through a login link.
- Chats: the poll's or project's labels (`LabelIDs`); for register and coverage the admin picks labels.
- Always the **open** level, whatever the poster may see.
- Posting the same report again **replaces** the previous card in those chats: the old message is
  edited to the new picture (`editMessageMedia`); if Telegram refuses (too old, deleted), a new one is
  sent **(call)**. Optional pin (core pins, origin `report:<kind>:<id>`).
- Who may post: admins for every report; for a project also the **Project** tick.
- The outbox needs: sending a photo with a caption **and** buttons, `editMessageMedia`, an image that
  is not an uploaded asset (the rendered PNG, kept until sent).

## 9. Where people find reports

- **Admin panel:** a **Report** tab on each poll and project page; register and coverage on
  **Community → Housing stock** (and Property when on). The tab shows the SVG preview, a level switch
  (Open / Closed), **PDF**, **PNG**, **CSV** and **Post to chats**.
- **Cabinet:** a **Report** button on a poll's and project's page (open level; closed for the team
  with Money or Project); register and coverage on **My home** as counts with a PDF of the open level.
- **Bot:** the poll and project cards get **📊 Report**: the bot sends the PDF of the person's level
  privately; the team (Project) and admins also get **Post report to chats**.
- **CSV:** the per-flat table of a report at the chosen level (UTF-8 with BOM, `;` and decimal comma
  for `uk`, as the other CSVs). The existing CSVs (poll ballots, contributions, expenses, premises)
  stay as they are.

## 10. MCP: custom reports by a model

MCP stays admin-only (`User.MCPEnabled()`).

- **`report_list`**: the reports the community has now (kind, id, title, state).
- **`report_data(kind, id, level)`**: the report model of §7.1 as JSON, including the per-flat table —
  the same privacy as the closed level: premises only, never names or phones. Audited.
- **`report_file(kind, id, level, format)`**: our own PDF / PNG / SVG, so a model can embed or start
  from it.
- **Report guide** (resource + `report_guide` tool), read before making a report:
  - design freely: slides, posters, one-pagers;
  - **always credit "Powered by Homelander"** with the repo link, visibly, on every report or
    presentation it makes (MCP cannot check files made outside Homelander, so the guide says it as a
    requirement; site pages already refuse a draft without the credit);
  - per-flat data never on public site pages: a site page may show what the open level shows;
  - the community's language unless the admin asks otherwise.

## 11. Steps

Each step in its own session, coordinated from here; each PR walks admin / team / resident paths on
the demo with screenshots, and ships docs EN + UK.

0. **Engine:** report model, renderer (PDF, PNG, SVG), font, palette, header and footer, grid; a
   command `homelander report demo` that renders sample reports to files; golden tests on the SVG.
1. **Poll report:** model at both levels, turnout by entrance, admin tab, cabinet button, CSV.
2. **Project report** (collection and progress), admin tab, cabinet button with team levels, CSV.
3. **Register and coverage reports**, Housing stock tab, cabinet My home.
4. **Cards in chats:** outbox photo with caption and button, `editMessageMedia`, posting from the
   admin panel, cabinet and bot; the bot's **📊 Report**.
5. **MCP:** `report_list`, `report_data`, `report_file`, report guide.

Then the presentation once (reports in "works today") and a release.

## 12. Testing and docs

- Domain: each report model per level, field by field against §5 and §6; the anti-goals as tests (no
  names, no phones, no per-flat amounts open, no grid without the switch, sections under 3 folded).
- Renderer: golden SVGs for each report on demo data; PDF page count and text present; PNG size;
  memory and time limits on a 500-premise house.
- HTTP: every report endpoint per role and level; the public site gets nothing.
- Layout check for the new tabs at 1280 and 375, UK and EN.
- Docs: a **Reports** guide page (EN + UK), the module pages, MCP page (report tools and guide),
  README.

## 13. Calls the designer made (owner may revisit)

1. Sections are entrances when there are entrances, else houses; community premises are their own
   section.
2. Open level shows section sums for project collections so sections compete on money, but a section
   with fewer than 3 premises in scope folds into "Інші", and a sum appears only when at least 3 of
   the section's premises contributed.
3. Coverage and register grids are closed only.
4. No reports on the public site.
5. Person-mode polls: no grid, no per-flat table.
6. A card is a snapshot; posting again replaces it in place; no self-updating card.
7. Card in the community's language; a download in the reader's.
8. The card shows a small grid only up to 120 premises.
9. One render at a time, 20 s limit, no cache.
10. Names never appear in reports, closed level included (the existing CSVs keep their "recorded by"
    columns).
11. Open-vote grids and per-flat rows only once results are visible, as the cabinet does today.
12. Closing a poll stores its eligible units; older closed polls use today's residents with a note.
13. The project report covers the whole project, with bars per stage; suggestions are the open
    stage's.
14. The register report is hidden while Property is off.

## 14. Left to the builder

- The vector library (pure Go; PDF, PNG, SVG; TrueType), the font file, exact layout and sizes.
- Table and column names, the report kinds' identifiers, endpoint paths.
- How the PNG is kept between render and send (outbox attachment).
- The caption text of each card.
