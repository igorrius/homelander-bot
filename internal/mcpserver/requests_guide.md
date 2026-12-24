# Requests: processes

A request (a leak, a broken lift) moves through its category's **process**: a graph whose nodes are its states and
whose edges are the steps people take. Read the current setup with `requests_setup_get` and one process with
`requests_process_get` before changing anything.

## 1. The graph

```json
{
  "nodes": [
    {"id": "new", "kind": "start", "name": {"uk": "Нове", "en": "New"}, "public_name": {"en": "Received"}, "x": 0, "y": 0},
    {"id": "in_work", "name": {"en": "In progress"}, "x": 240, "y": 0},
    {"id": "approval", "name": {"en": "Cost approval"}, "x": 480, "y": 0},
    {"id": "closed", "kind": "final", "name": {"en": "Closed"}, "x": 720, "y": 0}
  ],
  "edges": [
    {"id": "start", "from": "new", "to": "in_work", "who": ["permission:requests.dispatch"], "label": {"en": "Start"},
     "require": [{"key": "assignee", "type": "assignee", "required": true}]},
    {"id": "ask", "from": "in_work", "to": "approval", "who": ["assignee"], "label": {"en": "Ask for approval"},
     "require": [{"key": "cost", "type": "number", "required": true}]},
    {"id": "approve", "from": "approval", "to": "in_work", "label": {"en": "Approve"},
     "approvals": {"who": ["role:board"], "count": 2}},
    {"id": "close", "from": "in_work", "to": "closed", "who": ["permission:requests.dispatch"], "label": {"en": "Close"},
     "require": [{"key": "outcome", "type": "textarea", "required": true, "public": true}]}
  ]
}
```

- **Nodes.** Exactly one `start`, at least one `final`; every node must be able to reach a final one. `name` is the
  team's name, `public_name` (optional) what the resident reads. Ids: lowercase letters, digits, `_` and `-`. `x`/`y`
  place it on the canvas. At most 30 nodes and 80 edges.
- **Edges.** `from` may be `"*"`: any node that is not final (e.g. "Reject" from anywhere). `label` is the button.
- **who** takes an edge: `author` (the resident who filed it, or the one it was filed for), `assignee`,
  `role:<key>` (a role's key from `role_list`), `permission:<key>` (e.g. `permission:requests.dispatch`), `module`.
  Risk-flagged permissions are refused: a process can't make a risky right useful.
- **require**: fields the person fills when taking the edge. Types: `assignee` (sets who works it), `text`,
  `textarea`, `files` (go to the timeline), `number`, `select` (with `options`: `[{"value": "...", "label": {...}}]`),
  `checkbox`, `date` (kept on the request for conditions), `urgency` (changes the request's urgency). `public: true`
  puts the value in the resident's part of the timeline; otherwise only the team sees it.
- **when**: conditions for the edge to be offered, all of which must hold. `field` is `urgency` or `category` (their
  ids as text) or the key of a number/select/checkbox/date field set on an earlier step. `op`: `eq`, `ne`, `gt`, `lt`
  (`value`), `in`, `not_in` (`values`), `set`, `unset`. Two edges from one node with opposite conditions make a branch
  (e.g. `cost gt 5000` goes to approval, `cost lt 5000` straight on).
- **approvals** turn an edge into a vote: `who` (roles or permissions), `count` distinct people, `allow_requester`
  (default false: whoever sent it for approval can't approve it), `reject_to` (where one rejection sends it; default:
  back where it came from). An approval edge has no `who` or `require` of its own. A dispatcher can't move a request
  past an approval by hand unless its source node has `manual_skip: true`.
- The dispatcher can always move a request to any node by hand, with a comment.
- **project: true** marks the "In a project" node (at most one; not a start or an end): a request a project leads
  stands there. Without one, a request moved into a project keeps its node. Built-in Basic has `in_project`.

## Requests done in a project

When many residents report one problem that is solved as common work (potholes, one repair), a project (the
Projects module) can lead their requests. `requests_project_list` shows the projects requests can move into, or the
requests a project leads; `requests_project_link` moves requests (by number) into a project or one of its stages;
`requests_project_unlink` takes one out (back to `accepted`); `requests_project_create` makes a draft project of
requests. While linked, the project's updates and status changes reach the requests' people on their own requests;
the project's (or the stage's) Done closes them with its outcome; Cancelled or deletion hands them back to the
dispatcher. A duplicate follows its main request. While the project is a draft, residents see only that work is
planned. These tools need the personal scope.

## 2. Drafts and versions

1. `requests_process_save` stores a draft (a new process when `key` is new; give it a `name`). A draft may be
   unfinished: the answer lists its problems, each naming a node, an edge or a field.
2. `requests_process_validate` checks a graph without saving it.
3. `requests_process_publish` asks an admin to publish the draft as the next version: a proposal, nothing changes
   until they apply it in the panel. Requests already open stay on their version unless `migrate` is true; then they
   move to the new one, and a node the new version lacks needs a target in `mapping` (`{"old_node": "new_node"}`).
   `requests_process_get` shows where the open requests stand.
4. A category runs on a process by its `process` key (`requests_category_save`); new requests take its latest version.

Basic is built in: it can be edited but not deleted. Rolling back is publishing an older version's graph again.

## 3. Deadlines

A deadline rule limits how long a request may stand on one step (`process` + `state`), or take from filing to closing
(both absent), and says what happens around that moment. `requests_setup_get` lists the rules and the working hours;
`requests_deadline_save` creates or replaces one, `requests_deadline_delete` deletes it.

```json
{"process": "basic", "state": "done", "limit_minutes": 4320,
 "steps": [
   {"after": -1440, "do": "remind"},
   {"after": 0, "do": "edge", "edge": "close", "text": "Closed: no answer in 72 hours"}
 ]}
```

- **Which rule applies.** `category_id` and `urgency_id` narrow a rule. For one request the most specific rule wins:
  category and urgency, then category, then urgency, then neither. One step limit and one whole limit can run at once.
- **The clock** runs day and night, or with `work_hours: true` only in the community's working hours
  (`requests_work_hours_save`: seven days Monday to Sunday and the dates off). Coming back to a step starts its clock anew.
- **Pauses.** A node with `"pauses_deadline": true` ("Waiting for parts") stops the clock from filing to closing while a
  request is there; so does the project node. A limit on that step itself still runs.
- **steps**: `after` is in minutes from the deadline (negative: before it), on the same clock. `do`: `remind` (who the
  request waits for: approvers who have not voted, else the assignees, else the team or the dispatchers), `dispatchers`,
  `label` (`label_id`), `urgency` (`urgency_id`), `edge` (only for a rule on a step). An edge can be taken when it asks for
  nothing or for one text, given in `text`; votes can't be taken. Without steps the request is only marked overdue.
- A saved rule applies to open requests at once, but acts only on moments still to come. Residents don't see deadlines.

## 4. Rules that open requests from events

A rule opens a request when a module publishes an event, without code: a lift stopped, the power went out. Use one when
the event already says all that is needed; for anything smarter (several signals together, its own state) build a module
that calls `requests.create` (`module_guide`).

1. `requests_setup_get` lists `topics`: what the installed modules publish, with their fields. No topic about it: the
   module that knows has to publish one first (`bus.publish` and `publishes` in its manifest).
2. Agree with the admin: which events (`only`: `kind eq lift`), what opens a request (`when`: `state eq off`), after
   how long (`hold_minutes`), the category, the title.
3. Set `key` whenever the topic covers several things: `lift:{{id}}` keeps one open request for each lift. A repeated
   signal opens nothing more, even after people closed the request, until the condition has ended once.
4. `until` is the recovery (`state eq on`); `until_text` is then added to the open request for everyone to read. With
   `until_edge` the rule also takes that edge, if the request stands where it starts; the edge's `who` must name
   `module`. A value that is neither (`unknown`) stops a rule that is still waiting and changes nothing else.
5. `place`: `{"scope": "entrance", "from": "entrance"}` takes the id from the event, `{"scope": "house", "id": 2}` is
   always the same. If the event names no such place, the request is about the whole community.
6. `requests_rule_try` with a real-looking `payload` shows what it would do. Then `requests_rule_save` with `enabled`:
   an admin applies it. Conditions use the operations of section 1; `{{field}}` works in `key`, `title`, `text`,
   `until_text` and the place's `text`.

Events about requests themselves (`request.*`) can't start a rule. A rule opens at most 200 requests a day.
