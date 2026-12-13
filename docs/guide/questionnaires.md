# Advanced polls {#questionnaires}

An **advanced poll** is the second kind of poll in the [**Polls**](polls.md) module. It collects
structured answers from your community: a damage survey after a storm or an accident, meter readings,
a parking census, a needs survey before a renovation. Unlike a [simple poll](polls.md), it has many
questions of different kinds, spread over pages, and some questions or pages appear only after a
certain answer. Only registered residents answer. It works while the **Polls** module is on.

Residents never have to tell the two kinds apart: the cabinet, the bot and their messages call both a
**poll**, and both are in the same list. Only you choose the kind, when you create one.

## Building a form

**Communication → Polls → New poll → Advanced**. Give it a **Title** and an optional
**Introduction** (why you ask and what happens with the answers), then build the form on the
**Questions & pages** tab:

- **Pages.** Respondents see one page at a time with **Back** and **Next**. Each page has an
  optional title and description. **Add page** adds one at the end; the arrows move it.
- **Questions.** **Add question** offers these types:

| Type | What the respondent does |
|---|---|
| **Yes / No** | Picks Yes or No. |
| **One choice**, **Drop-down list** | Picks one of your options. |
| **Several choices** | Ticks options, with optional **At least** / **At most**. |
| **Short answer**, **Paragraph** | Types a line or a longer text. |
| **Number** | Types a number within an optional minimum and maximum, with a unit (m², pcs). |
| **Scale** | Picks a whole number, 1 to 5 by default (up to 10), with labels at both ends. |
| **Date**, **Phone**, **E-mail** | Typed and checked; phones are stored in one format. A phone question starts filled with the person's own phone from their account, which they can change. |
| **Photos and files** | Attaches photos or PDF files (up to 10). |
| **Premise** | Nothing: it shows the premise the answer is about — number, entrance, floor — from the [housing stock](stock.md), so you never ask for them. |
| **Consent checkbox** | Ticks a box, for example "I agree to an inspection". |
| **Text block** | Nothing: a heading or an explanation between questions. |

  Choice questions can add **"Other" with a text**. **Required** questions must be answered before
  **Next**.
- **Conditions.** **Show this question only if…** (and, from the second page on, **Show this page
  only if…**) shows it only when an earlier answer *is*, *is not*, *is one of*, *is answered* or *is
  empty*. For example, a page "Damaged windows" shown only when "Are the windows damaged?" is Yes.
  Hidden questions are never required, and their answers are not kept.

The **Preview** tab shows the form exactly as residents see it, with conditions working; nothing
you type there is saved. **Save draft** keeps the poll to finish later; a draft can be
incomplete. **Publish** checks the form (every question has a title, choice questions have options)
and opens it.

## Who fills it in

On the **Who and when** tab:

| Choice | What one response stands for |
|---|---|
| **One response per premise** | Each premise in scope answers once. Any resident of the premise fills it in; a co-resident sees the same response and can complete or change it. |
| **Every resident** | Each resident in scope answers for themselves. |
| **People with labels** | Each person who carries one of the chosen [labels](chats.md#labels) answers for themselves. |

The scope works as in polls: **Houses** and **Entrances** (either one, but a house with some of its entrances chosen counts only through them; none: everyone),
**Residency statuses** (none ticked: every status; a checked power of attorney counts as the owner's
status) and, per premise, the **Premise types**. **Should answer now** says how many premises or
people that is.

**Show the summary to residents after closing** lets those who were to answer see, once it closes,
counts and percentages per option and the averages of numbers; texts, phones, photos and single
responses stay with admins.

**Answers can be changed until closing** lets a sent response be edited; off, a sent response is
final. **Closes at** is optional: without it the poll stays open until you close it.

## While it runs

**Link** next to the state of an open advanced poll (and on its row in the list) copies its bot or cabinet link to share.

Residents answer in their cabinet, under **Polls** ([how it looks to them](../residents.md#questionnaires)).

An open advanced poll shows how many should answer, how many answered and how many started without
sending. You can still change texts — titles, hints, option texts, the introduction — but not the
questions, their order, options, limits or conditions: residents may already have answered them.
**Close now** stops answers; **Cancel poll** stops it with a reason. **Duplicate** makes a
new draft with the same form and settings, for example to run the same survey next year.

## Announcements and reminders {#announcements}

When you publish, the chats and people of the labels in **Announce in** get an announcement with a
**Answer** button, and the bot sends everyone else who is to answer a personal invitation with the
same button: a person who already got the announcement privately gets no second message. The button opens the bot, which answers with a one-time link that signs the person in and
opens the poll in their cabinet; in a group chat it never carries a sign-in link.

**Announcement only, no personal invitations** keeps it to the announcement in **Announce in**:
nobody gets a personal invitation or the automatic reminder (it needs at least one label to publish).
The poll still waits in the cabinets of those who are to answer, and **Remind** still works.

**Remind** sends a fresh invitation to everyone who hasn't answered: for **One response per
premise**, to the residents of premises without a sent response. Before sending, the dialog shows how many
people will get it, so nobody messages thousands of residents by accident. It works at most once in 12 hours.
When the poll closes in more than three days, a reminder also goes by itself a day before
the end. When it ends, the labels get how many responses were sent (and, if the summary is shown,
where to see it); a cancelled one, the reason.

Modules can react too: `bus:questionnaire.published`, `bus:questionnaire.response` and
`bus:questionnaire.closed` (see [building modules](../mcp.md#modules)); a response event names the premise or
person, never the answers.

## Answers {#answers}

The **Answers** tab of a published advanced poll has two views.

- **Summary**: for each question, how many answered of those it was shown to (a question hidden by a
  condition is not counted as unanswered), bars with counts and percentages for choices, the average,
  lowest and highest number, and the first five texts people wrote (**Show all** lists the rest). Phones
  and e-mails are only counted here: they are in the Responses table and the downloads.
- **Responses**: a row per premise or person, also those who haven't answered, with its state (sent,
  draft, no answer), a column per phone or e-mail question, who answered and when, 50 rows a page. Search by premise number (up to four digits
  finds that premise only, so 3 doesn't bring 13 or 130), name, phone or e-mail and text answers; filter by
  state, entrance or the answer to a choice question (pick the question alone to see everyone who answered
  it). A choice in the Summary is a link that opens the table filtered by it. A row opens the whole
  response with its photos. A response of someone who moved out stays, marked as no longer in the
  audience.

**XLSX** and **CSV** download a row per premise or person with building, premise, type, entrance,
floor, state and a column per question. **Photos (ZIP)** downloads the attached files, a folder per
premise. Downloads have phones and texts in them and are recorded in the audit log.

The **Report** tab draws the poll as a picture, PDF or CSV and posts its card to chats: see
[The questionnaire report](/guide/reports#questionnaire).

## With an AI agent {#ai}

A [connected AI agent](../mcp.md) with the **Pages** permission can build an advanced poll for you from a
description, a photo of a paper form or a link to another form tool, and read the answers as the
[questionnaire report](/guide/reports#questionnaire). It only writes drafts: publishing, closing and
cancelling are [proposals](../mcp.md#proposals) you apply in **Agents' proposals**. Agents never get text
answers, phones, photos or names.
