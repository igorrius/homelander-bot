# Requests and dispatch: a process stored as a graph

- **Date:** 2026-12-15
- **Status:** Draft for the owner's review. Open questions in §14.
- **Epic:** #445. Related: #6 (visual flows), #412 (temporary users), #441 (S3 documents).
- **Decided by the owner (2026-12-15):** dispatch comes before the visual flow editor (#6); the request process is
  stored as a graph (states as nodes, transitions as edges) in the format #6 will reuse. First community: K7.
- **Builds on:** [roles and access](2026-12-13-roles-and-access-design.md) (permissions, roles, invitations),
  [modules](2026-12-04-modules-design.md) (bus, `publishes`, host API, proposals),
  [module pages](2026-12-14-module-pages-design.md) (form field catalog), questionnaires (files in the document store).
- **Replaces:** the "future Requests module" placeholder in the [projects spec](2026-12-02-projects-design.md) §2–3.

## 1. Intent

Residents, admins and a dispatcher file requests ("the pipe leaks in flat 478", "lift 1 in section 3 stopped").
A team (dispatcher, workers, approvers) moves each request through a process the community designs itself. Every
step can carry context: comments, photos, files (a shop receipt is just a file). The resident sees their part; the team also has a
closed part where it talks and decides. Modules can open requests on their own ("the building system says a lift
stopped"). Everything works from the panel, the cabinet, the bot and the MCP, and is safe by default.

Not a ticketing product for a management company with dozens of houses. One community, a few hundred to a few
thousand residents, a team of 1–20 people.

### K7 cases the design is checked against

- **A. Leak.** A resident of flat 478 sends a request from the bot with two photos, "water from the ceiling".
  The dispatcher accepts it as *Plumbing / Emergency*, assigns the plumber. The plumber writes in the closed part
  "riser valve, need a part" and attaches a photo of the shop receipt. The work needs the manager's approval, which is
  recorded. Work done, "after" photo goes to the public part. The dispatcher closes the request with a final comment
  ("valve replaced, riser checked"); the resident gets it in the bot as the request's outcome.
- **B. Phone call.** An elderly resident of 980а calls. The dispatcher files the request on their behalf with name
  and phone (visible only to the team, masked without `people.contacts`).
- **C. Lift.** The telemetry module reports lift `s3.p1` off. After 10 minutes a rule opens *Lifts / High* for
  section 3, unless one is already open for that lift. The lift company's engineer (an outside person with a role)
  gets it. When telemetry reports the lift on, the request gets a system entry "lift is working again" and the
  dispatcher closes it. Residents of section 3 see "reported, the lift service is on its way" in the cabinet and
  can press "me too" instead of filing a duplicate.

## 2. Approaches

- **A. A process engine for requests, the process as data (chosen).** A built-in Go module with a fixed model
  (request, timeline, catalog) and a configurable process graph per category. The graph is data, edited on a
  canvas, validated by the core. Module links go through the existing bus.
- **B. A general flow engine (#6) first, requests built on it.** Rejected by the owner on 2026-12-15: a request
  is a long-lived case with people waiting days on each other, which dataflow engines don't model well, and a
  general engine without a real case is easy to get wrong.
- **C. Requests as a model-built JS module.** Rejected: needs files, private timelines, deadlines, approvals and
  rights checks that belong in the core, and the owner wants it as a core module (2026-12-14).

## 3. The module

- Built-in module `requests`, off by default (owner's rule 2026-12-09), turned on in Modules.
- Its own tables; files in the document store (`DOCUMENTS_DIR`, or S3 once #441 lands), encrypted in backups like
  Property documents.
- Admin menu group "affairs": **Requests** (the board) and, under Settings, **Requests setup** (categories,
  urgencies, processes, rules).

## 4. Request

| Field | Notes |
|---|---|
| Number | per community, sequential, shown as `#1234` |
| Title | required, up to 120 characters; a rule or the dispatcher may fill it |
| Category | required; picks the process |
| Urgency | required; default from the category |
| Place | one of: a premise, an entrance (section), a house, or "common area" with a free-text spot ("yard", "roof"). Single source: house/entrance are derived from the premise, never stored twice |
| Author | the person who filed it, or the module/rule that opened it |
| On behalf of | a person in the system, or a name + phone kept in the closed part (case B) |
| Source | `cabinet`, `bot`, `panel`, `dispatcher`, `rule:<id>`, `module:<code>` |
| State | the current node of the process graph (§6); derived from the last transition entry, never set directly |
| Assignees | people holding a role allowed for the category (§8) |
| Due | computed from the deadline rules (§7); recomputed on each transition |
| Process version | the version the request runs on (§6.4) |
| Followers | residents who pressed "me too", and people who asked to be notified |

## 5. Timeline: the request's whole history

The timeline is the single source of a request's history. Each entry:

| Field | Notes |
|---|---|
| Kind | `comment`, `files`, `transition`, `assignment`, `approval`, `field`, `system` |
| Visibility | `public` (resident and team) or `team` (closed part) |
| Author | person, module or rule |
| Text | plain text with line breaks, up to 4000 characters |
| Files | photos (JPEG/PNG/WebP/HEIC → JPEG), PDF; up to 10 per entry, 20 MB each |

- **Two parts, one timeline.** Residents receive only `public` entries, filtered on the server in one place
  (`requests_read.go`), with a test per endpoint and per bot message that a `team` entry never leaks.
- A `team` entry can be made public later by its author or the dispatcher (one way, audited). Never public → team:
  the resident may have read it already.
- Entries are not edited after 15 minutes and never deleted; a mistake is corrected by a new entry. Erasing a
  person (#privacy) blanks their text and files and keeps "removed".
- A transition may require fields (§6.2); their values land in the timeline as a `field` entry, so the history
  shows who set what when.
- Resident replies from the bot (reply to the status message) become `public` comments.

## 6. Process: a graph

### 6.1 Shape

```json
{
  "id": "basic", "version": 3,
  "nodes": [
    {"id": "new", "kind": "start", "name": {"uk": "Нова"}, "public_name": {"uk": "Отримано"}, "x": 0, "y": 0},
    {"id": "accepted", "name": {"uk": "Прийнята"}, "public_name": {"uk": "Прийнято в роботу"}},
    {"id": "in_work", "name": {"uk": "В роботі"}},
    {"id": "approval", "name": {"uk": "Погодження витрат"}, "public": false},
    {"id": "done", "name": {"uk": "Виконана"}, "public_name": {"uk": "Виконано, підтвердіть"}},
    {"id": "closed", "kind": "final", "name": {"uk": "Закрита"}},
    {"id": "rejected", "kind": "final", "name": {"uk": "Відхилена"}}
  ],
  "edges": [
    {"id": "accept", "from": "new", "to": "accepted", "who": ["permission:requests.dispatch"],
     "require": [{"key": "assignee", "type": "assignee", "required": true}]},
    {"id": "start", "from": "accepted", "to": "in_work", "who": ["assignee"]},
    {"id": "ask_approval", "from": "in_work", "to": "approval", "who": ["assignee"],
     "require": [{"key": "what", "type": "textarea", "required": true}, {"key": "files", "type": "files"}]},
    {"id": "approve", "from": "approval", "to": "in_work",
     "approvals": {"who": ["role:manager"], "count": 1, "not_requester": true}},
    {"id": "finish", "from": "in_work", "to": "done", "who": ["assignee"],
     "require": [{"key": "after", "type": "files", "visibility": "public"}]},
    {"id": "close", "from": "done", "to": "closed", "who": ["permission:requests.dispatch"],
     "require": [{"key": "outcome", "type": "textarea", "required": true, "visibility": "public"}]},
    {"id": "reopen", "from": "done", "to": "in_work", "who": ["author"], "require": [{"key": "why", "type": "textarea", "required": true, "visibility": "public"}]},
    {"id": "reject", "from": "*", "to": "rejected", "who": ["permission:requests.dispatch"],
     "require": [{"key": "reason", "type": "textarea", "required": true, "visibility": "public"}]}
  ]
}
```

This is the graph format #6 will use: `nodes` with an `id`, a `kind` and a canvas position, `edges` with `from`/`to`
and typed configuration. #6 adds node kinds (trigger, filter, action); it does not change the format.

### 6.2 Edges (transitions)

- `who`: any of `author` (the resident who filed it, or anyone with a residency in its premise, see §14 Q1),
  `assignee`, `role:<key>`, `permission:<key>`, `module`. Checked on the server on every call.
- `require`: fields from the module-pages field catalog (text, textarea, number, select, datetime, files,
  person, assignee, urgency), each with `visibility` (`team` default, or `public`).
- `approvals`: `who` (roles/permissions), `count` (N), `not_requester` (default true: nobody approves their own
  request). The request waits on the source node until N distinct approvers press approve; one reject
  sends it back. Every vote is a timeline entry.
- `condition` (optional, a small fixed set, no code): `urgency in [...]`, `category in [...]`, `field <op> value`
  (e.g. a `needs_approval` checkbox set on the previous step sends it to approval, otherwise straight on).
- `effects` (optional): `assign` (a role or person), `notify` (a label, the assignees, the author, followers),
  `set_urgency`, `publish` (a bus event, §9).
- `auto`: `after` a duration in the state (with the deadline calendar, §7), or `on_event` (a bus topic matched by
  the rule that opened the request, e.g. "lift on again"; case C).

### 6.2a Closing and manual moves (owner, 2026-12-15)

A request is a long-running task that the team moves back and forth; the graph is the usual path, not a cage.

- **Who closes is part of the process.** Each edge into a `final` node names its `who`. The Basic template:
  the dispatcher or an admin closes with a required public **outcome** comment. Optionally an admin adds a
  "waiting for the resident's confirmation" node: the author confirms, and `auto.after` (e.g. `72h`) closes it if
  they stay silent. The auto-close applies only where that node exists.
- **The outcome reaches the resident.** On closing, the author (and followers) get the outcome comment privately in
  the bot ("Request #1234 closed: valve replaced, riser checked"), and see it in the cabinet.
- **Manual move.** People with `requests.dispatch` (and administrators) may move a request to any node of its
  process, also backwards, without an edge, with a required comment (team or public). It is a `transition` entry
  marked `manual`, audited. Edges with `approvals` can't be skipped this way unless the process allows it
  (`manual_skip: true` on the node).
- **Who sets this up:** whoever holds `requests.manage`, in the process editor (§6.5) or through the MCP.

### 6.3 Validation

On save the core refuses a graph that has: no or several `start` nodes; no `final` node; a node that can't reach a
final node; an edge nobody can take (`who` empty and no `auto`); an unknown role, permission, field type or
event; more than 30 nodes or 80 edges. Errors name the node or edge so the canvas and the MCP can point at it.

### 6.4 Versions

A process has a draft and published versions. A request keeps the version it started on until it closes. When an
admin publishes a version that removes a node with open requests, the publish dialog asks where to move them
(a node mapping, applied in one audited transaction). Rollback = publish an older version.

### 6.5 Editor

The admin panel gets a canvas (React Flow / xyflow, as ADR-0001 planned): drag states, draw transitions, a side
panel for an edge's rules and fields. A read-only "simulation" walks a sample request through the graph and shows
who can act at each step. A list-and-forms editor on phones (a canvas on a phone is not usable).

The community starts with the **Basic** template above. Categories may share a process.

## 7. Deadlines

Flexible, as rules, not one number:

- A deadline rule: `state` (or `*`), `urgency` (or `*`), `limit` (duration), `calendar` (`24/7` or the community's
  working hours, set once in Requests setup), and `then`: remind the assignees, notify a label or role, raise the
  urgency, or take an edge.
- The most specific rule wins (state + urgency > state > urgency > `*`). Several `then` steps can be chained by
  time (30 min: remind; 2 h: notify manager).
- Pausing: a node may be marked `pauses_deadline` ("waiting for parts", "waiting for the resident").
- Overdue requests are marked on the board and published as `request.overdue` (§9).

## 8. Rights

Core permissions (catalog of the roles spec, group "Community work"):

| Key | Opens |
|---|---|
| `requests.file_for` | file a request for someone else (the dispatcher's phone intake) |
| `requests.dispatch` | see all requests, assign, take dispatcher edges, make entries public |
| `requests.work` | see requests assigned to you or to your category team; take `assignee` edges |
| `requests.approve` | be counted as an approver where the process names this permission |
| `requests.manage` ⚠ | categories, urgencies, processes, deadline rules, auto-request rules |

- Residents need no permission: they file for premises where they have a residency and see requests per §14 Q1.
- A category names its **team**: roles whose holders see and work its requests (e.g. "Lift company" for *Lifts*).
  `requests.work` without the category's team sees nothing of it.
- Outside workers (the lift company's engineer) come in through a role invitation (roles spec §6). Temporary
  access (#412) can later limit them in time.
- A process can name roles and permissions only; it can't grant rights. Editing a process needs
  `requests.manage`, and a process that names a risk-flagged permission is refused.
- Contacts of the author or the caller show only with `people.contacts` (roles spec §5.4).

## 9. Links to modules (reactive)

### 9.1 Events the module publishes on the bus

`request.created`, `request.transitioned`, `request.assigned`, `request.overdue`, `request.closed`.
Payload: `id, number, category, urgency, state, from_state, place {house, entrance, premise?}, source, at`.
No names, phones, texts or files. Model-built modules subscribe as to any topic (modules spec §6).

### 9.2 Host API for modules

Manifest permission `requests` with a category allow-list, shown on the install proposal:

| Call | Does |
|---|---|
| `requests.create({category, urgency?, title, place, text?, dedupe_key?})` | opens a request as `module:<code>`; with `dedupe_key`, returns the open one instead of a duplicate |
| `requests.comment(id, text, visibility)` | a system entry |
| `requests.transition(id, edge)` | only edges whose `who` includes `module` |
| `requests.get(id)` | state, category, urgency, place; public entries only |

200 creates a day per module, audited.

### 9.3 Auto-request rules (no code)

For cases like C an admin needs no module code. A rule in Requests setup:

- **When**: a bus topic (`telemetry.state_changed`, `power.state_changed`, any module's published topic).
- **If**: conditions on the payload (`kind = lift`, `state = off`), and **for** a duration (`10m`: the request opens
  only if the condition still holds).
- **Then**: create a request: category, urgency, title template (`Ліфт {{id}} стоїть`), place mapping
  (`entrance = payload.section`), `dedupe_key` template (`lift:{{id}}`).
- **Until** (optional): a recovery condition (`state = on`) that adds a system entry and, if the process has an
  `auto.on_event` edge, takes it.

A rule is stored as a small graph (trigger → condition → action) in the §6.1 format: the first piece of #6.
Turning a rule on is a proposal when made by an agent (§10), direct for an admin with `requests.manage`.

**K7 prerequisite:** the telemetry module writes data tables but publishes no event today. Telemetry 1.1 adds
`publishes: telemetry.state_changed {kind, id, state, sections, at}`.

## 10. MCP

New scope `requests`, off by default.

| Tool | Effect |
|---|---|
| `requests_guide` | how processes, rules and deadlines work, with the Basic template |
| `requests_setup_get` | categories, urgencies, teams, processes (all versions), deadline and auto rules |
| `requests_category_save`, `requests_urgency_save` | direct |
| `requests_process_save` (draft), `requests_process_validate` | direct; validation errors name nodes/edges |
| `requests_process_publish` | a proposal an admin applies (moves open requests) |
| `requests_rule_save` | saves a rule off; turning it on is a proposal |
| `requests_stats` | counts by state, category, urgency, overdue, median times. No people, no texts |

The agent doesn't read individual requests in v1 (§14 Q4): they carry names, flats, photos and closed talk.

## 11. Surfaces

- **Cabinet:** "My requests" (with followed ones), "New request" form (category, place from my premises or a
  common area, text, photos, urgency only if the category allows residents to choose), a request page with the
  public timeline and the resident's edges (reopen, comment, confirm where the process asks for it).
- **Bot:** `/request` opens the form as a Mini App (photos from the phone); status changes come privately with
  the public name of the state; reply to comment; "me too" button on common-area requests.
- **Panel:** the board (list and columns by state, filters: category, urgency, section, assignee, overdue), the
  request page with both parts side by side, the dispatcher's quick intake (search a premise by number, caller's
  name and phone), Requests setup with the canvas.
- **Team in Telegram (optional):** a category may route new requests to a label (a staff chat or topic), with
  buttons to accept. Private details stay out of group messages: number, category, place, urgency only.
- Count badges on menu items: open requests for the dispatcher, assigned to me for workers (owner's badge rule).

## 12. Security

- Every endpoint, bot callback and Mini App call names its permission or the residency check; default deny.
- Team-part filtering in one function, tested per surface (§5).
- Files served only through an authorised endpoint, never a public URL; type sniffed; EXIF location stripped from
  photos.
- Limits: a resident files at most 10 requests a day and 3 a minute; files as in §5.
- Approvals: distinct people, `not_requester` default; an approver can't approve their own `ask_approval`.
- Everything that changes a request, the setup or a rule is in the audit log; deadline actions too.
- Erasure: a person's requests keep the history, with their name, contacts, texts and files removed.

## 13. Stages

1. **Core:** model, catalog (categories, urgencies, teams), the Basic process fixed, timeline with two parts,
   files, cabinet + bot + panel board, dispatcher intake, permissions, MCP setup/stats tools, docs.
2. **Process editor:** graph storage, validation, versions with node mapping, canvas, fields on edges, approvals,
   conditions, MCP process tools.
3. **Deadlines:** rules, calendar, escalation, pauses, overdue badge and event.
4. **Modules:** bus events, host API, auto-request rules, telemetry 1.1 event, K7 lift rule.
5. **Polish:** Telegram team routing, "me too", statistics card on the admin Overview, screenshots and docs.

Each stage ships its MCP tools and docs (EN + UK).

## 14. Open questions for the owner (recommendations in bold)

1. **Who sees a request.** A flat's request: everyone with a residency in that premise. A common-area request
   (lift, entrance, yard): **all residents of that section see its public part and can press "me too"**, or only
   its author.
2. **Outside workers** (lift company): **a role via invitation, they work in the bot and the panel**, or only a
   message with a link and no account.
3. **Open requests when a process changes:** **stay on their version, moved only by the publish dialog's mapping**.
4. **The agent and request contents:** **v1 stats and setup only**; reading individual requests with masking later.

Decided by the owner (2026-12-15): **no expenses** for now (receipts are plain files; a link to Projects may come
later); **closing** as in §6.2a.
