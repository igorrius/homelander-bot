# Polls

The **Polls** module lets residents decide everyday things together: "do we put up cameras in the
yard?", "do we buy a spare battery for the lifts?", "which Saturday do we clean the yard?". Only the
people you choose vote, a flat can count as one vote, everyone votes privately with the bot or in
the cabinet, and the house chat sees a pinned announcement with the turnout and, at the end, the
results. It is off by default; turn it on in **Modules and integrations → Modules**.

A poll comes in two kinds, and you choose one under **New poll**:

| Kind | When to use it |
|---|---|
| **Simple** | One question to decide: a one-tap vote in the bot or the cabinet, a flat can count as one vote, turnout, results and a "decision passed" rule. This page. |
| **Advanced** | Several questions, maybe over pages: photos, phone, conditions, one response per premise or per person, answers in a table. See [Advanced polls](questionnaires.md). |

Residents see both simply as **polls**, in one list in their cabinet, and the bot calls both polls.

![The polls section with New poll open: Simple or Advanced](/screenshots/en/admin-polls-light.webp){.shot .light-only}
![The polls section with New poll open: Simple or Advanced](/screenshots/en/admin-polls-dark.webp){.shot .dark-only}

![An open poll in the admin panel](/screenshots/en/admin-poll-light.webp){.shot .light-only}
![An open poll in the admin panel](/screenshots/en/admin-poll-dark.webp){.shot .dark-only}

::: info Not a general meeting
A poll is for internal decisions. People sign in with their phone and a Telegram code, which is
enough to know who voted, but votes are not weighted by area and not signed with a personal key, so
a poll is not a legally binding general meeting of a residents' association.
:::

## Creating a poll

**Communication → Polls → New poll → Simple**:

| Field | What it does |
|---|---|
| **Question**, **Description** | What residents see. The description is optional: details, price, links. |
| **Answers** | **Standard: For / Against** (translated for each person), or **Own answers**: 2–10 of them, with **Several can be chosen** and **At most**. There is no "abstain". |
| **Statuses** | Who votes: residents whose premise has one of the ticked [residency statuses](people.md#houses-and-premises). All are ticked at first. |
| **Houses** | Empty, with no entrances chosen either: every house. |
| **Entrances** | Shown once any house has [entrances](stock.md#entrances). Residents of the chosen houses **and** of the chosen entrances vote: living in either is enough. A house with some of its own entrances chosen counts only through those entrances, not as a whole. With neither chosen, everyone does. This decides only who votes; where the poll is announced is still chosen with **Announce in chats**. |
| **How votes count** | **1 apartment = 1 vote**: each premise votes once; anyone registered in it may vote and the last vote counts. **1 person = 1 vote**: each eligible person votes once. |
| **Which premises vote** | With 1 apartment = 1 vote: the [premise types](stock.md) that vote. Apartments and non-residential premises by default; parking places and storage rooms vote only when ticked. Common premises (no house) vote only in a poll for every house. |
| **Ends** | Date and time, typed the way the interface writes them (12/15/2026 6:00 PM in English, 15.12.2026 18:00 in Ukrainian) or picked with the calendar button; at most 90 days after publishing. |
| **Announce in chats** | The chats and topics of these [labels](chats.md#labels) get a pinned announcement, and the people carrying them get it privately in the bot. Empty: no announcement, residents still get their ballots. |
| **Show results while voting** | Off: until the end residents and chats see only the turnout. |
| **Open vote** | Residents see how each apartment voted (never names), once results show. Only with 1 apartment = 1 vote. |
| **Show on the site** | The poll goes into the data table `polls.list`. |
| **Decision rule** | Optional, single choice only: an answer passes when it gets at least N % of everyone who may vote, or of those who voted. |

**Save draft** keeps it to finish later; a draft can change in every way and be deleted.
**Publish** opens it.

## While it runs

**Link** next to the poll's state (and on its row in the list) copies a link to share it anywhere: the **bot link** opens the
poll in Telegram, the **cabinet link** opens it on the site.

On publishing:

- every eligible resident with a linked Telegram gets a **ballot** from the bot;
- each chat and topic of the chosen labels gets the **announcement**, pinned silently (people with
  those labels get it privately, unpinned): the question,
  who votes, until when, the turnout, and a **🗳 Vote** button that opens the ballot in the bot.

The announcement is edited with the turnout (and the results, when they show while voting) at most
once every 30 seconds. One day before the end, people whose apartment has not voted yet get a
reminder (not for polls shorter than two days).

Once published, the answers, who votes and how votes count are fixed: people already voted on them.
Under **What can still change** you can correct the description, move the end later, and switch on
live results, an open vote or the site; nothing can be switched off. **Close now** ends the poll at
once; **Cancel poll** stops it with a reason, without results.

Admins always see the live results, the turnout per house, and **Votes**: each apartment's vote, who
cast it and when, and every change, 50 a page, filtered by house (or **Common premises**), answer, or a premise number or name.
**Export CSV** downloads all of them.

The **Report** tab draws the poll as a [report](reports.md#poll): a PDF to keep or print, a PNG card
for a chat and a CSV, at the open level (what residents may see) or the closed one.

## Voting in the bot

The ballot has a button for each answer. On a press the buttons disappear, the message shows
"⏳ Accepting your vote…", then "✅ Your vote: For" with **Change vote**. Several answers work as
tiles that tick and untick, then **Done**. A person with two voting premises first picks one; **Other
apartment** switches.

When someone of the same apartment already voted, the next person sees who voted and how, and is
asked "Change the apartment's vote?" with **Yes, change it**. The last vote counts; every change is
kept in the history and the audit log.

Nothing happens twice by accident: a second press, a press on an old ballot (a newer one was sent),
or a press after the poll ended changes nothing and shows the current state. If someone of the flat
changed the vote while the question was open, the bot asks again with the new vote.

`/polls` in the bot lists the open polls the person may vote in.

## The results

When the poll ends (or you close it) the announcement is edited to "Voting has ended" and unpinned,
every ballot shows its final state, and the chats get the results:

```
📊 Results: Do we buy a spare battery for the lifts?
Voting: owner · 1 apartment = 1 vote
Apartments voted: 31 of 40 (78%)

For      ████████████░░░  24 ·  77%
Against  ███░░░░░░░░░░░░   7 ·  23%

Decision: passed ✅
```

## In the cabinet

Residents find polls under **Polls**: open and finished ones, with the turnout and, once allowed,
the results and how each apartment voted. They vote there too, with the same "your apartment
already voted" question. The cabinet home lists open polls **Waiting for your vote**.

Every resident sees every published poll of the community, also those they cannot vote in. Those
who could vote in it also get **Report (PDF)**: the poll's [open report](reports.md#poll).

![A poll in the cabinet](/screenshots/en/cabinet-poll-light.webp){.shot .phone .light-only}
![A poll in the cabinet](/screenshots/en/cabinet-poll-dark.webp){.shot .phone .dark-only}

## On the site

The data table `polls.list` (residents only by default; change it in **Data**) holds the latest 20
polls shown on the site: question, state, end, how votes count, turnout, and the results as JSON
once they show. It has no apartments and no names.

## Dates and the time zone

The bot writes dates in the server's time zone. Set `TZ` (for example `TZ=Europe/Kyiv`) where
Homelander runs; see [Configuration](../configuration.md#people-and-sessions).
