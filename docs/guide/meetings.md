# General meetings

The **General meetings** module runs a vote of co-owners counted by the area they own. You write the agenda once; the
system builds the voting sheet, knows who votes and with what weight, and freezes everything when the voting starts.
It is off by default; turn it on in **Modules and integrations → Modules**. It needs the [Property](property.md)
module: only confirmed ownership gives a vote.

::: info Being built
This version prepares a meeting and prints its sheets. Entering paper votes and counting them, voting with a signature
in the cabinet, reports and the minutes come in the next versions.
:::

The **General meetings** permission (`meetings.manage`, in **Community work**) lets a person do all of this. It is
[sensitive](people.md#sensitive): they see the owners' names and shares.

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
- **While people vote**: whether a vote may be changed, and who sees interim results and which premises voted. These
  take effect once votes can be entered.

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

## Through an agent {#mcp}

An agent with the `pages` scope can prepare a meeting with the [`meeting_*` tools](../mcp.md) and look at its sheet.
Starting, cancelling and deleting are proposals an administrator approves. Owners' names and filled-in sheets need the
`personal` scope.
