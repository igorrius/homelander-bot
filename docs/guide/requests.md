# Requests

The **Requests** module is the community's service desk. A resident reports a leak, a broken lift or a dark
stairwell; a dispatcher takes phone calls and files requests for callers; the team moves each request through its
process until it is closed, and the resident hears about every step that concerns them. It is off by default; turn
it on in **Modules and integrations → Modules**.

::: info Being built
The process editor, deadlines and links to other modules come in later versions.
:::

## Who does what {#roles}

Rights come from [roles](people.md#roles), as everywhere else. The module adds four permissions, in the
**Community work** section of the role editor:

| Permission | What it gives |
|---|---|
| **File requests for others** (`requests.file_for`) | file a request for a resident or a caller (a phone call), for any place |
| **Dispatch requests** (`requests.dispatch`) | see every request, assign people, move a request to any step with a comment; includes the two around it |
| **Work on requests** (`requests.work`) | see and work the requests of the categories whose team includes one of the person's roles, and those they are assigned to |
| **Set up requests** (`requests.manage`) | categories, urgency levels and each category's team. It is [sensitive](people.md#sensitive): a category's team sees its closed part |

A resident needs no permission: anyone who lives here may file requests in the categories open to residents.

## Categories and urgency {#categories}

A **category** (Plumbing, Lifts, Electricity…) has a name, an icon, a default urgency, a **team** (the roles that
work its requests) and a switch saying whether residents may file in it. Every category runs the basic process for
now. An **urgency level** has a name and a colour. A category or an urgency level is archived, never deleted, so old
requests keep their names. A community has at most 50 categories and 10 urgency levels.

### Who hands out new requests {#distribution}

Each category says how its new requests reach someone:

| Setting | What happens |
| --- | --- |
| **The dispatcher assigns** (default) | the dispatchers hear of a new request and accept it with an assignee |
| **The team takes it** | everyone on the category's team gets the new request in the bot with **Take it**; whoever presses first becomes its assignee and it is accepted. The others see who took it, in the bot and on its page |
| **Both** | the dispatchers and the team hear; a worker may take it, or the dispatcher assigns it |

The team is made of roles: create a role such as *Plumbers* with **Work on requests**, give it to the two plumbers,
and choose it as the team of *Plumbing*. Only holders of a team role can take a request; a dispatcher may still
reassign a taken one. A category may also post its new requests to a **label**, for example the team's group chat;
the label only delivers the message and grants no rights.

## Filing a request {#filing}

A request has a category, a short title, a text with up to 10 files (photos or PDF), and a **place**: one premise,
an entrance, a house or the whole community. A resident files only about their own premises or the shared places
they live by, with the category's default urgency, and at most 10 requests a day. Staff with **File requests for
others** may choose any place and urgency, and file for a resident or for a caller (a name and a phone).

In the bot, `/request` sends a one-time link to the form. Every message the bot sends a resident about an open
request has **Reply**: the next message they send is added as a public comment.

## The process {#process}

Each request follows its category's process: steps (nodes) and the moves between them (edges). Each move says who
may take it (the author, an assignee, holders of a permission or of a role) and what it asks for (an assignee, a
text, files). The basic process is:

**New → Accepted → In work → Done → Closed**, and from any open step **Rejected**; the author may **cancel** a new
request. Accepting asks for an assignee; closing and rejecting ask for a public comment, which the resident
receives in the bot. A dispatcher may also move a request to any step, back or forward, with a comment: a request
is a long task that goes back and forth. The process is stored as a graph (nodes and edges with positions), the
format the visual editor will use.

## In the panel {#in-the-panel}

![The requests board in the panel](/screenshots/en/admin-requests-light.webp){.shot .light-only}
![The requests board in the panel](/screenshots/en/admin-requests-dark.webp){.shot .dark-only}

**Community affairs → Requests** is the board. The **Requests** tab lists them newest first, with search by number
or words, open, closed or all, a category, an urgency level and **Assigned to me**; the second view shows the open
requests in columns, one per step. The menu item counts the new requests for a dispatcher and their own open ones
for a worker. **New request** (with **File requests for others**) files a request for someone who called or came
in: the category, the urgency, the place (a premise by its number, an entrance, a house or the community), who it
is from, the title, the details and files. Once a premise is chosen, **Who is calling** lists its registered
residents: picking one files the request for them (they get its news in the bot) and fills in their name and phone,
which stay editable for a relative or another number; the request keeps a name or phone only where it differs from
the person's profile. **Someone else** is a caller who is not registered. Without the right to see contacts the
resident's phone shows masked and is not filled in. The **Setup** tab (with **Set up requests**) holds the categories with their
teams and the urgency levels.

A request's page shows its title, category, number, step, urgency, assignees, place and who filed it, then the
moves the person may take now (**Accept**, **Mark done**, **Close**, **Reject**…), and for a dispatcher
**Assignees** and **Move**. Below, the two parts side by side: what the resident reads, and the closed part. The
comment box sends to the team by default; tick **The resident reads it** to make it public.

## Duplicates {#duplicates}

When many people report one problem (a lift stops and ten neighbours write), the dispatcher opens one of the
extra requests and presses **Duplicate of…**, then finds the main request by its number or words of its title (open requests of the same category are offered first). The duplicate closes
with the note "Merged into request #N", and its author is told so in the bot. A request merged into a duplicate
goes to that duplicate's main request.

- The board shows only the main request, with a **+N** badge. A search by number still finds a duplicate.
- The main request's page has a folded **Duplicates (N)** list with a link to each.
- Everything public on the main request (comments, its state, the outcome when it closes) also reaches the
  people of every duplicate, on their own request. A main request about someone else's flat stays closed to
  them: they see only its number.
- **Split off** undoes it: the request opens again at the step it was on.

To head off duplicates, a resident who picks an entrance, a house or the whole community in the form sees the
open requests about that place and can press **Me too** to follow one instead of filing a new one.

## Public and closed parts {#parts}

Everything added to a request is either **public** (the resident and the neighbours who follow it read it) or in
the **closed part**, which only the team reads: dispatchers, the category's team and the assignees. The team
holds its dialogue there, with photos, receipts or a contractor's estimate. A resident's comment is always public.
A closed comment can be made public later by its author or a dispatcher; it can't go back.

- The author (and the resident it was filed for) sees their request and its public part.
- A neighbour sees the public part of requests about their entrance, house or the community, and may **follow**
  one to get its news. The author's name is hidden from them.
- Without the right to see contacts, a caller's phone is masked.

## Notifications {#notifications}

The bot tells the dispatchers or the category's team (as [the category says](#distribution)) about every new
request, an assignee about their assignment, the team about a resident's
comment, and the author, the resident it was filed for and the followers about public comments and changes of
step. Each message links to the request.

## Personal data {#privacy}

Files are kept with the other documents, encrypted in [backups](../backups.md). When a person's data is erased,
their comments are blanked and their files are deleted; the requests themselves stay, so the history of the
building remains.

## For AI agents {#mcp}

An agent can read and change the setup (`requests_setup_get`, `requests_category_save`,
`requests_urgency_save`) and read the numbers (`requests_stats`): open and closed requests by category, urgency and
step. It never reads a request itself. See [AI agents](../mcp.md).
