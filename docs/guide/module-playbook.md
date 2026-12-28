# Module playbook

Ready recipes for modules communities have already built with their AI agents. Each one says what
problem it solves, gives a request you can paste to your agent, and lists what to check in the plan,
how to set it up and what tends to go wrong. How building a module works in general (connecting the
agent, the plan, the test, the proposal, shadow mode) is in [Build a module with an AI
agent](build-a-module.md); this page assumes you have read it.

A recipe is a starting point, not a module to install: your agent builds it for your community, in
your languages and with your settings, and you change whatever does not fit.

| Recipe | It uses | Good for |
|---|---|---|
| [Clean up join and leave notices](#join-cleaner) | `group.message`, deleting messages | Tidy house groups |
| [A schedule from a public site](#schedule-feed) | a schedule, `http.fetch`, replacing a message | Outage schedules, waste days, any feed that changes |
| [States from the building's systems](#telemetry) | a webhook, tables, a value for the site | Power inputs, lifts, pumps, meters |
| [A request when a lift stops](#lift-request) | another module's event, `requests.create` | Lifts, pumps, power: the dispatcher hears first |
| [Member tags from residency](#member-tags) | `group.message`, member tags | Seeing who is who in a big group |
| [Let residents into a closed group](#closed-group) | join requests, invite links | A residents-only group |
| [From registration to the group](resident-group.md) | invites, join requests, member tags in one module | The whole path of a new resident into the group |
| [Call the owner from a plate camera](#plate-camera) | a webhook, `vehicles.call` | A car standing in the way of the gate |
| [Staff-only controls](#staff-controls) | module permissions, an action, a button | A reset only the boiler room's staff may press |
| [Open a barrier by a QR code](#gate) | an action, a permission, `http.fetch`, `point` | Residents and expected guests open a barrier, a gate or a door |
| [A board's own pages](#board-pages) | pages, forms, people by permission | A journal and a new-question form only the board sees |
| [A vote from a chat message](#message-vote) | a message action, a command, buttons | An invoice in the work chat becomes a vote in one reply |
| [Weather forecast](build-a-module.md#steps) | a schedule, `http.fetch`, warnings | Morning forecast, frost and wind warnings |

## Clean up join and leave notices {#join-cleaner}

**Problem.** Every time someone joins or leaves a house group, the messenger posts a notice
("… joined the group"). In a big group they bury the real messages.

**Ask your agent:**

```text
Build a Homelander module that deletes "joined the group"
and "left the group" notices in our house groups.
Two settings: delete join notices (on), delete leave
notices (on). Read module_guide first and show me the
plan before you write code.
```

**The plan should say:**

- events: `group.message` only;
- permissions: `messages.delete`, and nothing else: no sites, no sending;
- settings: two switches (`bool`).

**The whole module** is a few lines; the agent writes something like this:

```js
export function on_event(e) {
  if (e.type !== "group.message") return;
  const kind = e.data.kind; // "member_joined", "member_left", "text", …
  if (kind !== "member_joined" && kind !== "member_left") return;
  const s = homelander.settings.get();
  if (kind === "member_joined" && !s.joins) return;
  if (kind === "member_left" && !s.leaves) return;
  const r = homelander.msg.delete_group(e.data.chat, e.data.message);
  if (r.deleted > 0) homelander.metric("deleted_total", 1, {kind});
}
```

**Set it up.** Make the bot an admin of each house group with the right to delete messages. Without
that right nothing is deleted, and the module's log says so. In shadow mode nothing is deleted
either: the log says what would have been, so switch shadow mode off once the log looks right.

**Watch out.** The module never learns who joined: the event carries only the chat, the message and
its kind. The messenger refuses to delete messages older than 48 hours, so it cleans only from the
moment it is installed.

## A schedule from a public site {#schedule-feed}

**Problem.** Some service publishes a schedule that matters to the building and changes now and
then: planned power or water outages from the grid operator, waste collection days, a district
heating plan. Residents want it in the chat every morning, and again when it changes, without anyone
copying it by hand.

**Ask your agent** (replace the source with yours):

```text
Build a Homelander module that posts our building's
planned outage schedule to the chats of the labels I
choose.
- The source: <the public API or JSON address of the
  schedule>, for <our group / area / address>.
- Every morning at the time I set, post today's
  schedule: when there is power and when there is not.
- When today's schedule changes, replace the message
  (delete the old one, post the new one). When
  tomorrow's schedule appears, post it once.
- The first run after install only learns the state
  and posts nothing. "Run now" posts today's schedule.
- Keep today's and tomorrow's schedule in the data
  space, so our site can show it.
- If the source does not answer, try again later and
  post nothing wrong.
Read module_guide first, show me the plan, and test a
normal day, a change, and the source not answering.
```

**The plan should say:**

- events: `install`, `upgrade`, `settings.changed` and a schedule often enough to catch changes
  (`schedule:*/15 * * * *`, every 15 minutes);
- sites: only the host of the source, in `http`;
- messages: `messages.send` to the `labels` setting you choose (a label reaches its chats and people);
- data: writes `<code>.today` and `<code>.tomorrow` (for the site), nothing else;
- settings: what identifies your area at the source (group, region, address code), the labels, the
  morning time.

**What makes it work well:**

- **Remember what was sent.** The module keeps, in its private `kv`, a fingerprint of the last
  schedule it posted and the `ref` that `msg.send` returned. Each check compares the new schedule to
  the fingerprint: same, nothing happens; different, `msg.delete(ref)` and a new `msg.send`. Events can
  come twice, so this also keeps it from posting twice.
- **One message, the current one.** In a quiet chat, keep only the latest schedule: delete the
  previous message whenever you post a new one (after midnight, when the schedule changes). Add
  tomorrow's schedule to today's message with `msg.edit(ref, text)` (no new message, no
  notification), and post at night with `{silent: true}` so nobody is woken up. `{pin: true}` keeps the
  current one pinned: deleting the old message takes its pin off, and the bot deletes the "pinned a
  message" line (give it the rights to pin and to delete messages).
- **The first run is quiet.** Right after install the module only learns where things stand.
  Otherwise every install and update would post.
- **Run now posts.** An event from **Run now** carries `"manual": true`: the module then posts today's
  schedule at once, so you can check it without waiting for the morning.
- **A bad answer throws.** When the source answers with an error, the module throws: the run changes
  nothing and is tried again after 5 s, 30 s and 2 min, and the next check comes anyway. It never
  posts an empty schedule because the source was down.
- **Time zone.** A schedule event runs in the server's time zone. The module should count "this
  morning" in the building's own time: from the source's dates when they carry an offset, or from a
  setting.

**Set it up.** Create a label for the outage news, put it on the house chats (and on the people who
want it privately), choose it in the module's settings. Press **Run now** in shadow mode and check
the message.

**Watch out.** Telegram does not let a bot delete its messages after 48 hours, so replace only
today's and tomorrow's messages. Keep the message short: the whole day as a few lines of "power on /
power off" spans reads better on a phone than a grid of hours.

## States from the building's systems {#telemetry}

**Problem.** The building has a system that knows whether the power inputs, lifts or pumps work (a
controller, Home Assistant, a dispatcher's service). Residents want to see it on the site at a
glance: "Power is on, lift 2 in section 3 is down".

**Ask your agent:**

```text
Build a Homelander module that takes the state of the
building's systems from a webhook and keeps it for the
site.
- One webhook "state": {kind, id, state?, at?}. kind is
  the system (power, lift, pump), id the sensor, state
  on / off / unknown (missing = unknown), at when it
  became so.
- Keep a table with a row per sensor (its state, since
  when, the last signal) and a table of changes.
- Keep a summary per kind: all on, some, none, unknown,
  for the site's cards.
- Sensor names are a setting: one line per sensor,
  "power/1 = Input 1".
- Ignore a call older than what we already have.
- Give the webhook a description and an example, so
  whoever connects the system knows what to send.
Read module_guide first and show me the plan.
```

**The plan should say:**

- events: `install`, `upgrade`, `settings.changed`, `webhook:state`;
- a webhook `state` with a schema (`{"kind": "string", "id": "string", "state": "string?", "at":
  "time?"}`), a `description` and an `example`;
- data: tables `<code>.registers` (a row per sensor) and `<code>.events` (changes), a value
  `<code>.summary`; no messages, no sites;
- settings: sensor names as `textarea`.

**What makes it work well:**

- **The sender owns the data.** The module does not guess that a sensor is down because it has been
  quiet. If the system does not know a state, it sends `unknown`. This keeps the site from crying
  wolf when only the link is down.
- **Repeats change nothing.** A call with the same state only updates "last signal"; a change of
  state adds a row to `<code>.events`. Calls older than the last one are ignored, so a resent backlog
  cannot roll the state back.
- **One summary for the site.** The site reads one value, `<code>.summary` (per kind: how many are
  on, off, unknown, and each sensor), instead of working the state out from tables.
- **Names come from settings**, so the sending system only needs stable ids. A named sensor appears
  at once with the state "no data".

**Set it up.**

1. Install the module, fill in the sensor names.
2. Create a [service account](modules.md#service-accounts) allowed to call the module's webhook, and
   give its token and **Copy instructions** to whoever connects the system. The instructions and the
   OpenAPI description (`/api/v1/hooks/openapi.json`) carry the webhook's description and example.
3. To show the state on the public site, make `<code>.summary` visible to everyone in **Modules and integrations →
   Data**. Keep the tables for admins.
4. Ask your agent to add cards to the site that read `<code>.summary`.

**Watch out.** A webhook takes at most 60 calls a minute per service account and 64 KiB a call:
send changes, and a full state now and then, not every second. To tell residents in the chat when
the power goes out, add messages to this module or let it `bus.publish` a topic and build a second
module that listens to it.

## A request when a lift stops {#lift-request}

**Problem.** The building's system already knows that a lift has stopped, yet the dispatcher learns it from a resident's
call. The request should open itself, once, and note when the lift runs again.

**Ask your agent:**

```text
Build a Homelander module that opens a request when a
lift stops.
- It listens to the telemetry module's event about a
  changed state.
- When a lift has been off for longer than N minutes (a
  setting), open a request in the category "Lifts":
  "Lift 2 has stopped". One request per lift while it
  is open.
- When the lift runs again, add a public comment to that
  request.
Read module_guide first and show me the plan.
```

**The heart of it:**

```js
export function on_event(e) {
  const { requests, kv, now, settings } = homelander;
  if (e.type === "bus:telemetry.state_changed") {
    const { kind, id, state } = e.data.payload;
    if (kind !== "lift") return;
    kv.set("down:" + id, state === "off" ? now() : null);
    const open = state === "on" && requests.get("lift:" + id);
    if (open) requests.comment(open.id, "The lift runs again", { public: true });
  }
  if (e.type === "schedule:*/5 * * * *") {
    for (const { key } of kv.list({ prefix: "down:" }).keys) {
      const id = key.slice(5);
      if (Date.parse(now()) - Date.parse(kv.get(key)) < settings.minutes * 60000) continue;
      requests.create({ category: settings.category, title: "Lift " + id + " has stopped", key: "lift:" + id });
      kv.set(key, null); // filed once per stop, even if people close it early
    }
  }
}
```

**What makes it work well:**

- **The key keeps it to one.** `key: "lift:2"` returns the open request about that lift instead of a second one, even if
  the dispatcher merged it into a resident's request.
- **A pause before filing.** Lifts restart; the setting keeps a two-minute stop from calling the team.
- **People close it.** The module only comments. To let it close the request itself, add a step to the
  [process](requests.md#process-editor) with **Module** in **Who** and call `requests.transition`.

**Set it up.** Turn on [Requests](requests.md), create the category with its team, and give the agent its name. The
proposal shows which categories the module may use. A new module starts in shadow mode: its log says which requests it
would have opened.

**Watch out.** The telemetry module has to publish its changes with `bus.publish`. If the link to the building's system
drops, the state is `unknown`, not `off`: file nothing for it.

## Member tags from residency {#member-tags}

**Problem.** In a big house group nobody knows who is who: which entrance, which flat, owner or
tenant. Telegram can show a short member tag next to a member's name, but setting them by hand for
hundreds of people is not realistic.

**Ask your agent:**

```text
Build a Homelander module that gives members of our
house groups a member tag from their residency, such as
"2 / 45 / O" (entrance / premise / owner).
- Tag whoever writes in the group or joins it.
- A template per residency status is a setting; an
  empty template means no tag for that status.
- When an admin changes a person's premise, update
  the tag you set. Never change a tag someone else set.
- For a person with several premises, a setting says
  which one gives the tag: the first one added, or by
  status.
Read module_guide first and show me the plan.
```

**The plan should say:**

- events: `group.message` and `bus:user.premises_changed`;
- permissions: `messages.tag`, nothing else;
- settings: the group, a template per residency status (with `{{entrance}}`, `{{premise}}`,
  `{{status}}`, `{{house}}`), and which premise gives the tag (`first` or `status`).

**The core of the module:** on each `group.message` it calls
`homelander.msg.tag_members(chat, message, templates, {update: true, pick})`, where `templates` maps a
status code to its template; on `bus:user.premises_changed` it calls
`homelander.msg.tag_user(chat, user, templates, {update: true, pick})`. Homelander finds the person and
their premise and fills in the template; the module never learns who it is or where they live.

**Set it up.** Make the bot an admin of each house group with the right to manage tags, fill in the
templates, and check in shadow mode: the shadow recipients are told who would get which tag.

**Watch out.** A tag is at most 16 characters, without emoji, so keep templates short. Admins of the
group, people not registered in Homelander and people without a residency of a status that has a
template get no tag; the log says why, never who. With `update: true` the module replaces only the
tags it set itself; a tag someone set by hand is never changed. A second premise does not change the
tag unless the premise that gives it changed. Renumbering premises in the housing stock does not
update tags by itself.

## Let residents into a closed group {#closed-group}

::: info Needs Homelander 1.12.0 or newer
This recipe uses `members.admit`. To let residents in and tag them with one module, follow
[From registration to the group](resident-group.md) instead.
:::

**Problem.** The community has a closed group for residents only. A bot cannot add people to a group;
it can only approve a request to join or give a person an invite link. Admins approve requests by
hand and are never sure the person is a resident.

**Ask your agent:**

```text
Build a Homelander module that lets our active
residents into our closed group.
- When an active resident asks to join the group I
  choose, approve the request. Leave everyone else for
  the group's admins: decline nobody.
- When a person becomes an active resident, send them
  a personal invite link to the group, once.
Read module_guide first and show me the plan.
```

**The plan should say:**

- events: `chat.join_request` and `bus:user.activated`;
- permissions: `members.admit` (approve, decline, invite), nothing else;
- settings: `group` (`destination`), the closed group.

**The core of the module:**

```js
function group() {
  const s = homelander.settings.get();
  return s.group ? Number(s.group.split(":")[1]) : null; // "chat:<id>"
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
    if (homelander.kv.get(key)) return; // an event can come twice
    const r = homelander.chat.invite(chat, e.data.payload.user);
    if (r.sent) homelander.kv.set(key, true, 7 * 24 * 3600);
  }
}
```

**Set it up.**

1. Make the bot an admin of the group with the right to invite users.
2. In the group's invite settings turn on **Approve new members**, so joining by link becomes a
   request the module sees.
3. Accept the group in **Chats** and choose it in the module's settings.
4. Check in shadow mode: the log says whom it would have approved or invited.

**Watch out.** The module learns only a user number and whether that person is an active resident;
never a name or phone. The invite is written by Homelander itself, in the person's language, and works
for one person for 7 days. A person not registered in Homelander waits for the group's admins, as
before.

## Call the owner from a plate camera {#plate-camera}

::: info Needs a recent version
This recipe uses the manifest's `vehicles` and `vehicles.call`, which `module_guide` lists from the
version that added them, and the built-in [Vehicles](vehicles.md) module turned on.
:::

**Problem.** A car keeps standing in front of the gate or the garbage truck's way. The yard has a
camera that reads plates (or a guard's app), and neighbours want the owner to hear about it at once
without anyone typing the plate by hand.

**Ask your agent:**

```text
Build a Homelander module that calls a car's owner when
the gate camera sees it standing in the way.
- One webhook "plate": {plate, at?, place?}. The camera
  sends it when a car has stood in the zone for a while.
- Call the owners with vehicles.call(plate, "blocking",
  place) — the place goes into the note.
- Don't call the same plate again for 30 minutes (keep
  it in kv); the core's limits apply too.
- An unknown plate: count it, don't call anyone.
- Keep a small table of the last calls (plate_norm, at,
  result) for admins only.
Read module_guide first and show me the plan.
```

**The plan should say:**

- manifest: `"vehicles": {"call": true}` (add `"read": true` only if it also listens to
  `bus:vehicle.call` to log answers);
- events: `install`, `webhook:plate` (and `bus:vehicle.call` with `read`);
- a webhook `plate` with a schema (`{"plate": "string", "at": "time?", "place": "string?"}`), a
  description and an example;
- data: a table `<code>.calls` visible to admins only; `kv` for the 30-minute pause per plate;
- no messages of its own: the core writes to the owners and to the admins.

**What makes it work well:**

- **The core does the calling.** Owners get the usual call with **I'm coming**, **Send my phone
  number**, **Can't come soon** and **Spam**, and see the module's name as who calls. The module never
  learns who they are.
- **Normalise before you remember.** Keep the pause under `vehicles.normalize(plate).plate_norm`, so
  `AA 1234 BB` and `aa-1234-bb` from two cameras are one car.
- **Soft results.** `vehicles.call` returns `{called: false, reason: "not_registered" | "limited"}`
  instead of throwing: count those in a metric, don't retry them.
- **Test without bothering anyone.** In `module_test` nothing is sent; the result says how many owners
  it would reach. In shadow mode the log says what would have happened.

**Set it up.** Turn the Vehicles module on and let residents register their cars. Install the module,
turn shadow mode off when the log looks right, create a [service account](modules.md#service-accounts)
for the camera's webhook and give its token to whoever set the camera up.

**Watch out.** The community's call limits (Vehicles → Settings) count the module's calls together: a
noisy camera hits them and gets `limited`. Escalations still go to the admins or a label's people as
for residents' calls.

## Staff-only controls {#staff-controls}

::: info Needs a recent version
This recipe uses the manifest's `permissions` and an action's `permission`, which `module_guide` lists from the
version that added them.
:::

**Problem.** A module reports on the boiler room and can reset the boiler. Everyone may see "the boiler is on", but
only the people who look after it may reset it or read the details. Labels only route messages and give no rights:
this is a role.

**Ask your agent:**

```text
Build a Homelander module for the boiler room.
- Two permissions for roles: "boiler.reset" (risky:
  it restarts the boiler) and "boiler.view" (read the
  details).
- A resident action "Reset the boiler" that needs
  boiler.reset.
- Post the boiler's status to the chat I choose, with
  a "Details" button. Whoever presses it gets the
  details privately only when they hold boiler.view;
  everyone else gets nothing.
Read module_guide first and show me the plan.
```

**The plan should say:**

- permissions: `boiler.reset` with `"risk": true` and `boiler.view`, each with a name in your languages; no more;
- the action `reset` with `"permission": "boiler.reset"` (every action names one of the module's permissions);
- manifest rights: `actions`, `messages.send` for the status, `messages.private` for the private answer and `http` for the
  controller's address;
- settings: `destination`, the chat for the status message;
- that the module checks `permissions` itself when the button is pressed, because anyone in the chat may press it.

**The core of the module:**

```js
export function on_event(e) {
  if (e.type === "action:reset") {
    // The core has already checked boiler.reset: only people whose role holds it get here.
    homelander.http.send({url: "https://controller.example/reset", method: "POST"});
    return {text: "The boiler is restarting.", state: "restarting"};
  }
  if (e.type === "button" && e.data.data === "details") {
    // Anyone could press the button: check the right here.
    if (!e.data.permissions.includes("boiler.view")) return;
    homelander.msg.reply("Pressure 1.8 bar, supply 62 degrees.");
  }
}
```

`msg.reply` answers in a `button` event only, privately, to the person who pressed. The press event carries
`permissions`, the short keys of the module's own permissions the presser holds through their roles (an Administrator
holds them all), and `resident`.

**Set it up.**

1. Apply the proposal. It lists `boiler.reset` and `boiler.view` under **Permissions for roles**.
2. In **Residents → Roles** make a role (say, "Boiler room"), and tick the two permissions under the module's name;
   the risky one is marked **Sensitive**, and ticking it alerts the Administrators.
3. Give the role to the people who look after the boiler, on their user card.
4. Try it in shadow mode: a person without the role sees no reset action and gets nothing from **Details**; a person
   with it sees the action in the bot under `/services`.

To give an action to every resident instead (say, "Open the barrier"), add its permission to the built-in **Residents**
role: everyone who lives here holds it automatically. It takes only ordinary permissions, never a risky one.

**Watch out.** A module without the check lets anyone who sees the status message read the details: the core only
guards actions, not what a module does on a button. Taking the permission from the role, or an update that drops
it, takes it away at once; the module never learns who the people are, only what the presser holds.

## Open a barrier by a QR code {#gate}

::: info Needs 1.65
The event of an action called at a QR code has `point` from this version on.
:::

**Problem.** The yard has a barrier with a controller that opens it over HTTPS. Residents should open it from their phones, and a
courier or a guest someone expects should open it themselves, by the code on the barrier, only today.

**Ask your agent:**

```text
Build a Homelander module for our barrier.
- One permission for roles: "open", an ordinary one,
  so that residents and guests with a pass can have it.
- A resident action "Open the barrier" that needs it,
  at most once in 5 seconds.
- The controller opens on POST https://<address>/open
  with a token from the module's secret settings.
- Guests may open only after scanning the QR code at
  the barrier, not from anywhere. Residents may both.
- If the controller doesn't answer, say so.
Read module_guide first and show me the plan.
```

**The plan should say:**

- one permission, `open`, **not** risky: a risky one can't go to the **Residents** role or a guest pass;
- the action `open` with `"permission": "open"` and a pause between presses;
- manifest rights: `actions` and `http` with the controller's address only; a secret setting for its token;
- that the module answers `ok: false` when the controller fails, so that nobody is told a closed barrier is open;
- what it does with `guest` and `point`: at a code, `point` names the place, elsewhere there is none.

**The core of the module:**

```js
export function on_event(e) {
  if (e.type !== "action:open") return;
  // The core has already checked the permission. A guest opens only on the spot: by the code at the barrier.
  const { point } = homelander.settings.get();
  if (e.data.guest && point && (!e.data.point || e.data.point.id !== point)) {
    return { ok: false, text: "Scan the QR code at the barrier." };
  }
  const r = homelander.http.fetch({ url: "https://controller.example.org/open", method: "POST", body: { request: e.data.request }, timeout: 8 });
  return r.status === 200 ? "The barrier is opening." : { ok: false, text: "The barrier does not answer." };
}
```

`http.fetch` waits for the controller's answer, so the person learns whether it worked. If a retry must never open twice, send
the request's number, as here, and let the controller ignore a repeated one.

**Set it up.**

1. Apply the proposal and turn shadow mode off once the test opens the barrier.
2. Tick **Open the barrier** in the **Residents** role (**Residents → Roles**).
3. For guests, make a type in **Residents → Guest passes → Types** that gives the same permission, and let residents issue it.
4. In **Community affairs → Doorbell** add a place "Yard barrier", press **What the code does**, turn **Ring apartments** off and tick
   the action. Print its sign.
5. Try it: scan the code as a resident, then type a friend's phone in a pass and let them scan it.

The same module fits a door: leave **Ring apartments** on, and residents get **Open** right on a ring. With several doors, one
action serves them all: the module chooses the lock by `point.entrance`, `point.house` or `point.id`.

**Watch out.** A scan is not proof that the person is at the barrier: a photo of the code works too. What opens is the permission or
the pass. Keep an emergency way to open that doesn't depend on the internet. See
[Open a door or a barrier by the code](doorbell.md#actions).

## A board's own pages {#board-pages}

::: info Needs a recent version
This recipe uses the manifest's `pages`, `forms` and `people`, which `module_guide` lists from the version that
added them.
:::

**Problem.** A community's board votes on questions. Members need a list of open questions and a way to put a new
one; the chair closes them; everyone else should not see the board's journal at all. The list of members must not
be a text setting that goes stale: whoever has the role is on the board.

**Ask your agent:**

```text
Build a Homelander module for the board.
- Permissions: "journal.read" (see the journal),
  "vote" (put questions, vote), "chair" (close
  questions, risky).
- A page "Board decisions" for journal.read in the
  panel, the cabinet and the bot: open questions as a
  table with a Close button (only the chair may close),
  tabs Open / Closed, and a "New question" button.
- A form "New question" for vote: title, details,
  vote until (date and time), reporter (a person who
  holds vote).
- Keep the journal in the module's own data.
Read module_guide first and show me the plan.
```

**The plan should say:**

- `pages`: `journal` with `"permission": "journal.read"`, `"surfaces": ["admin", "cabinet", "bot"]`, `"command": "board"` (its own `/board` in the bot's menu);
- `forms`: `question` with `"permission": "vote"` and a `person` field guarded by `vote`;
- `people: {"read": true}`, for the reporter field and to count members with `people.with_permission("vote")`;
- that a `call` button is checked twice: the core checks `journal.read`, the module checks `chair` from
  `permissions`;
- for a "vote now" reminder: `messages.private`, and `msg.dm(id, text)` to each member from
  `people.with_permission("vote")` who has not voted yet. `msg.dm` reaches only holders of the module's own
  permissions, never a plain resident.
- for an invoice or a scan with the question: a `files` field (`{"key": "docs", "type": "files", "max": 5,
  "accept": ["image", "pdf"]}`) in the form, a `files` block on the page, and
  `msg.dm(id, text, {files: d.values.docs, buttons})`. One file with a short text goes as one photo or
  document with the vote buttons under it; several files go as separate messages, then the text with the
  buttons. The module keeps a file until it calls `files.delete`.

**The core of the module:**

```js
export function on_event(e) {
  const d = e.data;
  if (e.type === "view:journal") {
    const closed = d.arg === "closed";
    const rows = homelander.table.rows("board.questions", {status: closed ? "closed" : "open"});
    return {blocks: [
      {type: "tabs", items: [{label: "Open", arg: ""}, {label: "Closed", arg: "closed"}]},
      {type: "table", columns: [{key: "title", label: "Question"}, {key: "until", label: "Vote until"}],
       empty: "No questions",
       rows: rows.map((r) => ({cells: r.cells, buttons: closed || !d.permissions.includes("chair") ? [] :
         [{label: "Close", call: "close", arg: String(r.id), confirm: "Close this question?"}]}))},
      {type: "buttons", buttons: [{label: "New question", form: "question", style: "primary"}]},
    ]};
  }
  if (e.type === "call:journal" && d.call === "close") {
    if (!d.permissions.includes("chair")) return {ok: false, text: "Only the chair closes questions."};
    homelander.table.upsert("board.questions", [{id: Number(d.arg), cells: {status: "closed"}}]);
    return "Closed.";
  }
  if (e.type === "form:question") {
    homelander.table.upsert("board.questions", [{cells: {title: d.values.title, until: d.values.until || "", status: "open"}}],
      {columns: [{name: "title", type: "text"}, {name: "until", type: "text"}, {name: "status", type: "text"}]});
    return {text: "Added.", goto: {page: "journal", arg: ""}};
  }
}
```

**Set it up.**

1. Apply the proposal. It lists the three permissions under **Permissions for roles**, and the page and the form.
2. In **Residents → Roles** make the roles "Board member" (journal.read, vote) and "Chair" (all three), and give them.
3. The page appears in **Community affairs** in the panel, in the cabinet's menu and in the bot's `/services`, only
   for them. The reporter field offers only the people who hold `vote`.
4. To show the journal on the community's site to the chair only, give its data item **Also visible to** the chair's
   permission (**Data** → the item): the site then gets it only for them.

**Watch out.** The journal stays in the module's data, visible to admins only: residents never receive it. A row's
**Close** button reaches every member, so the module must check `chair` itself.

## A vote from a chat message {#message-vote}

**Problem.** The manager posts an invoice in the work chat and the board has to decide. Today someone retypes it into
a form, or people answer "+" and nobody counts.

**Ask your agent:**

```text
Extend our board module: a board member replies /vote to a
message in the work chat, and the module posts it there as
a vote with buttons, with the invoice attached. The same
from a message forwarded to the bot should open the new
question form, already filled in. Read module_guide first
and show me the plan before you write code.
```

**The plan should say:**

- one or two `message_actions`, each with a permission of the module, and a `destinations` setting for the work chats;
- `messages.send` and the `button` event for the vote; no `group.message` and no `people.read` unless it needs them.

**The heart of it:**

```json
"permissions": [{"key": "propose", "name": {"en": "Put a question to the board"}},
                {"key": "vote", "name": {"en": "Vote on the board"}}],
"messages": {"send": true}, "events": ["button"],
"message_actions": [{"name": "vote", "title": {"en": "Put to the vote"}, "permission": "propose",
                     "command": "vote", "chats": "work_chats"}],
"settings": {"fields": [{"key": "work_chats", "type": "destinations", "label": {"en": "Work chats"}}]}
```

```js
export function on_event(e) {
  const d = e.data, kv = homelander.kv;
  if (e.type === "message:vote") {
    if (!d.place) return {ok: false, text: "Reply with /vote in a work chat where the bot may write."};
    const id = d.request;
    const text = d.text || "See the file";
    const sent = homelander.msg.send(d.place, "Vote: " + text, {reply_to: d.message, files: d.files.map((f) => f.id),
      buttons: [[{text: "For", data: "for:" + id}, {text: "Against", data: "no:" + id}]]});
    kv.set("q:" + id, {text, ref: sent.ref, votes: {}});
    return "The vote is in the chat.";
  }
  if (e.type === "button") {
    if (!d.permissions.includes("vote")) return;
    const [choice, id] = d.data.split(":");
    const q = kv.get("q:" + id);
    if (!q) return;
    q.votes[d.user] = choice;
    kv.set("q:" + id, q);
  }
}
```

**Set it up.** Give the two permissions to roles, choose the work chats in the module's settings and let the bot write
there (a new chat is muted). [What Telegram allows](modules.md#messages) says what else to check.

**Watch out.** Buttons in a group reach everybody in it, so the module checks `vote` on each press. The command's answer
goes to the person in private; only what the module posts with `msg.send` is seen in the chat.

## Patterns that come up in every module {#patterns}

- **Ask for the least.** Each permission is one more line an admin has to trust. A module that only
  deletes notices needs no sites; a module that only keeps data needs no messages.
- **Events come at least once.** Keep what you already did in `kv` (a fingerprint, a `ref`, a flag
  with a TTL) and check it first.
- **Fail loudly, change nothing.** Throw when a source answers badly: the run is rolled back and
  retried. Ten failures in a row pause the module and tell the admins.
- **A quiet first run.** On `install` and `upgrade` learn the state; do not post.
- **Run now posts.** A module that posts at a set time should post on a manual run too.
- **Labels, not chats.** Prefer a `labels` setting to a single chat: a label reaches its chats and,
  privately, the people an admin gave it, and the admin can change who gets it without touching the
  module.
- **Data for the site.** Keep one summary value the site can read, and make only it public; keep the
  details for admins.
- **Words in settings.** Names, times and areas belong in settings, so the module fits another
  building without a new version.
- **Add to the core's records, don't copy them.** When a module needs more about a premise, an owner
  or a person, it keeps only its own facts, by that record's id, and shows them as a
  [section of the record's card](modules.md#module-pages). Owners, shares and residents stay in the
  core; check whether the core already covers a need (owners import, custom fields) before building it.
- **Say what waits.** A page that holds work for someone can put a number on its menu item with
  `homelander.pages.badge(page, count)`; the module decides what it counts.

## When a recipe does not fit {#gaps}

A module only does what the host API offers. If your agent says something cannot be done (it cannot
see people, cannot write to one person, cannot read the housing stock), that is by design or a gap in
the core, not a bug in the module. Ask the agent to describe the gap in an issue on
[GitHub](https://github.com/igorrius/homelander-bot/issues): several recipes above started as such
gaps (deleting join notices, webhook instructions, letting people into groups).
