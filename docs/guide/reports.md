# Reports

A report shows how something is going in one picture: the turnout of a poll, which entrance voted
more, how each flat voted. Homelander draws it on the server, without a browser, in three forms:

- a **PDF** (A4, several pages) to keep, print or send;
- a **PNG card** (1280 × 1280) for a chat;
- a **CSV** of its per-premises table, for a spreadsheet.

Every report and card says "Powered by Homelander" at the bottom. Today there is the **poll
report**; reports for projects, the register and who is in the system come next.

![A poll report's card](/screenshots/en/report-poll-card.webp){.shot}

## Two levels {#levels}

Each report comes in two levels:

| Level | Who gets it | What it shows |
|---|---|---|
| **Open** | Residents (in the cabinet), and anything posted to chats | What residents may see anyway, by the module's own rules. |
| **Closed** | Admins | Everything about the premises. Still no names or phones. |

No report ever has a name or a phone number: a report is about premises, not people. The public
site gets no reports.

The closed level carries "Closed report: not for chats" in red at the top, so a printed copy is not
mistaken for one to share. Downloads of the closed level (PDF, PNG, CSV) go to the
**Audit log** as "Closed report downloaded"; the preview does not.

A report is in the language the page is shown in (your own language in Homelander otherwise, then
the community's), and times are in the server's time zone (`TZ`).

## The poll report {#poll}

Open a published poll in **Community → Polls** and choose the **Report** tab: the card's preview,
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
