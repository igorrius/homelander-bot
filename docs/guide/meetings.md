# General meetings

The **General meetings** module runs a vote of co-owners counted by the area they own. You write the agenda once; the
system builds the voting sheet, knows who votes and with what weight, and freezes everything when the voting starts.
It is off by default; turn it on in **Modules and integrations → Modules**. It needs the [Property](property.md)
module: only confirmed ownership gives a vote.

::: info Being built
This version prepares a meeting, prints its sheets and counts the votes given on paper and at the meeting. Voting with a
signature in the cabinet, reports in chats and the minutes come in the next versions.
:::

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
- **While people vote**: whether a person may change their vote by signing a new sheet, and who will see interim results
  and which premises voted. Residents see them once voting in the cabinet arrives; until then only the admin panel does.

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
changes in the ownership register no longer affect this voting. A voting with a mistake can be cancelled with a reason
and copied into a new draft.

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

One share votes on a question once, whether on paper or at the meeting, and the shares of a premise never add up to more
than the whole. Where the settings let people change their vote, a new sheet annuls the earlier one. A vote entered by
mistake is annulled with a reason and entered again. Nothing is deleted: annulled votes stay in the list.

## Results and turnout {#results}

**Results** shows for each question how much is for and against, where the majority begins and how much is missing.
Percentages are cut, not rounded, so 49.99% never looks like a half.

- **By area**: 100% is the area of all premises that vote, not only of those who took part.
- **One owner, one vote**: 100% is all co-owners. If the register doesn't have them all, enter their number. When an
  owner of several premises answered differently, the sheet with the latest date counts.
- **One owner, one vote, for a question not printed on the sheet**: decided by those who voted on it at the meeting, as
  when the chair is elected. If your charter says otherwise, count such a question separately.

**Turnout** lists which premises voted, in full or only a part of their area, without saying how.

## Close the voting {#close}

**Close the voting** makes the results final: each question is then accepted or not accepted, and votes can't be entered
or annulled. If a sheet was forgotten, **Reopen the voting** brings entering back. Both are written to the action log.

## Through an agent {#mcp}

An agent with the `pages` scope can prepare a meeting with the [`meeting_*` tools](../mcp.md) and look at its sheet.
Starting, closing, cancelling and deleting are proposals an administrator approves. The totals and the turnout can be read
with the `read` scope. Owners' names, filled-in sheets, how people voted and entering sheets, for example from their
scans, need the `personal` scope.
