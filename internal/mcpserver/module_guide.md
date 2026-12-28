# Building a Homelander module

A module is a small JavaScript program that the house's Homelander runs for the community: it reacts to
events (it was installed, its settings changed, a message in a group, a change in the data space, another
module's event) and keeps its own data in the data space, where the site, pages and other modules read it.
You build it with the admin; **only an admin installs it**.

## The process

Walk the admin through these steps. Do not skip the plan.

1. **Requirements.** Ask what should happen, when, where the signal comes from, what the module should keep
   and who may see it. Look at what exists first: `data_catalog`, `module_list`.
   Ready recipes for common modules (cleaning up join notices, a schedule from a public site, states from
   the building's systems, member tags, letting residents into a closed group) are in the module playbook:
   https://igorrius.github.io/homelander-bot/guide/module-playbook
2. **Plan.** Tell the admin, in plain words, the manifest: the code and name, the events it listens to,
   the data it writes (`<code>.*` only) and reads, the topics it publishes, its settings, and what it keeps
   in its own storage (kv): each kind of key and how long it is kept (see "Keeping state in kv"). Add 2–3 test
   scenarios. Wait for the admin's yes.
3. **Code.** Write the module and save it with `module_draft_save` (manifest + source). It checks the
   manifest, the permissions, the syntax and that `on_event` is exported. Fix what it reports.
4. **Test.** Run `module_test` with each scenario until every event passes, and show the admin what the
   module would have done (`actions`, `log`, `metrics`). Nothing is written for real in a test.
5. **Propose.** `module_propose` asks an admin to install the draft as it was tested; give them the
   `admin_url`. Read the decision later with `proposal_get`. The admin sees the permissions, the code and
   the test result.
6. **Support.** Once installed, read `module_logs` and `module_metrics` when something is wrong, and `module_trace`
   to follow an event across modules (what started it, who got it, what each did, where it failed). Fix the
   draft (a higher `version`), test it and propose the update. The admin sees the permissions it adds
   and the code diff. An update keeps the settings the new version still accepts, whether the module is on
   and its shadow mode. A new module starts in shadow mode (its messages go to admins privately, or to the people and chats carrying the labels the admin chose for shadow mode); the admin
   switches it off in the panel, where they can also roll back to an installed version.
7. **Remove.** When the admin no longer needs a module, `module_remove` asks them to remove it (a
   proposal). Removed, it stops and its settings, state, log and versions are deleted. Its own data
   (`<code>.*`) is hidden and deleted after 30 days unless the admin keeps it; installing a module with
   the same code again within that time takes the data back.

## Manifest

```json
{
  "code": "power",
  "version": "1.0.0",
  "api": "homelander/v1",
  "name": {"uk": "Світло", "en": "Power"},
  "description": {"en": "Outage log of the building"},
  "changes": {"en": "Logs outages shorter than the minimum too"},
  "events": ["install", "settings.changed", "bus:grid.state", "data.changed:house.address"],
  "publishes": [{"topic": "power.state_changed", "schema": {"on": "bool", "since": "time"}}],
  "data": {"own": ["power.*"], "read": ["house.address"]},
  "settings": {"fields": [
    {"key": "min_minutes", "type": "number", "label": {"uk": "Хвилин", "en": "Minutes"}, "min": 1, "max": 120, "default": 5}
  ]}
}
```

- `code`: 2–32 lower-case letters, digits and `_`, starting with a letter; not a built-in module's code
  (feed, polls, pages, …) and not a prefix someone else's data already uses.
- `version`: `x.y.z`. An update must have a higher version than the installed one.
- `api`: always `homelander/v1`.
- `name` (required) and `description`: texts by language (`uk`, `en`, …). Write the languages the
  community uses (`languages` of `site_get`), and only those; the same goes for setting labels and
  `localized_text` values.
- `changes`: by language, one line on what this version brought (≤ 500 characters). Write it for every
  version: the panel shows it in the module's list of versions, and the admin reads it before an update.
- `events`: what the module gets (see Events). Each at most once.
- `publishes`: topics it may publish, each `<code>.<name>`, with a payload schema (see Schemas). Add
  `"visibility": "residents"` to a topic residents' own systems (Home Assistant) may follow through their
  API tokens, such as `power.state`; never for anything about a person.
- `methods`: what other modules may ask it to do and get an answer to, each `{"name": "open", "description"?: {…},
  "input": {…}, "output": {…}}` with schemas (see Schemas), and `calls`: the methods of other modules it calls, each
  `"<code>.<method>"`, such as `"barrier.open"`. `module_list` shows the methods of the installed modules. The admin
  approves both. See **Calling another module** below.
- `data.own`: keys it writes, all under `<code>.`: `power.*` or `power.state`.
- `data.read`: other keys it reads, exact or `prefix.*` (never `*`). It always reads its own.
- `messages`: `{"send": true}` lets it post with `msg.send` to the chats an admin chose, and to the labels
  an admin chose, which also reach the people an admin gave those labels. A module never picks a person
  itself and never learns who got a message.
  `{"delete": true}` lets it delete messages in the house's groups with `msg.delete_group`, such as the
  join and leave notices it gets as `group.message`. The bot must be an admin of the group with the right
  to delete messages: tell the admin to give it.
  `{"tag": true}` lets it give group members Telegram member tags with `msg.tag_members` and `msg.tag_user`,
  from their premise and residency status. The bot must be an admin of the group with the right to manage tags: tell the admin
  to give it.
  `{"private": true}` lets it write to people privately without learning who they are: to the residents of a
  premise with `msg.send_premise` (a personal reminder, "your Secret Santa pair", a meter reading or a booking),
  and to whoever pressed its button with `msg.reply`. These are the community's notices to its members, as the
  messages labels bring to people: they need no consent of their own.
- `members`: `{"admit": true}` lets it let people into the house's groups: it may listen to
  `chat.join_request` and call `chat.approve`, `chat.decline` and `chat.invite`. A bot cannot add a person
  to a group; it can only approve their request to join or give them an invite link. The bot must be an
  admin of the group with the right to invite users (Telegram: "Invite users via link"): tell the admin to
  give it, and, for join requests, to turn on "Approve new members" in the group's invite settings.
- `members`: `{"remove": true}` lets it take people out of the house's groups with `chat.remove` (no ban: they
  can come back by an invite), say, on `bus:user.deactivated`. The bot must be an admin of the group with the
  right to ban users: tell the admin to give it.
- `vehicles`: for communities with the Vehicles module on. `{"read": true}` lets it look a plate up with
  `vehicles.lookup` (who registered it, as user ids and premise ids) and listen to `bus:vehicle.*`;
  `{"call": true}` lets it call a car's owners itself with `vehicles.call`, say, when a plate camera at the
  gate sees a car standing in the way. `vehicles.normalize` needs neither. A module never learns names or
  phones. A module named `vehicle` can't exist.
- `requests`: for communities with the Requests module on. `{"categories": [3]}` lets it open requests in those
  categories with `requests.create`, comment them and take the steps their process leaves to modules (an edge whose
  `who` names `module`); category ids are in `requests_setup_get`, agree with the admin which ones it needs. `"read":
  true` lets it read any request (`requests.get`: the step, the place and the public comments, never people) and
  listen to the `bus:request.` topics below. A module named `request` can't exist.
- `fields`: the community's additional fields (admin panel **Property → Fields**, MCP `fields_list`) it uses, by
  code: `{"read": ["property_no"], "write": ["record_no"]}` (a field it writes it may also read). They sit on
  ownership records: a record is its premise, share and dates, never the owner's name. It reads and writes them
  with `fields.*` and may listen to `bus:fields.changed`, which needs at least one field in `fields`. Every
  write passes the field's rules (type, pattern, required, unique) and is in the audit log as the module's.
  Don't make up field codes: read them with `fields_list` and agree with the admin which ones the module needs.
- `stock`: `{"read": true}` lets it read the housing stock with `stock.houses`, `stock.premise` and
  `stock.premises` (houses, entrances, premise numbers, types, floors and areas, never who lives where), so it
  can turn a premise id (from `bus:questionnaire.response`, `vehicles.lookup` or its own data) into "Apt 45,
  entrance 2". It also adds to each `button` event the premises of the person who pressed (see Events): what a
  "my flat" answer needs, without any other personal data.
- `property`: `{"read": true}` lets it read a premise's ownership records with `property.ownerships` (shares,
  dates, state; the owner as a card id, never a name, a phone or an account), with the values of the `fields` it
  may read: what a register check on the premise card needs.
- `actions`: what it offers residents in the bot and the cabinet, such as "Open the barrier" or "Status", at
  most 20: `{"name": "open", "label": {…}, "description"?: {…}, "permission": "open", "confirm"?: true,
  "cooldown_s"?: 10}`. `name` is `[a-z][a-z0-9_]*`, ≤ 24 characters; `label` ≤ 40 characters (keep it short: it is a button).
  Every action names a `permission`: one of the module's own `permissions` (see below). Whoever holds it through a
  role may use the action: to give it to every resident, the admin adds the permission to the built-in **Residents**
  role (every resident holds it automatically; it takes only permissions that are not `risk`); to give it to some
  people, they add it to another role and give that role to them. Labels never give anyone an action: they only
  route messages.
  The core shows an action only to those people and checks it again on every call, before the module runs; the module
  never sees a call from anyone else. `confirm` asks "Are you sure?" first; `cooldown_s` (≤ 86400) is how
  long one person waits before calling it again. A press gives the module an `action:<name>` event (see
  Events) it answers at once. A new action is a new permission the admin approves.
  In the bot residents find them under `/services`: a button per action under the module's name and `status`,
  "Are you sure?" first when `confirm` is set, and the answer's `text` in place of the menu's text.
  Every call is in the audit log, refusals too. Beyond `cooldown_s`, the core lets one person make 20 calls a
  minute and an action take 60 a minute from everybody (the resident sees "too many calls, try later"); the
  admin can switch any action, or all of them, off without turning the module off; five failures in a row
  tell the admins. So an action that drives something physical needs no limits of its own.
- `message_actions`: what it does with a **message** a person hands it, at most 10: turn an invoice someone sent in the
  work chat into a question to the board, a complaint into a task. See **Messages people hand over** below.
- `permissions`: rights of its own that an admin gives to roles, such as "reset the boiler":
  `[{"key": "boiler.reset", "name": {…}, "description"?: {…}, "risk"?: true}]`, at most 20. `key` matches
  `^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$`, ≤ 32 characters, unique in the manifest; the full key, as the admin sees it
  in the role editor under the module's name, is `module:<code>.<key>`. `name` is required, by language, ≤ 60
  characters; `description` is optional, ≤ 300; `risk: true` marks a right that can do harm or touch what is
  physical: the editor puts it in the sensitive block and the admins get an alert when a role gains it. An
  action's `permission` names one of these keys. A manifest without `permissions` works exactly as before, but
  offers no `actions`.
  An update that drops a key takes it from every role (audited); removing the module hides its keys with its
  data and drops them at once when there is none. Administrators hold every permission of every module.
  A new permission is shown to the admin when they approve the install or the update ("Permissions for roles").
- `status`: a key it owns (`gates.status`) whose value, a string or `{"text": …}`, the bot and the cabinet
  show next to its actions as the current state ("Barrier: closed"). Keep it current with `data.set`.
- `http`: host names it may call with `http.fetch` and `http.send`, exactly (`api.example.org`), at most 20;
  https only. A device in the building's own network (Home Assistant, a controller) is listed by its address,
  with a port when it is not 80 or 443: `192.168.1.20:8123`, `homeassistant.local`. The module reaches it, over
  http or https, only when an admin also lists it under **Modules → Local network** in the panel: tell the
  admin to. The server itself and link-local addresses are never reachable.
- `webhooks`: endpoints outside systems in the building call (a meter, an inverter), each
  `{"name": "meter", "schema": {…}}` (see Schemas), at most 20; listen to each as `webhook:<name>`. An admin
  gives a device a service account allowed to call it; the device posts JSON to
  `POST /api/v1/hooks/<code>/<name>` with `Authorization: Bearer <token>`. A body that does not match the schema
  is refused before the module sees it. A body is at most 64 KiB; a service account makes at most 60 calls a
  minute. Test it with a `webhook:<name>` event whose `data` is `{"body": {…}, "service": {"id": 1, "name": "Meter"}}`.
  Give each webhook a `description` (by language: what it is for, what each field means, the allowed values,
  how often to send) and an `example` body that matches the schema: whoever connects the system, often with an
  AI model, reads them in the panel's **Copy instructions** and at `GET /api/v1/hooks/openapi.json` (OpenAPI 3.1
  of the webhooks that token may call, read with the same token; `?lang=uk` picks the language).
- `pages`, `forms`, `people`: the module's own pages in the panel, the cabinet and the bot, the forms they open,
  and reading who holds its permissions. See **Pages and forms** below.
- `personal_data`: must stay empty; modules never see people's contacts. The only names a module may read are of
  the holders of its own permissions, with `people.read` (see Pages and forms).

### Schemas

A schema is `{"field": "type"}` with types `string`, `number`, `bool`, `time` (RFC 3339), `json`; add `[]`
for a list and `?` for an optional field: `{"volts": "number[]?"}`. A payload must have every required
field and no others. An empty schema takes any object.

### Settings

The admin fills the settings in the panel, or asks you to: `module_settings_get` and `module_settings_save` work
for an installed module too, except its `secret` settings, which only the panel takes.
`homelander.settings.get()` returns them checked, with defaults filled in. Each field: `key` (`[a-z][a-z0-9_]*`), `type`, `label` (by language), optional `help`,
`required`, `default`.

| Type | Value the module gets | Extra |
|---|---|---|
| `text`, `textarea` | string (500 / 5000 characters) | |
| `localized_text` | `{"uk": "…", "en": "…"}` | |
| `number` | number | `min`, `max` |
| `bool` | true / false | |
| `select` | one option's value | `options: [{value, label}]` |
| `multiselect` | list of option values | `options` |
| `time` | `"HH:MM"` | |
| `time_range` | `{"from": "22:00", "to": "07:00"}` | |
| `date` | `"YYYY-MM-DD"` | |
| `color` | `"#rrggbb"` | |
| `period` | `{"mode": "off" \| "on" \| "dates", "from", "to", "yearly"}`: dates `"YYYY-MM-DD"`, or `"MM-DD"` with `yearly` (may wrap over the new year); whether it is on today is the module's to work out | |
| `schedule` | cron expression | |
| `template` | text with `{{var}}` | `vars`: the variables it may use |
| `secret` | string; never shown back, masked in logs | no default |
| `destination` | `"chat:<id>"` or `"chat:<id>:<topic>"`: a chat, or a forum topic of one, by Homelander's ids | the admin picks it from the accepted chats |
| `destinations` | a list of such places; a chosen chat stands for all its topics | the chats a `message_actions` command works in; `msg.send` may post to each of them, and to any topic of a chosen chat |
| `label` | a label's id: `msg.send` may post to the chats, topics and people carrying it | the admin picks it from the labels |
| `labels` | a list of label ids: `msg.send` posts to all of them at once, each chat, topic and person once | the admin picks any number of labels; prefer it to `label` when a message may go to several places (a channel and a group) |
| `house`, `entrance` | an id | |
| `data_key` | a data key | |
| `datetime` | `"YYYY-MM-DDTHH:MM"` | |
| `list` | rows: `[{…}, …]`, each an object of the list's own `fields` (any type above but `list`, `secret`, `schedule`) | `fields` (≤ 10), `min`/`max` rows (≤ 100) |
| `person` | a Homelander user id: one of the people whose roles hold the module permission `permission` (never all residents, never an Administrator just for being one) | `permission`; needs `people.read` |
| `files` | **forms only**: photos and PDFs the person uploads (an invoice, an act, a photo of the damage): a list of file ids, the module's own files in the core's file store | `max` how many (1–10, default 10), `accept` `["image"]`, `["pdf"]` or both (default); see "Files" |

## Events

The module exports one function; it may be `async`:

```js
export function on_event(event) {
  // event = {type, id, at, attempt, hops, data}
}
```

| `type` | When | `data` |
|---|---|---|
| `install` | the module was installed | `{"version"}` |
| `upgrade` | a new version replaced the old one | `{"version", "previous"}` |
| `settings.changed` | an admin saved its settings | `{}` (read them with `settings.get()`) |
| `group.message` | a message in a group the bot serves | `{"chat", "chat_title", "thread", "message", "text", "kind", "bot", "at"}`, never who wrote it; `kind` is `text`, `photo`, `video`, `sticker`, `voice`, `document`, `member_joined` (someone joined or was added), `member_left` (someone left or was removed) or `other` |
| `data.changed:<key>` | an item it reads changed (`<key>` may be `prefix.*`) | `{"key", "op", "kind", "at"}` |
| `bus:<topic>` | another module published a topic | `{"topic", "payload", "publisher"}` |
| `bus:questionnaire.published`, `bus:questionnaire.response`, `bus:questionnaire.closed` | a questionnaire opened, got a sent (or changed) response, or ended; `publisher` is `core` | payload `{"id", "title", "audience"}`, `{"id", "unit", "premiseId", "changed"}` (never the answers) or `{"id", "title"}` |
| `schedule:<cron>` | on a cron schedule: minute hour day month weekday (`*/30 * * * *`, `0 8 * * 1-5`), in the server's time zone | `{"at", "schedule"}` |
| `schedule:$<key>` | at the time an admin chose: `<key>` is a setting of type `time` (every day at `HH:MM`) or `schedule` (a cron); nothing while it is not set | `{"at", "schedule"}` |
| `chat.join_request` | someone asked to join an accepted group (needs `members.admit`) | `{"chat", "chat_title", "user", "active", "resident", "at", "again"}`: `user` is the Homelander user id of whoever asked, `null` for someone not registered; `active` and `resident` say whether that user is active and a resident. Never a name, phone or messenger id. A request the module leaves alone waits for the group's admins. **The same request comes again** (`again: true`, `at` still the time they asked) when the person becomes an active user while it is still pending (an admin approved their registration, or they proved their phone in the bot), for up to 30 days, until they join or a module decides it: so a module that approves active residents also lets in those who asked before they were approved |
| `bus:user.activated` | a person became an active user the bot can write to: approved after sharing their phone, activated in the bot, an active user who linked the messenger, or unblocked; `publisher` is `core` | payload `{"user", "resident"}` |
| `bus:user.deactivated` | a person's account was closed: an admin disabled it, marked the person as moved out (they no longer live anywhere and are not a resident) or erased their data; `publisher` is `core`. Use it to take them out of the groups with `chat.remove`. An erased person's messenger account is kept for 24 hours, so `chat.remove` still finds them in that time | payload `{"user", "resident", "reason"}`: `resident` as it was before, `reason` `disabled`, `moved_out` or `erased` (an erased person may have been moved out or disabled before: the event comes again). Erasing a rejected applicant's data sends no event: their account was never opened |
| `bus:user.merged` | a duplicate account (the person registered twice) was merged into the one kept; `publisher` is `core`. Move what you keep about `from` to `into`. The duplicate is closed for good, but this is not `user.deactivated`: the person stays in the groups | payload `{"from", "into"}`: user ids |
| `bus:user.premises_changed` | an admin added, changed or removed a premise (or its residency status) of a person; `publisher` is `core`. Use it to follow the person's premise, e.g. with `msg.tag_user(..., {update: true})` | payload `{"user", "resident"}` |
| `bus:vehicle.added`, `bus:vehicle.changed`, `bus:vehicle.removed` | a resident (or an admin) added, changed or removed a car; `publisher` is `core`. Needs `vehicles.read` | payload `{"vehicle", "user", "plate", "plate_norm"}`: `plate` as typed, `plate_norm` the normalised form |
| `bus:request.created`, `bus:request.transitioned`, `bus:request.assigned`, `bus:request.overdue`, `bus:request.closed`, `bus:request.linked_to_project`, `bus:request.unlinked_from_project` | something happened to a request; `publisher` is `core`. Name each topic you need, there is no wildcard. A module does not hear what it did itself. Needs `requests.read` | payload `{"id", "number", "category", "urgency", "state", "scope", "source", "at", "premise"?, "entrance"?, "house"?, "module"?}`: `module` is the module that opened it. `transitioned` adds `from_state` and `edge`; `overdue` adds `due` and `whole` (the whole request's deadline, or its step's). Never names, phones or texts |
| `bus:vehicle.call` | a "call the owner" was made, answered, declined, escalated (nobody answered in time, or an owner can't come) or ended; `publisher` is `core`. Needs `vehicles.read` | payload `{"call", "plate_norm", "reason", "event", "state", "answer", "by"?, "owners", "module"}`: `event` is `created`, `answered`, `escalated` or `expired`; `state` is `open`, `answered`, `declined` or `expired`; `answer` (`coming`, `phone`, `cant`, `spam`) and `by` (the owner's user id) come with `answered`; `owners` are user ids; `module` is the module that called, `""` for a person. Never names or phones |
| `action:<name>` | a person holding the action's `permission` called one of its `actions`, in the bot or the cabinet. The module does not list it in `events` | `{"action", "user", "surface", "request", "permissions", "resident", "guest"?, "premises"?, "point"?}`: `point` is there when the action was called at a place's QR code (see "Actions at a QR code"); `guest` is true when the caller may do it only through a guest pass (someone from outside, let in for a while; if the action must be limited or logged differently for them, check it), absent otherwise; `user` the caller's Homelander user id, `surface` `bot` or `cabinet`, `request` a unique id; `permissions` and `resident` as in `button`; `premises` as in `button`, with `stock.read`. **Return the answer** the resident sees, within the run's time: `{text, ok?, state?}` (`text` ≤ 1000 characters; `ok: false` when it did not work, say, the controller did not answer; `state` a short line such as `"open"`), or a plain string. Anything else, an error or running out of time shows the resident "it didn't work" and goes to the log; it is not retried and does not count towards pausing the module. Writes and messages of the run happen as in any event |
| `message:<name>` | a person handed the module a message, by one of its `message_actions`. Not listed in `events` | see "Messages people hand over"; answered like `action:<name>` |
| `button` | someone pressed a button with `data` the module sent | `{"data", "user", "permissions", "resident", "premises"?}`: `user` is a Homelander user id, `null` for someone not registered. `permissions` lists the short keys (`boiler.reset`, as in the manifest, in its order) of **this module's own** permissions the presser holds through their roles (an Administrator holds them all); it never lists a core permission or another module's, and it is `[]` for a module without `permissions`. `resident` is true when the presser is an active resident. For someone not registered or not active, `permissions` is `[]` and `resident` is `false`. Anyone can press a button that reached them, so the module must check `permissions` itself before it does or tells anything privileged on a press. With `stock.read`, `premises` are the premises the presser (an active resident) lives in, as at the press: `[{id, status}]`, `status` the code of their residency status there (`owner`, `tenant`, …; a checked power of attorney makes it the owner's); `[]` for someone not registered or with no premise |
| `bus:fields.changed` | additional field values of a record changed (in the panel, by an import, by MCP or by a module, this one too); `publisher` is `core`. Needs at least one field in `fields` | payload `{"entity", "id", "fields", "premise", "by_module"?}`: `entity` is `ownership`, `id` the record's id, `fields` the codes that changed (never the values: read the ones you may with `fields.get`), `premise` the record's premise id, `by_module` the module that wrote them |
| `webhook:<name>` | an outside system called the webhook | `{"body", "service": {"id", "name"}}`: `body` matches the webhook's schema; `service` is the service account that called |

A schedule fires once per matching minute. A minute missed while the server was down is caught up within
an hour, once (the latest one); a new schedule starts from the minute it was installed. An admin can also
run a schedule at once with **Run now** on the module's page, to check it without waiting: that event's
`data` also has `"manual": true`. A module that posts only at its time (once a day) should post on a
manual run too, so the admin sees the message.

Delivery is at least once: an event can come twice, so make handlers idempotent (keep what you handled in
`kv`, with a TTL: see "Keeping state in kv"). A failed run (an exception, a timeout) is retried after 5 s, 30 s and 2 min, then dropped. Ten failed
runs in a row pause the module and tell the admins. A module never gets `data.changed` for its own items.
Events passed from module to module more than 8 times are stopped as a loop.

## Host API (`homelander`)

Every call is synchronous and throws `homelander.HomelanderError` (with `.code`: `forbidden`, `invalid`,
`not_found`, `too_large`, `too_many`, `loop`) when refused.

| Call | Does |
|---|---|
| `data.get(key)` | an item: `{key, kind, type, value, description, updated_at}` for a value, `{…, columns, row_count}` for a table; `null` when missing |
| `data.set(key, value, {type?, description?})` | writes a value under the module's prefix, creating it; a new item's type is guessed from the value (text, number, bool, json) unless `type` says it (`text`, `localized_text`, `number`, `bool`, `json`, `url`, `phone`, `image`) |
| `table.rows(key, filter?, limit?)` | rows `[{id, cells}]`, `filter` = `{column: value}` (equal), limit 1–1000 (default 100) |
| `table.upsert(key, rows, {columns?, description?})` | adds rows (`{cells}`) or changes them (`{id, cells}`); `columns: [{name, label?, type}]` creates the table or changes its columns; returns the ids |
| `table.delete(key, ids)` | removes rows |
| `kv.get(key)` / `kv.set(key, value, ttlSeconds?)` | the module's private state, not in the data space; `null` deletes. A key is 1–200 letters, digits and `_ . : -`. **Without `ttlSeconds` the key is kept forever**, and every `set` sets the TTL anew (a `set` without it makes a key that had one permanent). Admins see it in the module's Data tab, `module_kv` reads it. Sizes and TTL: see Limits; how to keep it: see "Keeping state in kv" |
| `kv.list({prefix?, after?, limit?})` | the module's own keys that have not expired, in key order, without values: `{keys: [{key, size, expires_at?, updated_at?}], next}`; `size` is the bytes of the value's JSON, `expires_at` is missing for a key kept forever; `next` is the key to pass as `after` for the next page, `null` on the last one; `limit` 1–500 (default 100). Read a value with `kv.get` |
| `settings.get()` | the settings |
| `modules.call("<code>.<method>", input)` | asks another module to do something now and returns its answer; the method must be in the manifest's `calls`. See "Calling another module" |
| `bus.publish(topic, payload)` | an event for the modules listening to it; checked against the topic's schema; returns `{delivered}` |
| `msg.send(destination, text, {buttons?, silent?, pin?, files?, reply_to?})` | posts `text` (≤ 4000 characters, plain) through the bot's outbox to a chat or forum topic, or to everyone carrying a label: its accepted chats and topics and the people an admin gave it (privately; the module never learns who); `destination` must be the value of one of the module's `destination` settings (`"chat:<id>"` or `"chat:<id>:<topic>"`), of a `destinations` setting (one of its places, or a topic of a chosen chat), of its `label` settings (the label's id) or of its `labels` settings (a list of ids), which the admin chooses. A label that reaches nobody sends nothing, and the module's log says so. `reply_to` (a chat or topic only, not labels) is the id of a message there (`message` of `group.message` or `message:<name>`) this one answers; if that message is gone it is sent anyway. `buttons` are rows (≤ 8, ≤ 4 each) of `{text, url}` (https) or `{text, data}`: pressing one gives the module a `button` event with that `data` (≤ ~50 bytes). In **shadow mode** (every new module starts in it) the message goes to the admins privately, or to whoever carries the labels the admin chose for the module's shadow mode, saying where it would have gone. `silent: true` sends it without a notification (people see it, their phones stay quiet), such as a schedule posted at night. `pin: true` pins it in the chats it goes to (not in people's private chats, not in shadow mode), silently; the bot needs the right to pin messages there, and the "… pinned a message" line the chat shows is deleted when the bot may delete messages. Deleting a pinned message takes its pin off too. Returns `{queued, shadow, ref}`: keep `ref` (in `kv`) to edit or delete the message later. Needs `messages.send`; ≤ 10 per event, ≤ 120 an hour |
| `msg.send_premise(premise, text, {buttons?, statuses?, silent?, files?})` | writes privately to the active residents of a premise (an id from `stock.premises`, a `button` event's `premises`, `bus:questionnaire.response`, …) who use the bot; `statuses` limits it to residency status codes there (`["owner"]`; a checked power of attorney counts as the owner's). The core finds the people: the module never learns who they are or how many. `text`, `buttons` and `silent` as in `msg.send`. Nobody to reach: nothing is sent and the module's log says so. Each call is in the audit log as module → premise. In **shadow mode** the first 10 of a run go to the admins (or the shadow labels) naming the premise; the rest are only logged. Returns `{queued, shadow, ref}`: `queued` is whether anyone gets it; `msg.delete(ref)` takes it back. Throws `not_found` for a premise that does not exist. Needs `messages.private`; ≤ 200 per event, ≤ 1000 an hour |
| `msg.reply(text, {buttons?, silent?, files?})` | in a `button` event only: writes privately to the person who pressed, in the bot (they get it once they have started the bot). The module does not need to know who it is. In **shadow mode** it goes to the admins instead. Returns `{queued, shadow, ref}`. Needs `messages.private`; counts towards `msg.send`'s ≤ 10 per event and 120 an hour |
| `msg.dm(person, text, {buttons?, silent?, files?})` | writes privately, in the bot, to one person who holds one of the module's own permissions through a role: the people `people.with_permission` lists (a vote reminder to the board members who have not voted yet, a task to the person a `person` setting names). Anyone else, a plain resident or an Administrator only for being one, is refused with `not_a_holder`: to reach residents use `msg.send_premise`. Each call is in the audit log as module → person. In **shadow mode** the admins see the first 10 of a run, naming the person. Returns `{queued, shadow, ref}`; `queued` is false when the person has not started the bot. Needs `messages.private` and `people.read`; ≤ 200 per event, ≤ 1000 private messages an hour |
| `msg.delete(ref)` | deletes what one `msg.send`, `msg.send_premise`, `msg.dm` or `msg.reply` posted, everywhere it went: a message not sent yet is never sent, a sent one is deleted through the outbox. The messenger may refuse a message that is too old (Telegram: 48 hours; a channel also needs the bot's right to post); then it stays, and the module's log does not say so. A ref of another module, or older than 30 days, does nothing. Returns `{deleted}`; ≤ 10 per event. To replace a message so that it comes again (with a notification, at the bottom of the chat), delete the old one and send a new one; to change it where it is, use `msg.edit` |
| `msg.edit(ref, text, {buttons?})` | changes the text of what one `msg.send`, `msg.send_premise`, `msg.dm` or `msg.reply` posted, everywhere it went, in place: no new message and no notification. A message not sent yet goes out with the new text; a sent one is edited through the outbox. `buttons` replace the message's buttons: none removes them. In **shadow mode** the shadow message keeps its heading. A ref of another module, or older than 30 days, does nothing. Use it for an addition people need not be told about (tomorrow's schedule added to today's); for news they should notice, delete and send anew. Returns `{edited}`. Needs `messages.send` or `messages.private`; ≤ 10 per event, counts towards the 120 messages an hour |
| `msg.pin(ref)` / `msg.unpin(ref)` | pins what one `msg.send` posted, in every chat it went to (a message not sent yet is pinned once it is), or takes off every pin the module left in those chats. Silent, as all the bot's pins; people's private chats are left alone. The bot needs the right to pin messages. In **shadow mode** nothing is pinned or unpinned. Returns `{done, shadow}`. Needs `messages.send`; ≤ 10 per event |
| `msg.delete_group(chat, message)` | deletes a message in an accepted group, by the `chat` and `message` of a `group.message` event (anyone's message, such as a join notice), through the outbox, also in a muted chat. When the bot is not allowed to delete messages there (it is not an admin with that right) nothing is deleted and the module's log says so. The messenger may refuse an old message (Telegram: 48 hours). In **shadow mode** nothing is deleted; the log says what would have been. Returns `{deleted, shadow}`. Needs `messages.delete`; ≤ 10 per event, together with `msg.delete` |
| `chat.approve(chat, user)` / `chat.decline(chat, user)` | decides the pending request of `user` (a Homelander user id, as `chat.join_request` gives it) to join `chat` (an accepted chat's id). When the messenger refuses (no pending request, the bot lacks the right to invite users) nothing changes and the module's log says why. In **shadow mode** nothing is decided; the log says what would have been. Returns `{done, shadow?, reason?}`: `reason` is `no_account` (the user has no account in that chat's messenger) or `refused`. Needs `members.admit`; ≤ 10 per event together with `chat.invite` |
| `chat.invite(chat, user)` | gives an active user a personal invite link into `chat`: it works for one person and for 7 days. The core makes the link and sends it to the person privately, in its own words in their language, with a "Join" button: the module never writes to a person itself. In **shadow mode** nothing is sent; the log says what would have been. Returns `{sent, shadow?, reason?}`: `reason` is `not_active`, `no_account`, `already_member` (they are in the chat already: no link is sent) or `refused` (the bot lacks the right to invite users; the log says so). Counts towards the 120 messages an hour. Needs `members.admit`; ≤ 10 per event together with `chat.approve` and `chat.decline` |
| `chat.remove(chat, user)` | takes `user` (a Homelander user id) out of `chat` (an accepted group) without a ban: they can come back by an invite link. Admins and operators are never removed. Each removal is in the audit log. In **shadow mode** nothing happens; the log says what would have. Returns `{removed, shadow?, reason?}`: `reason` is `no_account` (no account in that chat's messenger), `not_member` (not in the chat), `staff` (an admin or operator) or `refused` (the bot lacks the right to ban users; the log says so). Needs `members.remove`; ≤ 10 per event together with `chat.approve`, `chat.decline` and `chat.invite` |
| `msg.tag_members(chat, message, templates, opts?)` | gives a member tag (Telegram: a label of ≤ 16 characters, no emoji, by a regular member's name) to the author of the `group.message` being handled (its `chat` and `message`) or, for `member_joined`, to the people who joined. `templates` maps a residency status code (`status_list`) to a template with `{{entrance}}` (entrance number), `{{premise}}` (premise number), `{{status}}` (the status's name) and `{{house}}`; an empty or missing template means no tag for that status. The core finds the person, never telling the module: a registered resident whose registration is approved, with a residency whose status has a template. `opts` (optional): `pick` chooses the premise of a person with several — `"first"` (default: the one added first) or `"status"` (by the statuses' order, then the one added first); `update: true` also **replaces a tag this module set before** when the tag it gives now differs (the person's premise or status changed). **A tag someone else set is never changed or removed** (the core remembers which tag it set for the module and checks the member's tag right before replacing it), admins are never tagged, and nothing is set when the person is not registered, has no such status or the tag is too long; the module's log says why, never who. Through the outbox, also in a muted chat. In **shadow mode** nothing is set: the shadow recipients are told who would get which tag. In `module_test` nobody is tagged (a test event has no author). Returns `{tagged, shadow}`. Needs `messages.tag`; ≤ 10 members per event |
| `msg.tag_user(chat, user, templates, opts?)` | the same tag for one person in any event: `user` is a Homelander user id (as `bus:user.activated` or `bus:user.premises_changed` gives it), `chat` an accepted group. Same templates, `opts` and rules as `msg.tag_members`; a person who is not in the group gets nothing. Returns `{tagged, shadow, reason?}`: `reason` is `not_active`, `no_account` (no account in that chat's messenger) or `no_tag` (no premise, no template for their status, a bad tag; the log says which). In `module_test` nothing is set. Needs `messages.tag`; ≤ 10 per event together with `msg.tag_members` |
| `stock.houses()` | the community's houses (archived ones left out): `[{id, name, address, kind, entrances: [{id, number, name}]}]`. Premises of the whole community (a hall, a boiler room) have house `0`. Needs `stock.read` |
| `stock.premise(id, locale?)` | one premise, or `null` when there is none: `{id, house, house_name, entrance, entrance_number, entrance_name, floor, number, type, label, area_total, area_living, rooms}`. `entrance` is the entrance's id (`null`: none); `type` is `apartment`, `nonresidential`, `technical`, `parking` or `storage`; `label` is the premise as people say it ("Apt 45"), in `locale` (`"en"`, `"uk"`, …) or the site's language; areas are in m², `null` when not known. Never who lives there or how many. Needs `stock.read` |
| `stock.premises(filter?, limit?)` | premises in the stock's order, archived houses left out: `{premises: [as stock.premise], total}`. `filter`: `{house?, entrance?, type?, floor?, number?, offset?, locale?}`: `house` an id (`0`: the community's own), `entrance` an entrance id (`0`: none), `number` exactly this number (case and spaces ignored), `offset` to page. `limit` 1–1000 (default 100). Needs `stock.read` |
| `fields.list()` | the fields the manifest names that exist and are not archived: `[{code, entity, names, type, options, rules, writable}]`; `type` is `text`, `number`, `date`, `yes_no`, `single`, `multiple`, `phone`, `email` or `url`, `options` `[{id, names}]` for `single` and `multiple`. Needs `fields` |
| `fields.get(entity, id)` | the values of one record the module may read, by code: `{"property_no": "2892570380000"}`; a field without a value is left out. `entity` is `"ownership"` (an id from `fields.find` or `bus:fields.changed`). A number is a number, `yes_no` true/false, `multiple` a list of option ids, the rest strings. Throws `not_found` for a record that does not exist. Needs `fields` |
| `fields.set(entity, id, values)` | changes values of one record: `{code: value}`, `null` clears one; only fields in `fields.write`. A text is kept as written (leading zeros and long digit strings stay), a phone is stored in international form. A value the field refuses throws `invalid` (the message says which field and why: `pattern`, `taken`, `unknown_option`, `out_of_range`, `too_long`, `required`); nothing is written then. Returns the record's readable values. Needs `fields` |
| `fields.find(code, value)` | the records whose field has exactly this value: `[{id, premise}]` (`premise` the ownership record's premise id, for `stock.premise` or `msg.send_premise`). Needs `fields` |
| `property.ownerships(premise)` | every ownership record of a premise (rejected and ended ones too, as facts): `[{id, premise, owner, share, share_num, share_den, state, current, valid_from, valid_to, fields}]`. `owner` is the owner card's id (the same id on another record is the same owner), never a name; `state` is `pending`, `verified` or `rejected`; `current` is true for a record that stands today (not rejected, not ended); dates are `YYYY-MM-DD`, `valid_to` `null` while open; `fields` the values of the fields the module may read (as `fields.get`). Throws `not_found` for a premise that does not exist, `module_disabled` while the Property module is off. Needs `property.read` |
| `vehicles.normalize(plate)` | the plate in the one form the core matches: upper case, no spaces or separators, Cyrillic and Greek letters that look Latin read as Latin, other letters kept. Returns `{plate_norm, valid}` (`valid`: 2–16 letters and digits). Needs nothing |
| `vehicles.lookup(plate)` | who registered a plate: `{registered, plate_norm, owners: [{user, vehicle, premises}]}`: `user` a Homelander user id, `vehicle` the car's id, `premises` the ids of their premises. Never names or phones. Every lookup is in the audit log. Throws `module_disabled` while the Vehicles module is off, `invalid` for something that is not a plate. Needs `vehicles.read` |
| `vehicles.call(plate, reason, note?)` | calls every owner of the plate, as a resident's call does: they get the call in the bot and the cabinet with their buttons, and see the module's name as who calls. `reason` is `blocking`, `touched`, `lights`, `alarm` or `other` (`other` needs `note`, ≤ 200 characters). The community's limits count the module's calls (per hour, per day, the same plate again). Answers come as `bus:vehicle.call`. In **shadow mode** nothing is sent; the log says what would have been. In `module_test` nothing is sent and it returns `{called, test: true, owners}` (whom it would reach). Returns `{called: true, call, owners}`, or `{called: false, reason}` with `reason` `not_registered` or `limited`. Needs `vehicles.call` |
| `requests.create({category, urgency?, title, text?, place?, key?})` | opens a request on the module's behalf, as a dispatcher would: the category's team or the dispatchers are told as its setup says. `category` an id the manifest names; `urgency` an id (default: the category's); `title` ≤ 120 characters; `text` a public first comment; `place` `{premise}`, `{entrance}` or `{house}` with an id from `stock.*`, and `text` for a spot ("roof"); without an id the whole community. `key` (`[A-Za-z0-9_.:-]`, ≤ 100) names what it is about, `"lift:3"`: while a request with it is open, that one is returned with `created: false`, so a signal that repeats opens nothing twice. Returns `{id, number, created}`. ≤ 200 a day. In **shadow mode** nothing is opened: `{created: false, shadow: true}` and a line in the log. In `module_test` it is recorded and undone. Throws `module_disabled` while the Requests module is off. Needs `requests.categories` |
| `requests.comment(id, text, {public?})` | adds a comment by the module: for the team only, or with `public: true` for the resident too (they hear it in the bot). ≤ 20 comments and steps per event. Needs the request's category in `requests.categories` |
| `requests.transition(id, edge, {text?})` | takes an edge of the request's process that names `module` in its `who` (see `requests_process_get`); an edge that asks for one text gets `text`, one that asks for more can't be taken. Returns `{state, open}`. Throws `conflict` when the request is not on that step, `forbidden` when the edge is not for modules |
| `requests.get(id or key)` | a request, or `null`: `{id, number, title, category, urgency, process, state, open, own, place, created_at, closed_at, comments: [{by, text, at}]}`: `place` ids, `own` whether this module opened it, `comments` the public ones (`by` is `person` or `module`). A string is a `key` of `requests.create`: the module's own open request with it. Its own requests need `requests.categories`, any other `requests.read` |
| `pages.badge(page, count)` | the number on one of the module's own pages' menu item (admin panel, cabinet), like the counts next to the panel's own items: the module decides what it counts and calls this whenever that changes (on the event that changed it, or on a schedule). One number for everyone who may open the page; `0` or `null` removes it. `count` a whole number 0–99999. Returns `{page, badge}`. Needs no manifest key |
| `files.get(id)` | one of the module's files (see "Files"): `{id, name, kind, type, size, uploadedBy?, uploadedAt}` (`kind` `image` or `pdf`, `uploadedBy` a user id), or `null` when it is not (any more) a file of the module. Needs no manifest key |
| `files.list({offset?, limit?})` | the module's files, newest first: `{items: [as files.get], total}`; `limit` 1–100 (default 100). Uploads no form took yet are not among them |
| `files.delete(id)` | deletes a file of the module: its bytes and backup copy go, the audit log keeps that it was. Returns `{deleted}` (false when it was not one). Delete what the module no longer refers to (a withdrawn question's invoice); nothing else deletes a file the module took |
| `people.with_permission(key)` | the people who hold the module's own permission `key` through a role (not the Residents role, not Administrators just for being one), active, sorted by name: `[{id, name}]`, at most 500. Use it instead of a list of names in a setting: "the board" is whoever has the role. Needs `people.read` |
| `people.get(id)` | an active person: `{id, name, permissions}` (`permissions`: their keys among the module's own), or `null`. Needs `people.read` |
| `http.fetch(url or {url, method?, headers?, body?, timeout?})` | one HTTPS request to a host in the manifest's `http`; `method` GET (default), HEAD, POST, PUT, PATCH, DELETE; `body` a string or JSON; `timeout` seconds ≤ 10. Returns `{status, headers, body, json?}` (`json` when the answer is JSON; ≤ 512 KiB). Only public addresses (or local network ones as above), redirects only to listed hosts, ≤ 5 per event; its time does not count against the run's 2 seconds. A network error throws `http_failed` or `timeout` |
| `http.send({url, method?, headers?, body?, sign?})` | an outgoing webhook: tells another system that something happened. Same hosts, headers and body as `http.fetch`; `method` POST (default), PUT, PATCH, DELETE or GET. It is queued in the run's transaction, so it leaves only when the run succeeds, and the module does not wait for it: the core sends it after the run and tries again after 1 min, 5 min, 30 min and 2 h when the other side fails (a network error, 408, 425, 429, 5xx); any other non-2xx answer is not retried. How each attempt went is in the module's log. `sign` names a `secret` setting: the request then carries `X-Homelander-Timestamp` (unix seconds) and `X-Homelander-Signature: sha256=<hex HMAC-SHA256 of "<timestamp>.<body>" keyed with the secret>`; every request carries `X-Homelander-Delivery` (the same on retries, for the receiver to drop duplicates). In **shadow mode** it is logged, not sent. Returns `{queued, id?, shadow?}`; ≤ 10 per event, ≤ 1000 waiting per module |
| `log(level, message, attrs?)` | the module's log (`debug`, `info`, `warn`, `error`); `console.log` etc. also write there |
| `metric(name, value, labels?)` | a metric `module_<code>_<name>`: a name ending in `_total` is a counter (add `value`), any other a gauge (set to `value`); ≤ 20 names, 50 label sets each, 5 labels |
| `now()` | the time, RFC 3339 (fake in tests) |
| `random()` | a number in [0, 1) (fixed in tests) |

Data the module creates is visible to admins only until an admin makes it more visible. Writes of one run
are one transaction: when the run fails, none of them stays.

There is no `fetch` other than `http.fetch`, no timers (`setTimeout`: use a `schedule:` event), no file
system. Everything runs in a QuickJS sandbox.

### Keeping state in kv

`kv` is for the module's own working state: where it stopped, what it already handled, the `ref` of a
message it sent, a cache. Data that admins, residents, the site or other modules should see goes in the data
space (`<code>.*`, a table per kind of record), and what the core already keeps (premises, owners and shares,
people, fields) is read from the core, never copied into kv.

- **A key without a TTL is kept forever**: until the module deletes it (`kv.set(key, null)`) or the module
  is removed. An upgrade keeps every key. Give a TTL (up to a year) to every key that is not a fixed piece
  of state.
- **Know the kind of every key** and say it in the plan:
  - *state*, a fixed set of names (`cursor`, `last_sent`): no TTL, overwritten in place;
  - *markers per event or item handled* (dedup, "already sent", "already imported"): always a TTL, longer
    than redelivery (retries end within minutes; 7 days is plenty). A key per event without a TTL grows with
    every event until `kv.set` is refused with `too_many`, and the module stops working;
  - *caches*: a TTL as long as the data stays fresh;
  - *one key per item* (a premise, a request, a person): under a prefix (`req.<id>`); delete it when the item
    goes away, or give it a TTL and renew it while the item lives.
- **Every `kv.set` sets the TTL anew.** A `set` without `ttlSeconds` makes the key permanent, even if it had a
  TTL: write such a key with its TTL every time.
- **Name keys by kind with a prefix** (`seen.<id>`, `ref.<poll>`), so `kv.list({prefix})` finds them and
  the admin understands the Data tab. Do not put names, phones or other personal data in keys.
- **Clean up after yourself.** In the `upgrade` event, delete the keys the new version no longer uses, and
  give a TTL to per-event keys an earlier version wrote without one:

  ```js
  if (event.type === "upgrade") {
    homelander.kv.set("init", null); // no longer used
    for (let after = ""; after !== null; ) {
      const page = homelander.kv.list({prefix: "seen.", after});
      for (const k of page.keys) {
        if (!k.expires_at) homelander.kv.set(k.key, homelander.kv.get(k.key), 7 * 24 * 3600);
      }
      after = page.next;
    }
  }
  ```
- **Size**: a value that holds the whole community (every premise, every person) grows with it until
  `kv.set` is refused with `too_large`: split it per item or per bucket. Check `module_test`'s `kv` for
  sizes and TTLs, and `module_kv` for an installed module.

### Actions at a QR code

An action can also hang at a door: an admin (or `doorbell_point_save`) adds it to a place with a QR code, and a resident adds
it to the code on their own flat's door. The module declares nothing for it. Whoever scans the code is offered the action when
they may use it: by the permission, or by a guest pass (a guest whose phone the pass names needs no link, only the scan). When
the action is marked as letting a visitor in, residents also get it as a button on a ring from that place, and the visitor is
told it is open when the module answers `ok`.

The event then has `point`: `{"id", "kind", "title", "house"?, "entrance"?, "premise"?}`. `kind` is `entrance`, `house`, `community`
(a place with a name of its own, such as a barrier) or `premise` (a flat's own door); the others are ids of the housing stock. So
one "Open" action can serve every door: choose the lock by `point`.

- `point` is absent when the action is called from `/services` or the cabinet. An action that needs a place answers
  `{ok: false, text: "Scan the code at the door"}` then.
- A scan does not prove that the person stands there: anyone may keep a photo of the code or the bot's menu. The right to
  open is the permission or the pass, never the scan.
- At a flat's own door (`kind: "premise"`) the core offers the action only to the flat's residents and the guests they gave a
  pass. Everywhere else, whoever holds the permission may use it at any point it is on: check `point` if entrances differ.
- Answer `ok: false` when the lock did not answer: the ring then stays open and the resident can try again.

### Calling another module

Publish an event to tell whoever cares; call a method when you need one module to do something and need its answer.

The module that does the work declares the method and answers a `method:<name>` event (not listed in `events`), whose
`data` is `{"call", "from", "input"}`: the call's number, the calling module's code and the input, already checked:

```js
// manifest: "methods": [{"name": "open", "input": {"reason": "string"}, "output": {"opened": "bool"}}]
export function on_event(event) {
  if (event.type === "method:open") {
    if (homelander.settings.get().locked) return {refuse: "locked for the night"};
    homelander.http.send({url: "http://192.168.1.20/open", method: "POST", body: {id: event.data.call}});
    return {opened: true};
  }
}
```

It returns an object of its `output` (nothing for an empty one), or `{"refuse": "why"}`, which is an answer too: what
it wrote stays. The caller:

```js
// manifest: "calls": ["barrier.open"]
try {
  const { opened } = homelander.modules.call("barrier.open", {reason: "battery is low"});
} catch (e) {
  if (e.code !== "refused") throw e; // e.message is why
}
```

`e.code` is `refused` (the method said no), `failed` (it broke; its own log says why), `timeout`, `unavailable` (the
module is missing, turned off, paused, or has no such method), `invalid` (the input does not match), `loop` (the module
is already in this chain of calls), `limit`, `forbidden` (not in `calls`) or `shadow` (see below).

- **One transaction.** A failed method leaves nothing it wrote; the caller decides what to do next. If the caller fails
  afterwards, what the method wrote is undone too, and the retry calls it again.
- **`event.data.call` stays the same when the event is retried** (it counts the calls of that method in the run, so make
  them in the same order). For something physical, prefer `http.send`, which goes out only once everything is saved; or
  pass the number to the device, so it does not act twice. `kv` cannot remember it across a failure: it is undone too.
- **Shadow mode.** A module in shadow mode calls for a dry run: the method's writes, messages and events are undone, and
  a request that could act (anything but GET or HEAD, and any request to the local network) is not sent. If the method
  cannot finish without it, the caller gets `shadow`. A failed call never pauses the called module.
- A module that may see something about people passes it on with what its methods return: return only what the caller
  needs. The admin is warned about it before installing.
- `module_trace` shows each call as a step under its caller; `module_map` shows who calls whom, before anything runs.

## Messages people hand over

`group.message` never says who wrote a message or what it replied to, and private messages to the bot never reach a
module. When a person should be able to give the module one particular message, declare a message action:

```json
"message_actions": [{"name": "question", "title": {"en": "Question to the board"}, "permission": "propose",
                     "accept": ["text", "image", "pdf"], "command": "vote", "chats": "work_chats"}],
"settings": {"fields": [{"key": "work_chats", "type": "destinations", "label": {"en": "Work chats"}}]}
```

- `name` as an action's; `title` ≤ 40 characters (it is a button); optional `description`; `permission` one of the
  module's own, required; `accept` any of `text`, `image`, `pdf` (default all three).
- **Forwarding.** Anyone who holds the permission forwards a message (or several, or sends a photo or PDF) to the
  bot in private. The bot asks "What should I do with this?" with a button per message action the person may use, of
  every module. This works for every message action; no setting is needed. Do not build an entrance of your own.
- **Command.** With `command` (`[a-z][a-z0-9_]*` ≤ 32) the person may instead reply to a message in a group with
  `/vote`, optionally with words after it. It works only in the chats an admin chose in the `destinations` setting
  named by `chats` (both are required together); while none is chosen, nowhere. Not one of the bot's own commands or
  the penalties' (`warn`, `mute`, `media`, `del`, `purge`, `kick`, `ban`, `lift`), not another installed module's
  (`taken`). Without a reply the command takes the text after it and the file it came with.

The core checks the permission before it reads anything of the message, then the module gets **that one message**:

| `message:<name>` data | |
|---|---|
| `action`, `via` | the action's name; `forward` or `command` |
| `request` | a unique id of this handing over: a ready key for what you make of it |
| `user`, `permissions`, `resident`, `locale`, `premises?` | who handed it over, as in `action:<name>` |
| `text` | the message's text or caption (several forwarded together: joined by an empty line); `""` when there is none |
| `files` | its photos and PDFs, as `files.get` describes them: already uploads among the module's files |
| `args` | the words after the command |
| `messages` | how many messages were forwarded together (≤ 20) |
| `author` | the user id of who first wrote it, only with `people.read` and only when they hold one of the module's own permissions through a role; otherwise `null`. Never a name: do not write "from someone unknown", ask in the form |
| `at` | when it was first written |
| `place`, `message` | for a command: where it was given, ready for `msg.send`, and the id of the message there it is about; `null` for a forward, and in a chat where the bot may not write (muted): then answer without posting |

**Return the answer** as for an action: `{text, ok?, buttons?}` or a string. The person who handed it over reads it in
private, also after a command in a group; what the chat should see, post there with `msg.send(e.data.place, …,
{reply_to: e.data.message})`. The best answer is usually a button with the module's own form, prefilled, so the person
checks before anything is created:

```js
if (e.type === "message:question") {
  return {text: "Check the question and send it.", buttons: [{label: "New question", form: "question",
    values: {title: e.data.text.slice(0, 200), docs: e.data.files.map((f) => f.id)}}]};
}
```

Files: when the module accepts the message (`ok` is not false) they are its files, except those it prefilled into a
form of its answer: they become the module's with that form, or are deleted after a day. A file the core does not
keep (Word, Excel, video, more than 10 MB) is left out and the person is told which.

Every message handed over is in the audit log and among the module's last calls; the admin can switch a message action
off (alone, or with all the actions). What to tell the admin: a new chat starts muted; Telegram gives the bot only
**one** file of an album a command replies to (forward the album to hand over all of it); a bot that is not an admin
of the group sees `/vote@bot_name` always, but a bare `/vote` surely only with privacy mode off in BotFather; an
admin who posts anonymously cannot use the command.

## Pages and forms

A module may have **pages** of its own: a menu item in the admin panel, the cabinet and the bot for the people whose
roles hold the page's permission. The module never brings HTML: it answers with **blocks** from a fixed catalog,
and Homelander draws them on every surface in its own look (the bot as one message with buttons).

```json
"pages": [{"name": "journal", "title": {"en": "Board decisions"}, "icon": "gavel", "permission": "journal.read",
           "surfaces": ["admin", "cabinet", "bot"], "admin_group": "affairs", "card": true, "command": "board"}],
"forms": [{"name": "question", "title": {"en": "New question"}, "permission": "vote", "submit": {"en": "Put to the vote"},
           "fields": [{"key": "title", "type": "text", "label": {"en": "Question"}, "required": true},
                      {"key": "due", "type": "datetime", "label": {"en": "Vote until"}},
                      {"key": "reporter", "type": "person", "permission": "vote", "label": {"en": "Reporter"}}]}],
"people": {"read": true}
```

- `pages` (≤ 10): `name` `[a-z][a-z0-9_]*` ≤ 24; `title` by language ≤ 60; `icon` any name of the Tabler Icons
  outline set (about 5,500: `gavel`, `file-text`, `users`, `calendar-event`, `bulb`, … as on tabler.io/icons);
  `parent` another page of the module this one belongs under (one level): menus leave the sub-page out while its
  parent is there, and its crumbs lead back to the parent; `permission` one of the module's
  own; `surfaces` any of `admin` (staff only), `cabinet`, `bot`, `overview` (staff only: a card on the panel's
  Overview, see below), and the record cards `premise`, `owner`, `person` (staff only: a section on that card in
  the panel, see below); `admin_group` the panel's menu group:
  `residents`, `buildings`, `communication` or `affairs` (default); `card: true` (with `cabinet`) also shows
  the page's short form on the cabinet home; `command` (a page with `bot`) its own command in the bot's menu,
  `[a-z][a-z0-9_]*` ≤ 32, default the page's `name`: only the people who may open the page see it, and it answers
  with the page. Not one of the bot's own (`start`, `cabinet`, `rules`, `penalties`, `polls`, `privacy`,
  `projects`, `car`, `services`, `metrics`, `help`, `settings`, `register`, `menu`, `stop`, `cancel`), not another
  installed module's page command (`taken`). Pick a short word people will type: `board`, `meters`.
- `forms` (≤ 20): `name`, `title`, `permission`, optional `submit` (the button's text), `fields` (≤ 30) of the
  settings' types except `secret`, `destination`, `destinations`, `data_key` and `schedule`.
- `people.read: true` allows `people.*` and `person` fields.

**Files** (`files` fields). A person attaches photos (JPEG, PNG, WebP) and PDFs, ≤ 10 MB each, in the panel, the
cabinet or the bot's Mini App (a form opened from the bot): each is uploaded at once into the core's file store, as a
file of the module, and the form sends its id. `form:<form>` gets the ids in `values`; when the module accepts the form
(`ok` is not false) its uploads become its files; an upload no form took is deleted after a day. The handler may
already send the form's own uploads in its messages (`msg.dm(member, "Vote", {files: e.data.values.docs})` straight
from `form:question`, no wait for a later run): a file it sends becomes the module's even when it then refuses the form. A form prefilled with
`values` showing ids the module keeps shows those files again. Keep the ids in your own data (a question's
`files: [12, 13]`). Show them on pages (`image`/`gallery` take `{file: <id>}` for a photo; the `files` block lists
any), send them with a message (`files` in `msg.send`, `msg.dm`, `msg.send_premise`, `msg.reply`: ≤ 10; one file and a
text ≤ 1024 characters go as one message, the file with the text as its caption and the buttons under it, which is
what a vote on an invoice wants; otherwise each file goes first and the text with the buttons after them, since
Telegram puts no buttons under an album; `msg.edit` changes the caption, `msg.delete` takes all of them back), read
them (`files.get`, `files.list`) and delete them (`files.delete`). The core only ever lets a module name its own files;
a link to a file is signed for the person a page was drawn for, opens for about an hour and every opening is in the
audit log. Files are backed up and encrypted at rest like the community's documents. Admins see a module's files with
the MCP tool `module_files`. Limits: see Limits.

**Events** (the module does not list them in `events`; each answers at once, like an action):

| `type` | When | `data` | Return |
|---|---|---|---|
| `view:<page>` | someone opens the page (or its card) | `{page, arg, surface, user, permissions, resident, locale, premises?, record?}`; `surface` `admin`, `cabinet`, `bot`, `card`, `overview`, `premise`, `owner` or `person`; `record` `{kind, id}` on a record card | the page markup (below) or the array of blocks |
| `call:<page>` | a `call` button on the page was pressed | `{page, call, arg, …as view}` | `{ok?, text?, goto?: {page?, arg}}` or a string |
| `form:<form>` | someone sent the form | `{form, values, arg, …as view}`; `values` already checked against the fields | `{ok?, text?, errors?: {field: "why"}, goto?}` or a string |

The core checks the page's (or form's) permission before every one of them, and refuses everyone else; `permissions`
lets the module check finer rights itself (only the chair may close a question). `arg` (≤ 200 bytes) is whatever a
button, a tab or the pager gave: an id, a filter, a page number. Every call and form is in the audit log. Limits:
60 opens and 20 calls or forms a minute per person.

**A number on the menu item.** Like the panel's own items ("Requests 2"), a page's menu item may carry a number:
the module sets it with `homelander.pages.badge(page, count)` whenever what it counts changes (open questions after
`form:question`, unread readings on a schedule) and clears it with `0`. The core keeps it and only draws it, so an
open menu never runs the module; everyone who may open the page sees the same number.

**A card on the Overview.** A page with `overview` among its `surfaces` is drawn as a card on the panel's first page,
for staff who hold the page's permission. Answer `view:<page>` with a short form when `surface` is `overview`: one or
two `stats`, a small `chart`, what needs doing now; its `badge` shows in the header. With `admin` among the surfaces
too, the card links to the whole page; without it the page has no menu item. It runs every time an admin opens the
Overview, so read ready numbers from `kv` or the data space there rather than fetching them. Calls and forms work on
the card. Use it for what an admin should see each day, not to repeat a whole page.

**Sections on record cards.** A page with `premise`, `owner` or `person` among its `surfaces` is drawn as a section
of that card in the panel (a premise, an owner card, a person), for staff who hold the page's permission; on the
person card it is an item of the card's menu under "Modules". It has no menu item of its own. Every event of it
(view, call, form) carries `record: {kind, id}`: `kind` the card (`premise`, `owner`, `person`), `id` its id. That
is all the module learns of the record: it reads the rest itself as far as its manifest allows (`stock.premise`,
`property.ownerships`, `fields.get`), never names or phones from the card. The section's `badge` shows in its
header: put the count that matters there ("Mismatches: 1"). Use it for what one community needs on a card (a
register check, meter readings, a gate pass), rather than asking for a change in the core. An answer outside the catalog, an error or a timeout shows "it
didn't work" and goes to the log, with the reason.

### Page markup

A page is a tree: **containers** hold other blocks, **components** show things. The module never brings CSS or HTML;
look comes from a few **tokens**, so every page fits the panel, the cabinet, the phone, the dark theme and the bot.

`view:<page>` answers `{title?, subtitle?, badge?: {text, tone?}, crumbs?, actions?, menu?, blocks: […]}`:

- `crumbs` (≤ 6) `[{label, page?, arg?}]`: the way back, e.g. `[{"label": "Board"}, {"label": "Questions", "page":
  "journal"}, {"label": "No. 12"}]`; the last one is the page itself. Without them a sub-page shows the module and
  its parent. Don't make "◀ Back" buttons: crumbs are the back button (the bot gets a ◀ key from them).
- `actions` (≤ 4) buttons beside the title, `menu` (≤ 10) buttons under "⋯".

Limits: ≤ 60 blocks at the top, ≤ 400 blocks in all, nesting ≤ 6 deep, ≤ 256 KB.

**Containers**

| `type` | Fields |
|---|---|
| `section` | `title?`, `description?`, `icon?`, `badge?`, `actions?` (≤ 4), `collapsible?`, `collapsed?`, `variant?` (`card` default, `plain`, `subtle`), `tone?` (a coloured edge), `gap?`, `children` |
| `card` | `title`, `subtitle?`, `icon?`, `badge?`, `image?`, `open?`, `actions?` (≤ 4), `gap?`, `children?` |
| `grid` | `cols` (1–4; a phone shows one), `gap?`, `children` |
| `row` | `align?`, `gap?`, `children` side by side (they wrap on a phone) |
| `split` | `children` (main, ⅔) and `aside` (⅓): the aside goes under the main part on a phone |
| `tabs` | `items: [{label, icon?, count?, children}]` (2–8): switched in place. Or the old way, `items: [{label, arg}]`, `active?`: each tab opens the page with its arg |

**Components**

| `type` | Fields |
|---|---|
| `heading` | `text`, `level?` (1–3), `icon?`, `align?` |
| `text` | `text` (≤ 4000): `**bold**`, `_italic_`, `[link](https://…)`; `size?`, `weight?`, `align?` |
| `notice` | `text`, `title?` |
| `badge` | `text` (≤ 40), `size?` |
| `stats` | `items: [{label, value, hint?, tone?}]` (≤ 8): big figures; `size?` |
| `fields` | `items: [{label, value, hint?, tone?, badge?, icon?}]` (≤ 30), `cols?` (1–4, default 2) |
| `table` | see below |
| `list` | `items: [{title, subtitle?, meta?, badge?, icon?, avatar?, open?, buttons?}]` (≤ 100): a list to tap through |
| `cards` | `items: [{title, subtitle?, text?, badge?, meta?, buttons?}]` (≤ 50) |
| `progress` | `label`, `value`, `max`, `text?` |
| `timeline` | `items: [{at: "YYYY-MM-DD[THH:MM]", title, text?, tone?}]` (≤ 50) |
| `chart` | `kind: "bar" \| "line"`, `points: [{label, value}]` (≤ 60), `title?`, `unit?` |
| `document` | `title?`, `text` (≤ 100,000): a protocol or a letter, with copy and print |
| `image` | `image`, `caption?`, `fit?` (`cover`, `contain`), `size?` (its height) |
| `gallery` | `items: [{image, text?}]` (≤ 30) |
| `files` | `items: [{file, text?}]` (≤ 30), `title?`: the module's files (see "Files"), each with its name, size and a link that opens it; a file that is gone shows as not available. In the bot, a key per file |
| `empty` | `text`, `title?`, `icon?`, `buttons?`: what to show when there is nothing yet |
| `buttons` | `buttons` (≤ 8) |
| `pager` | `prev?`, `next?` (the args of those pages), `text?` |
| `form` | `form` (a form's name), `arg?`, `values?`: the form drawn in the page |
| `divider` | |

**Table**: `columns: [{key, label, align?, width?, main?, hide?: "phone"}]` (≤ 8), `rows: [{id?, cells, open?,
buttons?, tone?}]` (≤ 200), `empty?`, `search?` (`true` or the placeholder: a search box over the rows), `select?:
{actions: [call buttons]}` (people tick rows; each action's call gets the ticked rows' `id`s, comma-separated, as
`arg`), `phone?` (`cards`, the default: each row a card titled by the `main` column; `scroll`). A cell is a text or
`{text, sub?, tone?, badge?: true, icon?, weight?, avatar?}`. A row with `open` is tapped as a whole: don't add an
"Open" button.

**Tokens**: `tone` `default`, `muted`, `info`, `success`, `warning`, `danger` (any block, badge, row, cell);
`size` `xs`–`xl` (text, badge, image, stats); `gap` `xs`–`xl` (containers, list, gallery); `weight` `normal`,
`bold` (text, cells); `align` `left`, `center`, `right` (text, heading, row, empty); `width` `xs`–`xl` (columns).
A token on a block that doesn't take it is refused.

**Links**: `open` is `{page, arg?}` (a page of this module) or `{url}` (`https://…` or a path of this site).

**Icons**: any name of the Tabler Icons outline set (`icon` on pages, sections, cards, headings, list entries,
fields, cells, tabs, empty). An unknown name is refused with the reason.

**Pictures**: `{asset: <id>}` or `{file: <id>}`, a photo among the module's own files (see "Files"); `avatar` may
add `text`, the letters shown without a picture. An asset must be in
an item the module may read (its own data or what `data.read` names), such as an `image` column of a table, and that
item's module must be on; otherwise the page shows an empty frame. Pictures from other sites are not allowed (they
would see who opens the page). The admin uploads a picture (`asset_upload`) and puts its id in such a table.

**In the bot** a page is one message: crumbs on top, sections as bold headers, tables and lists numbered with a key
per row (`1 ›`), every tab one after another, pictures as keys. What a chat can't hold (ticking rows, pictures, a
long document) gets a "🔎 Open in full" key: the whole page inside Telegram as a Mini App, with its calls and forms.

A recipe for a list with a detail page:

```json
{"title": "Questions", "actions": [{"label": "New question", "form": "question", "style": "primary"}],
 "blocks": [{"type": "table", "search": true,
   "columns": [{"key": "n", "label": "No.", "width": "xs"}, {"key": "q", "label": "Question", "main": true},
               {"key": "s", "label": "Status", "width": "md"}],
   "rows": [{"id": "12", "open": {"page": "question", "arg": "12"},
             "cells": {"n": "12", "q": {"text": "Roof repair", "sub": "until 20.12"},
                       "s": {"text": "voting", "badge": true, "tone": "info"}}}]}]}
```

and the detail page (`"parent": "journal"` in the manifest):

```json
{"title": "Roof repair", "badge": {"text": "voting", "tone": "info"},
 "crumbs": [{"label": "Board"}, {"label": "Questions", "page": "journal"}, {"label": "No. 12"}],
 "actions": [{"label": "Close", "call": "close", "arg": "12", "confirm": "Close the vote?"}],
 "blocks": [{"type": "split",
   "children": [{"type": "section", "title": "Votes", "icon": "users", "children": [{"type": "list", "items": [
     {"title": "Flat 3", "avatar": {"text": "F3"}, "badge": {"text": "for", "tone": "success"}}]}]}],
   "aside": [{"type": "card", "title": "Details", "icon": "info-circle", "children": [{"type": "fields", "cols": 1,
     "items": [{"label": "Until", "value": "20.12"}, {"label": "Quorum", "badge": {"text": "yes", "tone": "success"}}]}]}]}]}
```

A **button** (`{label, style?, confirm?, arg?}` plus exactly one of `page`, `call`, `form`, `url`; ≤ 3 in a row,
card or list entry): `page` opens one of the module's pages with `arg`; `call` sends `call:<page>` to this page;
`form` opens a form, prefilled with `values`; `url` is `https://…` or a path of this site. `style` is `default`,
`primary`, `danger` or `subtle`; `confirm` is the question asked first. In the bot a form opens inside Telegram.

An **action's answer** may also carry `buttons` (no `call`): where to go next, such as "Open the journal".

To keep data only some people see (a journal only the chair reads), keep it in the module's own data (admins only)
and show it on a page guarded by that permission. When the community's **site** should show it too, the admin can
give the item **readers** (the same permission): then the site gets it only for them.

Test a page with `module_test`: `{"type": "view:journal", "data": {"page": "journal", "arg": "", "surface": "cabinet",
"user": 7, "permissions": ["journal.read"]}}`; the run's `page` shows the answer as the core accepted it (or why
not).

## Limits

Every limit the core enforces on a module, from the very constants its checks use. A write past a limit is refused
(`too_large`, `too_many`, `invalid`, `rate_limited`) and the run fails; design for the community's size, not for
today's test data. The core warns before that: `module_test` returns `kv` with the largest values and a warning for
any value or key count at half its limit or more, and an installed module's log gets a `warn` line when a value or
the key count passes 80% of its limit. Admins see the module's kv in its **Data** tab and you read it with
`module_kv`.

{{limits}}

## Testing with module_test

```json
{
  "code": "power",
  "start": "2026-12-04T10:00:00Z",
  "settings": {"min_minutes": 10},
  "events": [
    {"type": "install"},
    {"type": "bus:grid.state", "data": {"topic": "grid.state", "payload": {"on": false}, "publisher": "grid"}, "after": "5m"},
    {"type": "bus:grid.state", "data": {"topic": "grid.state", "payload": {"on": true}, "publisher": "grid"}, "after": "2h"}
  ]
}
```

- Each event runs at its time on a fake clock (`after` adds to the previous one); `now()` returns it and
  `kv` TTLs follow it.
- Reads see the real data space (within the manifest) plus what the module wrote in earlier events of the
  test; nothing is written for real. `kv` lives in memory for the test.
- `http` answers the module's requests in the test: `[{"url": "https://api.example.org/", "body": {…}}]`,
  matched by URL prefix (and `method` when given), with optional `status` and `headers`. An event may carry its own
  `http` answers, tried first: a site that answers differently later in the scenario (a schedule that changes). A GET without an
  answer goes out for real; other methods need one. Messages and `http.send` requests are recorded, never
  sent.
- An `action:<name>` event runs like any other; its run shows the `answer` the resident would see. Give it the data a
  call would: `{"type": "action:open", "data": {"action": "open", "user": 7, "surface": "bot", "request": "t1"}}`. Who may
  call it is the core's to check: the test does not.
- A `message:<name>` event is answered like an action. What you leave out is empty: `{"type": "message:question", "data":
  {"text": "Pay for the roof?", "user": 7, "permissions": ["propose"], "files": [{"id": 5, "name": "invoice.pdf", "kind": "pdf"}]}}`;
  give the same files in the test's `files` when the module sends them.
- A `button` or `action:<name>` test event may carry `permissions` (short keys) and `resident` to try both sides of
  a check: `{"type": "button", "data": {"data": "details", "user": 7, "permissions": ["boiler.view"], "resident": true}}`.
  Without them the event has `[]` and `false`.
- `files` gives the test files the module keeps: `"files": [{"id": 5, "name": "invoice.pdf", "kind": "pdf"}]`
  (`size` optional). `files.get`, `files.list` and `files` of messages see them; a `form:` event's `values` may name
  them. `files.delete` is recorded among the actions, never done.
- `stock.*` reads the real housing stock. A `button` event in a test carries whatever `premises` you give it:
  `{"type": "button", "data": {"data": "who", "user": 7, "premises": [{"id": 12, "status": "owner"}]}}`.
- The answer: `runs` (per event: `ok` or an error code with its message), `actions` (every write and
  publication the module asked for, with arguments), `log`, `metrics`, `memory_bytes`, and `kv`: the keys and
  bytes the module kept, its 5 largest values and `warnings` for what is at half a limit or more. A warning does
  not fail the test, but treat it as a design problem: a value holding every premise or person grows with the
  community until `kv.set` is refused. Test with the real stock (it is read for real) to see real sizes.
- `passed` is true when every event ran without an error. `module_propose` needs a passing test of the
  draft as it is now; saving the draft again drops the test.

## Example

```js
// power: keeps the building's power state and an outage log.
const STATE = "power.state";
const LOG = "power.outages";

export function on_event(event) {
  if (event.type === "install") {
    homelander.table.upsert(LOG, [], {
      columns: [{name: "from", type: "text"}, {name: "to", type: "text"}, {name: "minutes", type: "number"}],
      description: "Outages",
    });
    homelander.data.set(STATE, {on: true, since: homelander.now()}, {type: "json", description: "Power now"});
    return;
  }
  if (event.type === "bus:grid.state") {
    const on = event.data.payload.on;
    const was = homelander.data.get(STATE)?.value;
    if (was && was.on === on) return; // already handled (delivery is at least once)
    const now = homelander.now();
    if (!on) {
      homelander.data.set(STATE, {on: false, since: now});
    } else {
      const minutes = Math.round((Date.parse(now) - Date.parse(was.since)) / 60000);
      const {min_minutes} = homelander.settings.get();
      if (minutes >= min_minutes) {
        homelander.table.upsert(LOG, [{cells: {from: was.since, to: now, minutes}}]);
        homelander.metric("outages_total", 1);
      }
      homelander.data.set(STATE, {on: true, since: now});
    }
    homelander.bus.publish("power.state_changed", {on, since: now});
  }
}
```

### Fetching and posting

A module that checks a site every 30 minutes and posts to the chat the admin chose, every day at the time
they chose and whenever the answer changes. Manifest: `"events": ["install", "settings.changed",
"schedule:*/30 * * * *", "schedule:$daily_at"]`, `"messages": {"send": true}`, `"http": ["api.example.org"]`,
settings `to` (`destination`), `area` (`text`) and `daily_at` (`time`).

```js
export function on_event(e) {
  const s = homelander.settings.get();
  if (!s.to || !s.area) return; // not set up yet
  const r = homelander.http.fetch({url: "https://api.example.org/notices?area=" + encodeURIComponent(s.area), timeout: 8});
  if (r.status !== 200) throw new Error(`answered ${r.status}`); // retried later
  const text = describe(r.json);
  const before = homelander.kv.get("last");
  homelander.kv.set("last", text);
  homelander.data.set("notices.today", {area: s.area, text}, {type: "json"});
  if (e.type === "schedule:$daily_at" || (before !== null && before !== text)) {
    homelander.msg.send(s.to, text);
  }
}
```

### Letting residents into a closed group

A module that lets the community's active residents into a closed group: it approves their requests to
join, declines nobody (strangers wait for the group's admins) and sends a personal invite link to everyone
who becomes an active resident. Manifest: `"events": ["chat.join_request", "bus:user.activated"]`,
`"members": {"admit": true}`, setting `group` (`destination`, the group the admin chose). Tell the admin to
make the bot an admin of the group with the right to invite users, and to turn on "Approve new members".

```js
function group() {
  const s = homelander.settings.get();
  return s.group ? Number(s.group.split(":")[1]) : null; // "chat:<id>" or "chat:<id>:<topic>"
}

export function on_event(e) {
  const chat = group();
  if (chat === null) return; // not set up yet
  if (e.type === "chat.join_request") {
    if (e.data.chat !== chat || e.data.user === null) return;
    if (e.data.active && e.data.resident) homelander.chat.approve(chat, e.data.user);
    return;
  }
  if (e.type === "bus:user.activated" && e.data.payload.resident) {
    const key = "invited." + e.data.payload.user;
    if (homelander.kv.get(key)) return; // delivery is at least once
    const r = homelander.chat.invite(chat, e.data.payload.user);
    if (r.sent) homelander.kv.set(key, true, 7 * 24 * 3600);
  }
}
```
