# Requests

The **Requests** module is the community's service desk. A resident reports a leak, a broken lift or a dark
stairwell; a dispatcher takes phone calls and files requests for callers; the team moves each request through its
process until it is closed, and the resident hears about every step that concerns them. It is off by default; turn
it on in **Modules and integrations → Modules**.

## Who does what {#roles}

Rights come from [roles](people.md#roles), as everywhere else. The module adds five permissions, in the
**Community work** section of the role editor:

| Permission | What it gives |
|---|---|
| **File requests for others** (`requests.file_for`) | file a request for a resident or a caller (a phone call), for any place |
| **Dispatch requests** (`requests.dispatch`) | see every request, assign people, move a request to any step with a comment; includes the two around it |
| **Work on requests** (`requests.work`) | see and work the requests of the categories whose team includes one of the person's roles, and those they are assigned to |
| **Approve requests** (`requests.approve`) | vote on the approval steps of a process (see [Approvals](#approvals)); includes **Work on requests** |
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
is a long task that goes back and forth. The process is stored as a graph (nodes and edges with positions).

A community can keep several processes (up to 30), and each category names the one it follows. The basic process
is always there; others are made in the editor below.

## The process editor {#process-editor}

**Requests → Setup → Processes** lists the processes with their version, a draft mark, the categories that use
each and its open requests. **New process** starts from scratch or from a copy of a published one; **Edit** opens
the editor.

On a computer the editor is a canvas that fills the screen: steps are boxes you drag, a move is an arrow you draw from
one step to another, and the panel on the right edits what you selected and, when nothing is selected, lists what
stops publishing. **Step** on the canvas adds a step in the middle of the view; drawing a move and dropping it on an
empty spot adds a step with a move to it. **Tidy up** arranges the steps along the moves, left to right or top to
bottom, whichever fits the screen better. Undo and redo (Ctrl+Z, Ctrl+Shift+Z) work until you leave the page. On a phone the same process is a list of steps, each
with its moves, and the editor opens in a sheet from below. A step has a name in every language of the community, a
kind (start, ordinary, final) and the **public step** a resident sees. A move has a label, who may take it (the
author, the assignee, holders of a permission or of a role) and what it asks for:

| Field | What the person fills in |
|---|---|
| assignee, text, long text, files | as in the basic process |
| number, date, yes/no, choice from a list | a value kept on the request (for example an estimated cost or a visit date) |
| urgency | a new urgency level for the request |

A move may also have **conditions**: it is offered only when the request's category, urgency or a value filled in
earlier matches (equals, is one of, greater than, is set…). Conditions on two moves from the same step let one
process branch, such as "cost over 5000 → needs approval, otherwise → in work".

Changes are saved as a **draft**; nothing changes for requests until you **publish**. The editor checks the draft
as you go and lists what would stop publishing (a step nobody can leave, a move nobody can take, a role that no
longer exists…), with a click on each problem taking you to the step or move. Publishing makes a new version.
Requests already open stay on the version they started with, unless you choose to move them: then you map each of
their steps that no longer exists to a step of the new version, and each moved request gets a note in its history.
**Versions** lets you restore an earlier version as the draft or throw the draft away. The basic process can be
edited too; a process used by a category or by open requests can't be deleted.

### Approvals {#approvals}

A move can be an **approval** instead of an ordinary move: it names who votes (roles or permissions, for example a
board), how many approvals it needs and where a rejection sends the request (by default, back where it came from).
People with **Approve requests** in that group see the vote in the request and approve, or reject with a reason;
when enough approve, the request takes the move by itself. The person who sent the request for approval can vote only if the move allows it. A
dispatcher can't skip an approval by moving the request by hand, unless the step it leads to allows that.

## Deadlines {#deadlines}

![Deadlines and automatic requests in the setup](/screenshots/en/admin-requests-setup-light.webp){.shot .light-only}
![Deadlines and automatic requests in the setup](/screenshots/en/admin-requests-setup-dark.webp){.shot .dark-only}

**Requests → Setup → Deadlines** says how long requests may take. There are none until you add one. A deadline limits
either one step of a process ("New: 2 hours to accept it") or the whole way **from filing to closing**, for every
request or only for a category, an urgency level or both. When several fit, the most specific one applies.

Each deadline has actions, before it, at it or after it:

| Action | What happens |
|---|---|
| **Remind whoever it waits for** | the bot writes to those who have not voted on an approval yet, else to the assignees, else to the category's team or the dispatchers |
| **Tell the dispatchers**, **Tell a label** | the bot writes to every dispatcher, or to a label such as the manager or the staff chat |
| **Change the urgency** | for example, raise it to Emergency |
| **Move it on by itself** | the request takes a move of its step, for example closes when the resident has not answered for 72 hours; the comment you write goes with it. Only a move that asks for nothing or for one text can be taken |

- **Working hours.** The clock runs day and night, or only in the community's **Working hours** (Monday to Friday, 9 to
  18, until you change them; add holidays there), in the time zone of the server (`TZ`).
- **Pauses.** In the [process editor](#process-editor) a step can **pause the deadline to close**, for example
  "Waiting for parts". While a project leads a request, that clock stands too.
- On the board every request shows how much time is left or how long it is overdue, and **Overdue** with a count keeps
  only the late ones. The request's page shows its deadlines, and its closed part keeps a line about every deadline that
  passed. Residents don't see deadlines.
- A new or changed deadline applies to open requests at once, but nothing is sent about moments that passed before it.
- A request that comes back to a step gets the step's full time again. After five automatic moves in a row a request
  waits for a person.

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
teams, the urgency levels, the processes and the deadlines.

A request's page shows its title, category, number, step, urgency, assignees, place and who filed it, then the
moves the person may take now (**Accept**, **Mark done**, **Close**, **Reject**…), and for a dispatcher
**Assignees** and **Move**. Below, the two parts side by side: what the resident reads, and the closed part. The
comment box writes to **The team** by default; switch it to **The resident** to write to them.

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

## Requests done in a project {#projects}

When many residents report one problem that is solved as common work (potholes in the yard, one repair of the
riser), a [project](projects.md) can lead their requests. The Projects module must be on.

- **Moving in.** A dispatcher presses **To a project…** on a request, picks a project that is not finished and,
  optionally, one of its stages. On the board (list view) they can tick several requests and move them at once, or
  press **Create a project** to make a draft project of them: who it is for is filled in from the requests' places. On
  a project's page, **Residents' requests** lists its requests and **Add a request** moves one in. A duplicate
  follows its main request.
- **The step.** A linked request goes to its process's **In a project** step (Basic has it; in the
  [editor](#process-editor) one step per process can be marked so). The board shows a **Project** badge.
- **News.** Every update of the project and every change of its (or the linked stage's) status goes on each
  linked request, and its people get it in the bot, once per person; people who got the update through its labels
  don't get it again.
- **Done** of the project (or of the linked stage) closes the requests with the stage's closing note.
  **Cancelled**, or deleting the project, hands them back to the dispatcher on **Accepted**, with a note to their
  people. **Take out of the project** does the same for one request.
- **Drafts.** While the project is a draft, residents read only "Work is planned", without its title. On the
  project's page residents see only how many requests it leads; the list is for people who work requests.
- Moves into and out of projects are written to the audit log; modules get the
  `request.linked_to_project` and `request.unlinked_from_project` events.

## Automatic requests {#rules}

A rule opens a request by itself when a [module](build-a-module.md) reports an event, for example when the telemetry
module says that a lift has stopped. No code is needed. In **Requests → Setup → Automatic requests** press **New rule**:

1. **Event**: what the module publishes. The list shows the events of the installed modules.
2. **Which events** narrows it down (`kind` equals `lift`), and **When to open** is the trouble itself (`state` equals
   `off`). **Only if it lasts at least** keeps a short stop from calling the team.
3. **What it is about** keeps one request for each thing: with `lift:{{id}}` every lift has its own, and a repeated
   signal opens nothing more. After people close the request, a new one opens only if the lift worked in between.
4. The category, urgency, title and place. The title can hold fields of the event: `Lift {{id}} has stopped`.
5. **When it is back to normal** (optional) adds a public comment to the open request. If the process has a move whose
   **Who** names **Module**, the rule can make it too.

**Try on an example** shows what the rule would do with an event, without opening anything. The list shows when a rule
last opened a request, or why it could not. An agent connected through [MCP](../mcp.md) can prepare a rule; it starts to
work once an admin applies the proposal.

### What the module must publish {#rules-event}

A rule hears only what a module publishes, so a module that merely keeps states in its table needs a small update:

1. In its manifest it names the topic and the fields, all of them plain values. The topic starts with the module's code:

   ```json
   "publishes": [{
     "topic": "telemetry.state_changed",
     "schema": {"kind": "string", "id": "string", "state": "string"}
   }]
   ```

2. In its code it publishes **every change**, the recovery too, not only the trouble:

   ```js
   homelander.bus.publish("telemetry.state_changed", { kind: "lift", id: "2", state: "off" });
   ```

- `id` must stay the same for the same thing: the rule tells one lift from another by it.
- When the link to the equipment is lost, publish `unknown`, not `off`: then no request is opened.
- For the request to name the entrance, add a field with the entrance's id and choose it as the place in the rule.

Once an admin installs the new version, the topic is in the rule's list of events. To have your agent do it, ask: "Publish
an event from this module on every change of state, so that a request rule can use it".

## Requests and modules {#modules}

A [module](build-a-module.md) can open requests itself: a telemetry module opens "Lift 3 has stopped" the moment the
signal comes, and adds a comment when the lift runs again. The admin approves which categories a module may use when
installing it. The request's author is then the module, and it goes through the same process, team and deadlines as any
other. While a request about the same thing is open, the module gets that one instead of filing another.

A module can also take a step by itself, for example close the request when the lift is back, if the
[process](#process-editor) lets it: the step's **Who** must name **Module**. A module with the right to read requests
hears about new, moved, assigned, overdue and closed ones. It never sees who filed a request or who works on it.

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
`requests_urgency_save`, `requests_deadline_save`, `requests_deadline_delete`, `requests_work_hours_save`), build processes (`requests_guide` explains the graph format, then
`requests_process_get`, `requests_process_save` for the draft and `requests_process_validate`; publishing,
`requests_process_publish`, is a [proposal](../mcp.md#proposals) an admin applies) and read the numbers (`requests_stats`): open and closed requests by category, urgency and
step. It never reads a request itself, except with the `personal` scope for [projects](#projects):
`requests_project_list` (the projects requests can move into, or a project's requests), `requests_project_link`,
`requests_project_unlink` and `requests_project_create` (a draft project of requests). See [AI agents](../mcp.md).
