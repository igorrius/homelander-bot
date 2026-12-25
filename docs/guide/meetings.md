# General meetings

The **General meetings** module runs a vote of co-owners counted by the area they own. You write the agenda once; the
system builds the voting sheet, knows who votes and with what weight, and freezes everything when the voting starts.
It is off by default; turn it on in **Modules and integrations → Modules**. It needs the [Property](property.md)
module: only confirmed ownership gives a vote.

The **General meetings** permission (`meetings.manage`, in **Community work**) lets a person do all of this. It is
[sensitive](people.md#sensitive): they see the owners' names and shares, the totals and which premises voted. How each
person voted is seen only with **Votes of general meetings** (`meetings.votes`), which also lets a person enter votes.

## Prepare a meeting {#prepare}

**General meetings → New meeting** takes a title. You can copy an earlier meeting: its texts, questions and settings
come along, the dates and files don't.

- **Meeting**: the association's full name, the day, time and place, the days of the written survey, who runs it, and
  an introduction for the sheet.
- **Questions**: each has a title and a draft decision, the text people vote on. Bold text and lists are printed. You
  can attach files (PDF or photos); the sheet names them. A question's number is its place in the list.
  - **How votes are counted**: by area, or one owner, one vote.
  - **Accepted when votes in favour are more than**: 50% of *all* votes of the building, or up to 75% if the charter
    says so.
  - Turn off **Print on the sheet** for a question decided at the meeting itself. It keeps its number.
  - **Withdrawn from the vote** keeps the question on the sheet with a note and no answer.
- **Settings**: see below.

The card at the top lists what is left to do before the start: a missing date, premises without an area, a template's
mark such as `${name}` left in a text. Each line leads to the place where it is fixed.

## Settings of a voting {#settings}

- **Words of the answer**: For / Against, I support / I do not support, or your own. A third answer, such as Abstain,
  is optional and counts the same as "against", because a majority of all votes is needed.
- **Premises that vote**: the types and buildings whose total area is 100%.
- **Ownership record fields on the sheet**: for example the number of the ownership record, from
  [your own fields](property.md).
- **If an owner has several premises**: a sheet for each, or one for all of them.
- **While people vote**: whether a person may change their vote by signing a new sheet, and whether residents see the
  interim results and which premises voted. Once the voting is closed, every resident sees both.

- **Whom the bot writes to**: everyone who can vote in the cabinet, only those of them who have the labels you choose, or
  nobody. It never changes who votes or the area the majority is counted from.
- **Trial voting**: see below.

## Try it first: a trial voting {#trial}

A trial goes the whole way, from the bot's invitation to a checked signature and the count, without the building noticing.
Turn on **Trial voting** in the settings and choose [labels](chats.md), for example the one of the administrators' role.

- Only the people of these labels see the voting, get the bot's messages and vote. Chats with the labels get nothing.
- Everyone votes for an invented apartment, so confirmed ownership isn't needed. The register and real votings are not
  touched.
- The sheet, the bot's messages and every page say that it is a trial. The bot writes at once, also at night, and
  **Remind** works as often as you like.
- The signature is checked for real, so a tester needs their own key or Diia.

When all is well, create a new meeting as a copy of the trial: the copy is an ordinary draft, with the texts and questions
in place. Check **Whom the bot writes to** before you start it.

## The sheet {#sheet}

The **Sheet** tab shows the sheet as it will be printed, blank or with sample data. On paper people write the word of
their answer by hand and sign next to every question; a sheet with another word or a missing answer is invalid, and the
sheet says so above the table.

- **Open the PDF to print** gives the blank form: print a stack and leave it with the concierge.
- The **Voters** tab has a sheet for each owner with their name, premise, area, share and weight filled in. Every such
  download is written to the action log.

Until the voting starts every page is marked as a draft.

## Who votes {#voters}

The **Voters** tab lists the confirmed ownership records of the chosen premises. The weight is the area times the
share: half of a 62.4 m² apartment is 31.2 m². If the owner has a confirmed
[power of attorney](property.md), the representative is named too.

Premises without a confirmed owner still count towards the total area, and their owners can use the blank form.

## Start and cancel {#start}

**Start the voting** fixes the agenda, the settings and the list of owners, so that all sheets are the same. Later
changes in the ownership register no longer affect this voting. Before you confirm, the window says how many people the
bot will write to. A voting with a mistake can be cancelled with a reason
and copied into a new draft.

## Voting in the cabinet {#cabinet}

Owners with confirmed ownership, and representatives with a power of attorney in force, vote in **Meetings** of their
cabinet. The [Signatures](signatures.md) module must be on; without it people can only read the questions and vote on
paper. For each sheet a person:

1. Answers every question. The draft decisions and the attached files are right there.
2. Looks through the finished voting sheet, a PDF with their data and answers. Until it is signed, the answers can be
   changed.
3. Signs it with a qualified signature: a key file, right in the browser, or Diia.Signature or another service, by
   uploading the signed file.

The vote counts by itself as soon as the signature is checked. At a person's first signature someone with **Manage
documents for signature** confirms once that the certificate is theirs; they see the names, not the answers, unless they
also have `meetings.votes`.

Those who prefer paper download **Sheet to print**: it has their data, and the answers are written by hand. Such a sheet
goes to the board, which [enters it](#votes).

- A share votes once. If the board has entered a paper sheet, the cabinet says that the premise has voted, and the other
  way round.
- Where the settings let people change their vote, they answer and sign a new sheet; the earlier one is annulled only
  after that and stays in the history.
- A representative sees that the owner voted, but not how.
- If a signature is checked only after the voting was closed, the vote is not counted, and the person is told. It is
  counted if the voting is reopened. Closing warns about signatures still being checked.

### Invitations and reminders {#reminders}

Unless the [settings](#settings) narrow it, the bot writes to everyone who can vote in the cabinet: an invitation when
the survey begins and, if the survey lasts at least a week, a reminder two days before its last day to those who have
not voted. It writes between 9:00 and 20:00.
**Results → Remind** sends a reminder at once, at most once a day.

## Enter votes {#votes}

Once the voting started, **Votes → Enter a vote** takes the signed sheets one by one. **Save and enter the next** keeps
the date for the rest of the pile.

1. Choose **Paper sheet**, or **At the meeting itself** for people who voted there. The questions decided at the meeting
   are asked only in the second case.
2. Type the number of the premise or a part of the name and choose the owner. If the owner is not in the list, choose
   **The owner is not in the list**, type their name and share, and write down which document you checked.
3. Enter the date on the sheet and an answer to every question. A date outside the survey is refused.
4. Add a scan, now or later. The **Without a scan** filter shows the sheets that still need one.

A sheet with a missing answer, other words or no signature is not a vote. Tick **The sheet is invalid** and choose why:
it is kept but not counted, and the owner may give a new one.

Votes from the cabinet appear in the same list as **Signed in the cabinet**: open one to download the sheet with
signature stamps, or the sheet with its signature file.

One share votes on a question once, in the cabinet, on paper or at the meeting, and the shares of a premise never add up to more
than the whole. Where the settings let people change their vote, a new sheet annuls the earlier one. A vote entered by
mistake is annulled with a reason and entered again. Nothing is deleted: annulled votes stay in the list.

## The surveyor's signature {#countersign}

Besides the co-owner's signature, every sheet needs the signature of whoever runs the survey. Paper sheets are signed by
hand, and those signed in the cabinet are signed all together:

1. Open **Votes**. The card at the top shows how many electronic sheets are signed and how many still wait.
2. Press **Sign**, choose your [key file](signatures.md#key-file) and enter its password. The key never leaves your device.
3. The system signs the sheets one after another. Keep the window open. You can stop and go on later.

- It needs the **Votes of general meetings** permission (`meetings.votes`), as a sheet shows how a person voted.
- The first time you sign, someone who may manage documents for signature confirms once, after the first sheet, that the
  certificate is yours. The rest are signed after that.
- If the meeting's settings name one person and the key belongs to another, the system warns you but lets you sign.
- You can sign while people vote and after the voting is closed. This signature does not change the results; before
  closing, the system tells you how many sheets are still without it.
- The stamped copy of a sheet shows both signatures, and its bundle has both files.

## Results and turnout {#results}

**Results** shows for each question how much is for and against, where the majority begins and how much is missing.
Percentages are cut, not rounded, so 49.99% never looks like a half.

- **By area**: 100% is the area of all premises that vote, not only of those who took part.
- **One owner, one vote**: 100% is all co-owners. If the register doesn't have them all, enter their number. When an
  owner of several premises answered differently, the sheet with the latest date counts.
- **One owner, one vote, for a question not printed on the sheet**: decided by those who voted on it at the meeting, as
  when the chair is elected. If your charter says otherwise, count such a question separately.

**Turnout** lists which premises voted, in full or only a part of their area, without saying how.

## Reports {#reports}

![The Report tab of a general meeting](/screenshots/en/admin-meeting-report-light.webp){.shot .light-only}
![The Report tab of a general meeting](/screenshots/en/admin-meeting-report-dark.webp){.shot .dark-only}

The **Report** tab draws a report in the style of the other [reports](reports.md): a picture for a chat, a PDF to print, a
CSV for spreadsheets.

- **General**: turnout by area, the percentage for each decision and how many m² are missing, the sections compared.
- **Section**: the turnout of one entrance (or of a house without entrances), how many premises voted in full, in part and
  not yet, its place among the others and what the last day added.
- **Public**: turnout and decisions alone, for people outside the community.

No report shows how anyone voted. Which premises took part is in the PDF and the CSV, but never on the open level's
picture, since that one goes to chats. While the settings keep the turnout or the interim results from residents, the open
report leaves them out too until the voting closes; the closed level always has them, and its downloads are written to the
action log. A trial voting has no sections.

Residents download the general report as a PDF from the meeting's page in the cabinet, when they can see the turnout.

## Send reports to chats {#sends}

![The Sending tab: which reports go where and when](/screenshots/en/admin-meeting-sends-light.webp){.shot .light-only}
![The Sending tab: which reports go where and when](/screenshots/en/admin-meeting-sends-dark.webp){.shot .dark-only}

On the **Sending** tab you say which report goes where and when. The rules can be prepared in the draft and changed while
people vote: they don't touch the voting itself. For example, the general report every day at 10:00 to the common chat, and
each section's report at 20:00 to its own chat.

- **Every day at**: by the server's clock, every day of the survey. An empty field means no daily report.
- **Labels**: chats and people with these [labels](chats.md) get the report. For sections you choose labels one by one, and
  each gets its own report only.
- **Send the final results**: once, after the voting closes, between 9:00 and 20:00. Reopen and close the voting again, and
  they are sent again.
- **See the message** shows the picture, the text and who gets it. **Send now** doesn't wait for the schedule and doesn't
  change it.

A new time that has already passed today starts tomorrow. If the server was down at that time, the report goes out up to
three hours late; later than that it is skipped. In a trial voting every report goes in private to those who try it out, and
nothing goes to chats.

## Close the voting {#close}

**Close the voting** makes the results final: each question is then accepted or not accepted, and votes can't be entered
or annulled. If a sheet was forgotten, **Reopen the voting** brings entering back. Both are written to the action log.

## The minutes {#protocol}

![The Minutes tab of a general meeting](/screenshots/en/admin-meeting-protocol-light.webp){.shot .light-only}
![The Minutes tab of a general meeting](/screenshots/en/admin-meeting-protocol-dark.webp){.shot .dark-only}

The **Minutes** tab builds the minutes from what the system already knows: the dates, the agenda, the draft decisions, how
many voted for and against at the meeting and in the survey, and what was accepted. You add the number and date, the chair,
the secretary and, if you want, **How the meeting went**. An empty field becomes a line to write on.

- **Minutes** opens the PDF. While the voting runs it has interim results and is marked as a draft. It does not name the
  co-owners.
- **Who voted how** opens the attachment: the premise, area, name, way of voting and answers. It needs `meetings.votes`, and
  every opening is recorded in the action log.
- **Send for signature** appears once the voting is closed: the minutes become a [document for signature](signatures.md)
  for the people you choose. It also needs the permission to manage documents for signature. A sent document never
  changes; if you correct something, send the minutes again and cancel the old document.

Check with a lawyer that this form suits your charter.

## Through an agent {#mcp}

An agent with the `pages` scope can prepare a meeting with the [`meeting_*` tools](../mcp.md) and look at its sheet.
Starting, closing, cancelling and deleting are proposals an administrator approves. The totals and the turnout can be read
with the `read` scope, and `meeting_remind` (`pages`) reminds those who have not voted. Reports come from `report_data` and `report_file`, kind
`meeting`; changing the rules that send them and sending one now are proposals. Owners' names, filled-in sheets, how people voted and entering sheets, for example from their
scans, need the `personal` scope. An agent reads and fills in the minutes with `meeting_protocol_get` and
`meeting_protocol_save`; the list of who voted how (`meeting_vote_list`) needs `personal` too. An agent can't sign anything: that
takes a person's key.
