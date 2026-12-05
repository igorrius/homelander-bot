# Build a module with an AI agent

A **module** adds something your community needs that Homelander does not do out of the box: posting
the power outage schedule, keeping a log from a meter, a reminder before the general meeting. You do
not write it yourself. Your AI agent (Claude or another one connected over [MCP](../mcp.md)) writes it
with you, tests it and asks you to install it. Nothing runs until an admin says yes.

This page is written so your agent can follow it step by step, and so you know what to check at each
step.

## What a module is {#what}

- **A small JavaScript program** with a **manifest**: its code (`power`), name, version, and everything
  it may do. Homelander checks every call against the manifest. A module cannot do what its manifest
  does not list.
- It **reacts to events**: it was installed, its settings changed, a schedule (every 30 minutes, every
  day at the time you choose), a message in a group, a change of a data item, another module's event,
  a press of a button it sent, a call of its webhook by a device in the building.
- It **keeps its data in the data space** under its own code (`power.*`), where the site, pages and
  other modules read it with the usual visibility (everyone, residents, admins).
- It may **post to a chat** or forum topic you choose in its settings, **fetch from the sites** its
  manifest names (HTTPS, public addresses only) and **publish events** for other modules.
- It **runs in a sandbox** inside Homelander (QuickJS in WebAssembly): no files, no network of its own,
  2 seconds of its own code and 32 MiB of memory per event. Events wait in a queue in the database, so
  nothing is lost when the server restarts.
- It **never sees people**: no names, phones or who lives where. It cannot send private messages.

## How it works {#architecture}

<div class="arch"><svg viewBox="-1 -1 642 532" role="img" aria-label="How a module works: events in, checked actions out"><defs><marker id="arch-a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" class="arrow"/></marker></defs><text x="0" y="12" class="h">What wakes it</text><rect x="0" y="22" width="154" height="46" rx="8" class="box"/><text x="12" y="42" class="t">Schedule</text><text x="12" y="58" class="s">every 30 min or daily</text><rect x="162" y="22" width="154" height="46" rx="8" class="box"/><text x="174" y="42" class="t">Group message</text><text x="174" y="58" class="s">in an accepted chat</text><rect x="324" y="22" width="154" height="46" rx="8" class="box"/><text x="336" y="42" class="t">Data change</text><text x="336" y="58" class="s">an item it reads</text><rect x="486" y="22" width="154" height="46" rx="8" class="box"/><text x="498" y="42" class="t">Button press</text><text x="498" y="58" class="s">on a message it sent</text><rect x="81" y="76" width="154" height="46" rx="8" class="box"/><text x="93" y="96" class="t">Webhook</text><text x="93" y="112" class="s">from a device</text><rect x="243" y="76" width="154" height="46" rx="8" class="box"/><text x="255" y="96" class="t">Another module</text><text x="255" y="112" class="s">an event it publishes</text><rect x="405" y="76" width="154" height="46" rx="8" class="box"/><text x="417" y="96" class="t">Install, settings</text><text x="417" y="112" class="s">what an admin does</text><path d="M320 126L320 148" class="edge" marker-end="url(#arch-a)"/><rect x="0" y="150" width="640" height="40" rx="10" class="box q"/><text x="320" y="175" text-anchor="middle"><tspan class="t">Event queue</tspan><tspan class="s" dx="8">in the database · retries after 5 s, 30 s and 2 min</tspan></text><path d="M320 190L320 212" class="edge" marker-end="url(#arch-a)"/><rect x="0" y="214" width="640" height="150" rx="14" class="core"/><text x="16" y="240"><tspan class="t">Sandbox</tspan><tspan class="s" dx="8">QuickJS in WebAssembly</tspan></text><text x="624" y="240" class="s" text-anchor="end">log · metrics · audit</text><rect x="16" y="262" width="180" height="46" rx="8" class="box"/><text x="28" y="282" class="t mono">module.js</text><text x="28" y="298" class="s">2 s and 32 MiB per event</text><rect x="230" y="262" width="180" height="46" rx="8" class="box hl"/><text x="242" y="282" class="t">homelander.* API</text><text x="242" y="298" class="s">the only way out</text><rect x="444" y="262" width="180" height="46" rx="8" class="box"/><text x="456" y="282" class="t mono">manifest.json</text><text x="456" y="298" class="s">what it may do, approved</text><path d="M196 285L228 285" class="edge" marker-end="url(#arch-a)"/><path d="M444 285L412 285" class="edge dash" marker-end="url(#arch-a)"/><text x="320" y="352" class="s" text-anchor="middle">each call checked against what an admin approved</text><path d="M320 364L320 392" class="edge" marker-end="url(#arch-a)"/><text x="332" y="384" class="h">What it may do</text><rect x="0" y="396" width="202" height="46" rx="8" class="box"/><text x="12" y="416" class="t">Data space</text><text x="12" y="432" class="s">its own keys, power.*</text><rect x="219" y="396" width="202" height="46" rx="8" class="box"/><text x="231" y="416" class="t">Chat or topic</text><text x="231" y="432" class="s">chosen in its settings</text><rect x="438" y="396" width="202" height="46" rx="8" class="box"/><text x="450" y="416" class="t">Sites</text><text x="450" y="432" class="s">HTTPS, listed hosts only</text><rect x="0" y="452" width="202" height="46" rx="8" class="box"/><text x="12" y="472" class="t">Events</text><text x="12" y="488" class="s">for other modules</text><rect x="219" y="452" width="202" height="46" rx="8" class="box"/><text x="231" y="472" class="t">Residents topics</text><text x="231" y="488" class="s">for residents’ systems</text><rect x="438" y="452" width="202" height="46" rx="8" class="box"/><text x="450" y="472" class="t">Admins first</text><text x="450" y="488" class="s">shadow mode for messages</text><text x="640" y="524" class="s no" text-anchor="end">anything else: refused</text></svg></div>

The way of one event, from start to end:

1. **Something happens.** The clock reaches a schedule, a resident writes in a group, a data item
   changes, a device calls the module's webhook. Homelander checks that the module's manifest lists
   this event and puts it in the module's **queue** in the database, so a restart loses nothing.
2. **The module runs in its sandbox**: a JavaScript engine (QuickJS) built into WebAssembly, with no
   files and no network of its own, and no way into the rest of the server. It gets 2 seconds of its own code and
   32 MiB of memory for the event.
3. **Every step out goes through `homelander.*`**, the host API: read and write data, post a message,
   fetch a site, publish an event, write to its log. Each call is checked against the manifest an
   admin approved. A key outside `<code>.*`, a site that is not listed or a chat other than the one in
   its settings is **refused**, and the log says so.
4. **All or nothing.** The run is saved as one: its data, its messages and its events take effect
   only when it ends without an error. A failed run changes nothing and is tried again after 5 s,
   30 s and 2 min; ten failed runs in a row pause the module and tell the admins.

What keeps the building safe:

- **Least privilege.** A module may do only what its manifest lists, and an admin reads that list
  before installing it. An update that asks for more shows exactly what it adds.
- **No people inside.** A module never sees names, phones or who lives where, and cannot write to a
  person privately.
- **A person decides.** The agent writes and tests; only an admin installs, and a new module first
  posts to admins only (**shadow mode**). Every version is kept, and **Roll back** is one press.
- **Visible.** Every run is in the module's log and metrics, and what it changes is in the audit log
  as `module:<code>`.
- **Systems call in.** Devices send data to a module through its webhook, and residents' systems
  read what they may through the [external API](../residents.md#api-tokens). Homelander has no
  outgoing webhooks, and a module reaches only the sites its manifest lists.

## Before you start {#before}

1. Connect your agent over MCP ([AI agents](../mcp.md)) and tick the **Modules** permission when you
   approve it. Without it the agent can read but not build.
2. Think of what should happen, when, where the information comes from and who should see the result.
   You do not need to know how to code.

## Step by step {#steps}

<ol class="flow">
<li>Ask<span>in your own words</span></li>
<li>Plan<span>you say yes</span></li>
<li>Test<span>in the sandbox</span></li>
<li>Apply<span>an admin installs</span></li>
<li>Shadow mode<span>to admins first</span></li>
<li>Live<span>log and metrics</span></li>
</ol>

### 1. Ask for it {#ask}

Tell your agent in your own words what you want, for example:

> Build a module that posts the planned power outage schedule for group 3.1 from Yasno to the house
> chat every morning at 8, and tells the chat when the schedule changes.

The agent reads its instructions (`module_guide`) and what already exists (`data_catalog`,
`module_list`).

### 2. Check the plan {#plan}

Before writing code the agent tells you its plan in plain words. Check it like a permission request:

| In the plan | Ask yourself |
|---|---|
| **Events** it listens to | Is this when it should act? A schedule's time can be a setting you change later. |
| **Data it writes** (always `<code>.*`) and **reads** | Does it need what it reads? |
| **Messages** (`messages.send`) | It posts only to the chat or topic you choose in its settings. |
| **Sites** it calls (`http`) | Are these the services you expect, and nothing else? |
| **Webhooks** | Which device will call them? |
| **Topics** it publishes, and those open to residents | Nothing about a person may be open to residents. |
| **Settings** | What you will set after installing: the chat, the group, the time. |
| **Test scenarios** | Do they cover the normal day and what goes wrong? |

Say yes, or ask for changes. A good agent waits for your yes.

### 3. Draft and test {#test}

The agent saves a **draft** (`module_draft_save`), which checks the manifest, the permissions and the
code, and then **tests** it (`module_test`) in a sandbox with a fake clock. In a test:

- the module reads the real data it may read, but **nothing is written or sent**: writes, messages and
  events are only recorded;
- the agent gives the answers of the sites the module calls, so the test does not depend on them;
- the agent sees what the module would have done (`actions`), its log and its metrics.

Ask the agent to show you the result in words: "on the 8:00 event it would post *Today without power:
10:00–12:00* to the house chat". Testing goes on until every event passes.

### 4. Apply the proposal {#proposal}

The agent proposes the draft (`module_propose`) and gives you a link to **Proposals** in the panel.
The proposal shows:

- what the module may do (events, data, messages, sites, webhooks, settings);
- the test's result and what the module would have done;
- the whole code; for an update, only what changed and the permissions it adds.

**Apply** installs the module and turns it on; the audit log records it as you. **Reject** with a
comment tells the agent why. If the agent changes the draft after proposing, the proposal fails and
the agent has to test and propose again.

### 5. Set it up and watch it in shadow mode {#shadow}

Open **Settings → Modules → Modules built by AI agents → Open** ([the module's page](modules.md#installed)).

1. On **Settings**, fill in the form: the chat or topic to post to, the group, the time.
2. A new module starts in **Shadow mode**: its messages come to admins privately in the bot, headed
   with the chat they would have gone to. Everything else (data, schedules) works for real.
3. When the messages look right, switch **Shadow mode** off. From then on it posts to the chat.

### 6. Keep an eye on it {#watch}

See [Reading the log and metrics](#log) below. If something is wrong, tell the agent: it reads the same
log (`module_logs`, `module_metrics`), fixes the draft and proposes an update. While an update waits,
the installed version keeps running. **Versions → Roll back** returns to an earlier one at once.

## Example: the power outage schedule {#example}

The module in [`docs/examples/modules/power`](https://github.com/igorrius/homelander-bot/tree/main/docs/examples/modules/power)
was built this way. Its manifest says:

- events: `install`, `settings.changed`, `schedule:*/30 * * * *` (every 30 minutes) and
  `schedule:$daily_at` (every day at the time in the `daily_at` setting);
- data: it writes `power.*` (the schedule as `power.schedule`, which a site page can show);
- messages: `send`, only to the `to` setting;
- sites: `app.yasno.ua` only;
- it publishes `power.schedule_changed` for other modules;
- settings: `to` (chat or topic), `group` (`3.1`), `daily_at` (`08:00`), and the region and operator
  codes.

What it does: every 30 minutes it fetches the group's schedule and keeps it. When the schedule changes it
posts "Графік змінився." ("The schedule changed.") with the new times; at the daily time it posts the
schedule for today and tomorrow (its texts are in Ukrainian). It is a sample in the repository, not part of Homelander: it is never installed by itself. To use it,
ask your agent to propose it (it saves the files as a draft, tests and proposes them), apply the
proposal, choose the chat and the group in its settings and watch a day in shadow mode.

## Reading the log and metrics {#log}

**Log** (on the module's page, and `module_logs` for the agent), newest first:

- one line per run: the event, how long it took and its result (`ok` or an error code);
- the module's own lines (`info`, `warn`, `error`, `debug`);
- phones, e-mails, tokens and secret settings are masked; the log keeps up to 10 000 lines or 7 days.

Common results:

| Result | Means | What to do |
|---|---|---|
| `forbidden` | The module tried something its manifest does not allow. | Ask the agent to fix the code or the manifest (an update shows the new permission). |
| `not_accepted` | Its chat is not accepted, muted or gone. | Accept the chat in **Chats** or choose another in the settings. |
| `timeout` | Its code ran over 2 seconds, or a site did not answer in time. | Usually the site; if it repeats, ask the agent. |
| `limit` | Too many requests or messages in one event or hour. | Ask the agent why it sends so much. |

A failed event is tried again after 5 s, 30 s and 2 min. **Ten failed runs in a row pause the module**
and admins get a message in the bot; fix the cause and press **Resume**.

**Metrics** (the last minutes, kept in memory since the last restart; no history):

- runs by event and result, and how long they take;
- host calls by function and result (a growing `refused` means the module asks for what it may not do);
- its memory;
- events waiting in the queue and how long the oldest has waited (if it grows, the module is too slow or
  paused);
- the module's own counters, named `module_<code>_…`.

## Devices and residents' systems {#devices}

- A device in the building (a meter, an inverter) sends data to a module through its **webhook**, with
  a [service account](modules.md#service-accounts) you create in the panel.
- A topic the module opens to residents (`"visibility": "residents"`, such as the power state) can be
  followed by residents' own systems, such as Home Assistant, with their
  [API tokens](../residents.md#api-tokens).
- Homelander has no outgoing webhooks: systems call it, not the other way round. A module reaches only
  the sites its manifest lists.

## Limits at a glance {#limits}

| What | Limit |
|---|---|
| One event | 2 s of the module's own code, 32 MiB of memory |
| Code | 512 KiB |
| Messages | 4000 characters; 10 per event, 120 an hour |
| Site requests | 5 per event, 10 s each, 512 KiB an answer, HTTPS to listed hosts only |
| Log | 200 lines per run, 2000 characters a line |
| Webhook | 64 KiB a call, 60 calls a minute per service account |
| Failures | 3 retries per event; paused after 10 failed runs in a row |
