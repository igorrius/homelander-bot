# Reports

A report shows how something is going in one picture: the turnout of a poll, which entrance voted
more, how each flat voted. Homelander draws it on the server, without a browser, in three forms:

- a **PDF** (A4, several pages) to keep, print or send;
- a **PNG card** (1280 × 1280) for a chat;
- a **CSV** of its per-premises table, for a spreadsheet.

Every report and card says "Powered by Homelander" at the bottom. There are five: the
[**poll report**](#poll), the [**project report**](#project), the [**questionnaire report**](#questionnaire),
the [**register of ownership**](#register) and [**who is in Homelander**](#coverage).

![A poll report's card](/screenshots/en/report-poll-card.webp){.shot}

## Two levels {#levels}

Each report comes in two levels:

| Level | Who gets it | What it shows |
|---|---|---|
| **Open** | Residents (in the cabinet), and anything posted to chats | What residents may see anyway, by the module's own rules. |
| **Closed** | Admins; for a project also its team with **Money** or **Project** | Everything about the premises. Still no names or phones. |

The register and coverage reports are about the whole community: their open level is counts only (the
ring and the sections), and their closed level, for admins, adds the grid and the per-premises table.

No report ever has a name or a phone number: a report is about premises, not people. The public
site gets no reports.

The closed level carries "Closed report: not for chats" in red at the top, so a printed copy is not
mistaken for one to share. Downloads of the closed level (PDF, PNG, CSV) go to the
**Audit log** as "Closed report downloaded"; the preview does not.

A report is in the language the page is shown in (your own language in Homelander otherwise, then
the community's), and times are in the server's time zone (`TZ`).

## The poll report {#poll}

Open a published poll in **Communication → Polls** and choose the **Report** tab: the card's preview,
**Open** / **Closed**, and **PDF**, **PNG**, **CSV**. A cancelled poll has no report.

![The Report tab of a poll](/screenshots/en/admin-poll-report-light.webp){.shot .light-only}
![The Report tab of a poll](/screenshots/en/admin-poll-report-dark.webp){.shot .dark-only}

| In the report | Open level | Closed level |
|---|---|---|
| Question, state, dates, who votes, how votes count | yes | yes |
| Turnout: voted of those who could, as a ring | yes | yes |
| Turnout by section, ranked (entrances, else houses; community premises on their own) | yes | yes |
| Results by answer, passed or not | once residents see results | always |
| Grid of flats: who voted and how (a colour per answer) | with **Open vote**, once residents see results | always |
| Per-premises table (the PDF's last pages, the CSV): premises, voted, answer | with **Open vote**, once residents see results | always, plus when and how (Telegram or cabinet) |

The PNG card shows the grid of flats whenever the level has one of at most 120 premises that fits readably,
one block per house, with the results under it while they fit; otherwise it shows the turnout by section.
The PDF always has everything of its level.

So a secret poll's open report never shows how a flat voted, and a running poll without live results
shows only the turnout: nobody is pressed by a public list of who has not voted yet.

- **Sections.** Premises with an entrance count in their entrance ("House 2, entrance 3"), the
  others in their house; community premises are their own section. At the open level an entrance or
  house where fewer than three could vote is not shown on its own: such sections are added up as
  **Other**, and left out when even together they are fewer than three, so no number points at one
  flat.
- **1 person = 1 vote.** There are no flats to paint: no grid and no per-premises table. A person
  counts in the section of their first premises in the poll.
- **Several answers.** The grid shows who voted, and the table lists every answer.
- **Who could vote is kept.** When a poll closes Homelander keeps who could vote in it, so the
  report of a finished poll still matches its numbers after people move. Polls closed before
  Homelander had reports use today's residents, and their report says so.

### In the cabinet

A resident who could vote in the poll gets **Report (PDF)** on the poll's page: the open level, in
the language they read the page in. Residents of other houses see the poll but no button.

If the server is busy drawing another report, the page says so: try again in a minute.

## The project report {#project}

A project's report is about the **whole project**, with the same numbers as its
[status message in the chats](/guide/projects#status-message): collected against the sum of the
stages' targets, how many premises contributed, what is being collected now.

Open a published project in **Community affairs → Projects** and choose the **Report** tab: the card's
preview, **Open** / **Closed**, and **PDF**, **PNG**, **CSV**. A draft has no report.

![The Report tab of a project](/screenshots/en/admin-project-report-light.webp){.shot .light-only}
![The Report tab of a project](/screenshots/en/admin-project-report-dark.webp){.shot .dark-only}

![A project report's card](/screenshots/en/report-project-card.webp){.shot}

### With the collection {#project-collection}

| In the report | Open level | Closed level |
|---|---|---|
| Title, who it is for, status, progress (stages done or the team's percentage) | yes | yes |
| Collected of the stages' targets, as a ring: from premises, other sources (one total, never their names), still to collect | yes | yes |
| Premises contributed of those that count | yes | yes |
| "Collecting now for" the stage whose collection is open, with its target | yes | yes |
| By section, ranked: the share of premises that contributed and their sum | yes, with the rules below | yes |
| Bars per stage: collected of the stage's target, its status | yes | yes |
| Grid of premises: contributed / not | only with the [open collection](/guide/projects#open-collection) (**Show which premises contributed**), and only premises residents may see listed | contributed / awaiting confirmation / not |
| Per-premises table (the PDF's last pages, the CSV) | with the open collection: premises, contributed yes / — | premises, given, awaiting confirmation; while a collection suggests amounts, its suggested and still suggested amount |
| Money awaiting confirmation | no | yes |
| Spent | the total; the lines with [**Show expense lines to residents**](/guide/projects#expenses) | the total and the lines |

No amount per premises ever reaches the open level. Sections follow the same rules as the poll's,
and the sums are guarded so they cannot point at one flat:

- an entrance or house with fewer than three premises in the project is added up as **Other** (left
  out when even together they are fewer than three);
- a section's sum shows only when at least three of its premises contributed; otherwise it reads
  "—";
- the total is shown, so the hidden sums together are the total less the shown ones. When that
  would be the money of one or two premises (say a parking space that is no longer in the
  project's scope), one more sum is hidden: the section with the fewest contributors.

Premises that gave money but no longer count for the project (the scope changed) are in the total,
not in a section; the closed table lists them last, marked.

"Collected" percentages in reports are rounded (68.8% is 69%), as everywhere in reports; the chat
status message rounds down (68%). The amounts are the same.

### Without the collection: the progress report {#project-progress}

A project whose collection is off gets the **progress report**. On the left, a ring of how far the
work is: stages done / in progress / not started (cancelled ones left out), or, for a project without
stages, the team's percentage with "Done" and "Left". On the right, a bar per stage with its state and
the day it was done, and **About the project**: the status, the plan (from – to), when it was
finished, what was spent when the project keeps expenses, and the day of the latest update (its text
is not in the report: it may name people) — whichever of these the project has. The expense lines
come at the closed level or with **Show expense lines to residents**. It has no per-premises table,
so no CSV.

![A progress report's card](/screenshots/en/report-project-progress-card.webp){.shot}

The PNG card shows four headline numbers; the PDF has them all (the closed level adds the money
awaiting confirmation).

### In the cabinet {#project-cabinet}

Everyone who sees a published project gets a **Report** button on its page:

- residents and team members with only **Work**: **Report (PDF)**, the open level;
- the project's team with **Money** or **Project**: **Report** opens the preview with **Open** /
  **Closed**, **PDF** and **CSV**. Their closed downloads go to the audit log too.

In the cabinet an admin outside the team is a resident, so they get the open PDF there; the closed
level is on the admin panel's **Report** tab.

![The team's report in the cabinet](/screenshots/en/cabinet-project-report-light.webp){.shot .light-only}
![The team's report in the cabinet](/screenshots/en/cabinet-project-report-dark.webp){.shot .dark-only}

## The questionnaire report {#questionnaire}

A questionnaire's report shows who answered and, when it may, what they chose. Open an open or closed
questionnaire in **Communication → Questionnaires** and choose the **Report** tab: the card's preview,
**Open** / **Closed**, and **PDF**, **PNG**, **CSV**. A draft or a cancelled questionnaire has no report.

| In the report | Open level | Closed level |
|---|---|---|
| Title, state with its end, what one answer stands for | yes | yes |
| Answered of the audience (premises or people) | yes | yes |
| Ring: answered / not answered | yes | adds drafts not sent yet |
| By section, ranked: the share that answered | yes, with the poll's rules (fewer than three folded into **Other**) | yes, every section |
| Bars per choice and yes/no question, against those who were shown it | only once it closed with **Show the summary to residents** on | yes |
| Grid of premises: answered / draft / not | no | for a questionnaire answered per premises |
| Per-premises table (the PDF's last pages, the CSV): state, when, channel | no | for a questionnaire answered per premises |

A report never has text answers, phones, e-mails, photos or names, at either level: they are on the
questionnaire's [**Answers**](/guide/questionnaires#answers) tab and in its downloads.
**Post to chats** sends the open-level card to the questionnaire's **Announce in** labels.

## The community reports {#community}

Two reports are about the whole community rather than one poll or project: the **register of
ownership** and **who is in Homelander**. Admins find them on **Housing → Housing stock → Reports**
(a tab per report), and the register also on **Property → Report**. Each has the card's preview,
**Open** / **Closed**, and **PDF**, **PNG**, **CSV** (the CSV only at the closed level: the open level
has no per-premises table).

![The housing stock's Reports](/screenshots/en/admin-stock-reports-light.webp){.shot .light-only}
![The housing stock's Reports](/screenshots/en/admin-stock-reports-dark.webp){.shot .dark-only}

Both cover every premise of the houses that are not archived, and the community premises. Sections
follow the poll's rules: entrances when a house has them, else the house, community premises on their
own; at the open level a section with fewer than three premises is added up as **Other** (left out
when even together they are fewer than three).

### The register of ownership {#register}

Only while the [Property](/guide/property) module is on: with it off the report, its tab and its line
in the cabinet are gone (the coverage report stays).

| In the report | Open level | Closed level |
|---|---|---|
| Premises, ownership verified of all, awaiting verification, area known | yes | yes |
| Ownership as a ring: verified / awaiting verification / no records | yes | yes |
| Verified by section, ranked, with how many await verification | yes | yes |
| Premises by type (bars); areas: total, living, known for, missing | yes | yes |
| Grid of premises painted by ownership | never | yes |
| Per-premises table: area, ownership, verified owners, their shares' sum | never | yes |

"Verified" means every current ownership record of the premise is verified (as **Colour → Ownership**
on the floor grid). **Verified owners** is how many owners hold a verified share today, and **Shares**
their sum ("1/1" when the whole premise is accounted for, "1/2" when half is). Who the owners are is
never in a report, closed level included: it stays on the Property pages. As decided for the register
(#110), residents see the counts only.

![A register report's card](/screenshots/en/report-register-card.webp){.shot}

### Who is in Homelander {#coverage}

How many apartments have at least one registered resident. A resident counts as house statistics count
them: active, awaiting activation, or with an application waiting for approval. Parking places,
storage rooms and the like have their own lines (**Other premises with residents**: "Parking places:
3 of 40"); a community without apartments counts every premise.

| In the report | Open level | Closed level |
|---|---|---|
| Apartments with residents of all, residents registered | yes | yes |
| Coverage as a ring, by section ranked | yes | yes |
| Other premises with residents, by type | types of at least three premises | all |
| Applications waiting | no | yes |
| Grid of apartments: has residents / only an application waiting / nobody | never | yes |
| Per-apartment table: residents, applications waiting | never | yes |

No names or phones: the table counts people, it does not list them.

![A coverage report's card](/screenshots/en/report-coverage-card.webp){.shot}

### In the cabinet {#community-cabinet}

At the bottom of **My home** every resident sees **Our community in numbers**: apartments with
residents, with **Report (PDF)** — the open level, in the language they read the page in. Which flat
is which is never shown there. The ownership register's report is not in the cabinet: admins see it
in the admin panel.

![Our community in numbers](/screenshots/en/cabinet-community-numbers-light.webp){.shot .phone .light-only}
![Our community in numbers](/screenshots/en/cabinet-community-numbers-dark.webp){.shot .phone .dark-only}

Closed downloads of both reports go to the audit log as "Closed report downloaded" on **premises**.

## Cards in chats {#cards}

A report's PNG card can go to the community's chats, so everyone sees how it is going. **Post to chats**
is next to the downloads on every report panel: the poll's, the project's and the questionnaire's **Report** tab, and
**Housing stock → Reports** (and **Property → Report**).

![Post to chats](/screenshots/en/admin-report-post-light.webp){.shot .light-only}
![Post to chats](/screenshots/en/admin-report-post-dark.webp){.shot .dark-only}

- **Always the open level**, whatever the person posting may see, and in the **community's language**
  (the site's language), not the poster's.
- **Where it goes.** A poll's card goes to the chats and topics of the poll's labels, a project's to
  its **Announce to** labels, a questionnaire's to its **Announce in** labels. For the register and coverage reports the dialog asks for the labels.
  A label reaches chats and topics where **Bot writes here** is on, and the people who carry it,
  privately in the bot, like a Feed post: a label on your admins sends the card to every admin, no
  group needed. The dialog lists the chats and counts the people (without names) before you press
  **Post**.
- **The card** is the picture with a short caption — the title and one line of numbers — and one
  button:

  | Report | The caption's line (for example) | The button |
  |---|---|---|
  | Poll | Turnout 64% (32 of 50) · Entrance 2 leads | **Open the poll**: the poll in the bot (`/start poll_<id>`) |
  | Project | Collected: 45% of the target · Entrance 1 leads | **Open the project**: the project's card in the bot (`/start project_<id>`) |
  | Register | Ownership verified: 10 of 40 (25%) | **My home in the cabinet**: the bot sends a one-time login link to **My home** |
  | Who is in Homelander | Apartments with residents: 32 of 50 (64%) | the same |

  "… leads" appears only when one section is clearly ahead, never for **Other**.
- **Posting again replaces the card.** Homelander remembers each card it posted, per report and chat:
  the next posting edits that message in place — a new picture, caption and button — instead of adding
  a second one. When Telegram refuses the edit (the card was deleted, or Telegram no longer lets the
  bot edit it), a new card is posted and remembered instead. A chat the labels no longer reach keeps
  its old card. A person gets each posting as a new message, since an edit far up their chat with
  the bot would go unseen.
- **Pin the card** pins it silently, without a notification, in chats and topics; a person's copy is
  never pinned. A card pinned earlier stays pinned when you post again without the switch.
- **Who may post:** admins every report; a project's card also its team members with **Project** —
  in the cabinet, from the team's **Report** dialog — including after the project is Done or
  Cancelled (its final report). A draft has nothing to post.

The dialog says in words when there is nothing to do: no labels set, labels without an accepted chat,
or the server busy drawing another report (try again in a minute). Every posting goes to the
**Audit log** as "Report card posted to chats" with the report, the number of chats and whether the
card was pinned.

A card is a snapshot: it does not change by itself as the numbers move. Post it again when you want
the chats to see the new numbers.

## Reports in the bot {#bot}

The poll's and the project's cards in the bot (the ballot, the poll's card that `/start poll_<id>`
sends to someone who cannot vote in it now, and the project's card) have **📊 Report**: the bot draws
the report and sends it privately as a PDF, at the person's level:

| Who | Poll | Project |
|---|---|---|
| Residents who could vote in it / who see the project | open | open |
| A project's team with **Money** or **Project** | — | closed |
| Admins | closed | closed |

A closed PDF says "Closed report: not for chats" on its caption, and goes to the audit log like a
closed download from the admin panel. While the server draws another report the bot says so: try
again in a minute.

Admins (for a poll with labels), and a project's team with **Project** (for a project with labels),
also get **📣 Post report to chats**. The bot asks first in a new message — the chats it will reach and
how many people, whether the card replaces one already there — with **📣 Post**, **📌 Post and pin** and **Cancel**,
and says how it went: "📣 The report card is sent to 2 places."

## Custom reports with an AI model {#ai}

The basic reports are the same for every community. For anything more — slides for the general
meeting, a poster for the notice board, a one-pager comparing the entrances, a dashboard — ask an AI
model connected through [MCP](../mcp.md) (Claude, ChatGPT). MCP is for admins only.

The model reads the same reports the panel draws:

- `report_list` — what there is now: the open and closed polls, the published projects, the register
  (while Property is on) and who is in Homelander, with the files each level has;
- `report_data` — one report as data at the **open** or **closed** level: the headline numbers, the
  sections ranked, the results, the grid of flats and the per-flat table as each level allows. Never
  a name or a phone;
- `report_file` — our own PDF, PNG card, SVG or CSV, to use as it is or to start from.

Before it makes anything, the model reads the **report guide** (`report_guide`). It says:

- put a visible **"Powered by Homelander"** credit with a link to the repository on every page and
  slide it makes — a requirement, not a suggestion;
- choose the level by who will see the result: the open level for residents, chats and the notice
  board, the closed level only when you say it is for admins or the team;
- never put per-flat data (the grid, the per-flat table) on the public site, at any level;
- write in the community's language unless you ask for another.

For example: *"Make a one-page poster about the battery project for the notice board, with the
entrances ranked."* The model finds the project in `report_list`, takes its open level from
`report_data` (the notice board is for everyone), and gives you an HTML page to print, with "Powered
by Homelander" in the footer.

Every `report_data` call is in the **Audit log** as "Report data read by an AI agent", and every
closed-level file as "Closed report downloaded", both marked "via MCP" with the agent's name. The
model cannot post to chats or publish anything: you decide where its work goes.
