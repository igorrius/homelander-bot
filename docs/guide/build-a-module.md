# Build a module with an AI agent

A **module** adds something your community needs that Homelander does not do out of the box: the weather
forecast every morning, keeping a log from a meter, a reminder before the general meeting. You do
not write it yourself. Your AI agent (Claude or another one connected over [MCP](../mcp.md)) writes it
with you, tests it and asks you to install it. Nothing runs until an admin says yes.

This page is written so your agent can follow it step by step, and so you know what to check at each
step.

## What a module is {#what}

- **A small JavaScript program** with a **manifest**: its code (`weather`), name, version, and everything
  it may do. Homelander checks every call against the manifest. A module cannot do what its manifest
  does not list.
- It **reacts to events**: it was installed, its settings changed, a schedule (every 30 minutes, every
  day at the time you choose), a message in a group, a change of a data item, another module's event,
  a press of a button it sent, a call of its webhook by a device in the building.
- It can **take a message a person hands it**: forwarded to the bot, or by a command in reply to it in a chat you choose.
  See [Handing a message to a module](modules.md#messages).
- It **keeps its data in the data space** under its own code (`weather.*`), where the site, pages and
  other modules read it with the usual visibility (everyone, residents, admins).
- It may **post** to the chats, forum topics and [labels](chats.md) you choose in its settings (a label
  reaches its chats, topics and people) and delete its own messages, **fetch from the sites** its
  manifest names (HTTPS, public addresses only), **call other systems' webhooks**, reach devices on
  the building's own network at addresses an admin lists, and **publish events** for other modules.
- It **runs in a sandbox** inside Homelander (QuickJS in WebAssembly): no files, no network of its own,
  2 seconds of its own code and 32 MiB of memory per event. Events wait in a queue in the database, so
  nothing is lost when the server restarts.
- It **never sees people's contacts**: no phones or who lives where. It cannot pick a person to write to;
  people get its messages only through a label an admin chose, privately. With `people.read` it may know the
  names of those whose roles hold one of its own permissions (the board's members), so "who is on the board" is
  set by roles, not by typing names.
- It may have **pages of its own** in the panel, the cabinet and the bot, with forms, each for the holders of one of
  its permissions. It lays them out from a fixed set of parts that nest (sections, cards, columns, tabs, tables,
  lists, documents, pictures, icons…), never its own HTML.
  See [Module pages and forms](modules.md#module-pages).

## How it works {#architecture}

<div class="arch"><svg viewBox="-1 -1 642 532" role="img" aria-label="How a module works: events in, checked actions out"><defs><marker id="arch-a" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" class="arrow"/></marker></defs><text x="0" y="12" class="h">What wakes it</text><rect x="0" y="22" width="154" height="46" rx="8" class="box"/><text x="12" y="42" class="t">Schedule</text><text x="12" y="58" class="s">every 30 min or daily</text><rect x="162" y="22" width="154" height="46" rx="8" class="box"/><text x="174" y="42" class="t">Group message</text><text x="174" y="58" class="s">in an accepted chat</text><rect x="324" y="22" width="154" height="46" rx="8" class="box"/><text x="336" y="42" class="t">Data change</text><text x="336" y="58" class="s">an item it reads</text><rect x="486" y="22" width="154" height="46" rx="8" class="box"/><text x="498" y="42" class="t">Button press</text><text x="498" y="58" class="s">on a message it sent</text><rect x="81" y="76" width="154" height="46" rx="8" class="box"/><text x="93" y="96" class="t">Webhook</text><text x="93" y="112" class="s">from a device</text><rect x="243" y="76" width="154" height="46" rx="8" class="box"/><text x="255" y="96" class="t">Another module</text><text x="255" y="112" class="s">an event it publishes</text><rect x="405" y="76" width="154" height="46" rx="8" class="box"/><text x="417" y="96" class="t">Install, settings</text><text x="417" y="112" class="s">what an admin does</text><path d="M320 126L320 148" class="edge" marker-end="url(#arch-a)"/><rect x="0" y="150" width="640" height="40" rx="10" class="box q"/><text x="320" y="175" text-anchor="middle"><tspan class="t">Event queue</tspan><tspan class="s" dx="8">in the database · retries after 5 s, 30 s and 2 min</tspan></text><path d="M320 190L320 212" class="edge" marker-end="url(#arch-a)"/><rect x="0" y="214" width="640" height="150" rx="14" class="core"/><text x="16" y="240"><tspan class="t">Sandbox</tspan><tspan class="s" dx="8">QuickJS in WebAssembly</tspan></text><text x="624" y="240" class="s" text-anchor="end">log · metrics · audit</text><rect x="16" y="262" width="180" height="46" rx="8" class="box"/><text x="28" y="282" class="t mono">module.js</text><text x="28" y="298" class="s">2 s and 32 MiB per event</text><rect x="230" y="262" width="180" height="46" rx="8" class="box hl"/><text x="242" y="282" class="t">homelander.* API</text><text x="242" y="298" class="s">the only way out</text><rect x="444" y="262" width="180" height="46" rx="8" class="box"/><text x="456" y="282" class="t mono">manifest.json</text><text x="456" y="298" class="s">what it may do, approved</text><path d="M196 285L228 285" class="edge" marker-end="url(#arch-a)"/><path d="M444 285L412 285" class="edge dash" marker-end="url(#arch-a)"/><text x="320" y="352" class="s" text-anchor="middle">each call checked against what an admin approved</text><path d="M320 364L320 392" class="edge" marker-end="url(#arch-a)"/><text x="332" y="384" class="h">What it may do</text><rect x="0" y="396" width="202" height="46" rx="8" class="box"/><text x="12" y="416" class="t">Data space</text><text x="12" y="432" class="s">its own keys, weather.*</text><rect x="219" y="396" width="202" height="46" rx="8" class="box"/><text x="231" y="416" class="t">Chats and labels</text><text x="231" y="432" class="s">chosen in its settings</text><rect x="438" y="396" width="202" height="46" rx="8" class="box"/><text x="450" y="416" class="t">Sites</text><text x="450" y="432" class="s">HTTPS and webhooks, listed only</text><rect x="0" y="452" width="202" height="46" rx="8" class="box"/><text x="12" y="472" class="t">Events</text><text x="12" y="488" class="s">for other modules</text><rect x="219" y="452" width="202" height="46" rx="8" class="box"/><text x="231" y="472" class="t">Residents topics</text><text x="231" y="488" class="s">for residents’ systems</text><rect x="438" y="452" width="202" height="46" rx="8" class="box"/><text x="450" y="472" class="t">Admins first</text><text x="450" y="488" class="s">shadow mode for messages</text><text x="640" y="524" class="s no" text-anchor="end">anything else: refused</text></svg></div>

The way of one event, from start to end:

1. **Something happens.** The clock reaches a schedule, a resident writes in a group, a data item
   changes, a device calls the module's webhook. Homelander checks that the module's manifest lists
   this event and puts it in the module's **queue** in the database, so a restart loses nothing.
2. **The module runs in its sandbox**: a JavaScript engine (QuickJS) built into WebAssembly, with no
   files and no network of its own, and no way into the rest of the server. It gets 2 seconds of its own code and
   32 MiB of memory for the event.
3. **Every step out goes through `homelander.*`**, the host API: read and write data, post a message,
   fetch a site, publish an event, write to its log. Each call is checked against the manifest an
   admin approved. A key outside `<code>.*`, a site that is not listed or a chat or label other than
   those in its settings is **refused**, and the log says so.
4. **All or nothing.** The run is saved as one: its data, its messages and its events take effect
   only when it ends without an error. A failed run changes nothing and is tried again after 5 s,
   30 s and 2 min; ten failed runs in a row pause the module and tell the admins.

What keeps the building safe:

- **Least privilege.** A module may do only what its manifest lists, and an admin reads that list
  before installing it. An update that asks for more shows exactly what it adds.
- **No people inside.** A module never sees names, phones or who lives where, and cannot choose a
  person to write to: it reaches people only through a label an admin chose, without learning who
  they are.
- **A person decides.** The agent writes and tests; only an admin installs, and a new module first
  posts to admins only (**shadow mode**). Every version is kept, and **Roll back** is one press.
- **Visible.** Every run is in the module's log and metrics, and what it changes is in the audit log
  as `module:<code>`.
- **Systems talk both ways.** Devices send data to a module through its webhook, residents' systems
  read what they may through the [external API](../residents.md#api-tokens), and a module can call
  another system's webhook. A module reaches only the sites its manifest lists, and devices on the
  building's own network only at addresses an admin lists under **Modules → Local network**.

## Step by step: a weather module {#steps}

<ol class="flow">
<li>Ask<span>in your own words</span></li>
<li>Plan<span>you say yes</span></li>
<li>Test<span>in the sandbox</span></li>
<li>Apply<span>an admin installs</span></li>
<li>Shadow mode<span>to admins first</span></li>
<li>Live<span>log and metrics</span></li>
</ol>
The steps below build a real module together with Claude: the weather forecast for the building every
morning, and a warning the day before frost, strong wind, heavy rain or heat. It works anywhere in the
world: the forecast comes from [Open-Meteo](https://open-meteo.com), which is free and needs no key.
Any other module is built the same way.

### 1. Connect your agent {#connect}

Once per agent:

1. In the panel, open **Admin → Users →** your own card **→ Roles** and turn on **MCP**.
2. In Claude (claude.ai, Claude Desktop or the mobile app): **Settings → Connectors → Add custom
   connector**. Name it *Homelander* and set the URL to your site's address with `/mcp`, for example
   `https://home.example.org/mcp`. No client ID or secret is needed. ChatGPT and Claude Code connect
   in a similar way: see [AI agents](../mcp.md#connect-claude).
3. Claude opens a Homelander page. Sign in, check that the answer goes to `claude.ai`, tick **Build
   modules** and press **Allow**. Without that permission the agent can read but not build.

![The consent screen: what Claude may do in Homelander, with "Build modules" ticked](/screenshots/en/agent-consent-light.webp){.shot .phone .light-only}
![The consent screen: what Claude may do in Homelander, with "Build modules" ticked](/screenshots/en/agent-consent-dark.webp){.shot .phone .dark-only}

### 2. Ask for it {#ask}

Start a new chat with the Homelander connector on and say what you want. You can paste this:

```text
Build a Homelander module for our building:
the weather forecast.
- Every morning at 7:30 post today's and tomorrow's
  forecast to the house chat: the sky, the lowest and
  highest temperature, wind gusts and precipitation.
- The day before frost, strong wind, heavy rain or
  heat, post a warning with what residents should do
  (close the stairwell windows, mind the ice).
  Warn once, not at every check.
- Take the forecast from Open-Meteo
  (api.open-meteo.com, no key needed). The building's
  coordinates, the time and the language of the posts
  are settings I can change.
- Keep the forecast in the data space, so a page of
  our site can show it.
Read module_guide first, show me the plan before you
write code, and test the module, including a day when
Open-Meteo does not answer.
```

A request for any other module has the same parts: **what** should happen, **when**, **where** the
information comes from, **who** should see it and **what can go wrong**. You do not need to know how
to code. The agent reads its instructions (`module_guide`) and what your community already has
(`data_catalog`, `module_list`).

### 3. Check the plan {#plan}

Before writing code the agent tells you its plan in plain words. For the weather module it looks like
this:

> **Module `weather`, version 1.0.0**
> - **Events:** installed, settings changed, every 3 hours (`0 */3 * * *`) and every day at the time in
>   the settings.
> - **Data:** writes `weather.forecast` (today and tomorrow); reads nothing else.
> - **Messages:** only to the chat or topic you choose in the settings.
> - **Sites:** `api.open-meteo.com` only.
> - **Publishes:** `weather.warning`, open to residents (no personal data), so their Home Assistant can
>   follow it.
> - **Settings:** where to post, latitude, longitude, time (07:30), language, units.
> - **Test scenarios:** a calm day, frost tomorrow, the same frost at the next check (one warning
>   only), Open-Meteo not answering.

Check it like a permission request:

| In the plan | Ask yourself |
|---|---|
| **Events** it listens to | Is this when it should act? A schedule's time can be a setting you change later. |
| **Data it writes** (always `<code>.*`) and **reads** | Does it need what it reads? |
| **Messages** (`messages.send`) | It posts only to the chats, topics and labels you choose in its settings; a label also reaches its people, privately. |
| **Private messages** (`messages.private`) | It writes privately to the residents of a premise (a personal reminder, a Secret Santa pair, a booking) and answers whoever presses its buttons. The core finds the people: the module never learns who they are or how many. You can see each premise it wrote to in the audit log. |
| **Deleting messages** (`messages.delete`) | It deletes messages in the house groups, such as "joined the group" notices. Make the bot an admin of those groups with the right to delete messages. |
| **Letting people into groups** (`members.admit`) | It hears requests to join the house groups, approves or declines them, and can send a person a personal invite link (the bot writes it in its own words; the link works for one person for 7 days). It learns only who asked as a user number and whether they are an active resident. Make the bot an admin of those groups with the right to invite users, and turn on "Approve new members" for join requests. |
| **Taking people out of groups** (`members.remove`) | It can take a person out of a house group (`chat.remove`) without a ban: they can come back by an invite. Typically on `bus:user.deactivated`, when an admin marked someone as moved out, disabled or erased them. Anyone who holds a role is never removed, and each removal is in the audit log. The bot needs the right to ban users in those groups. |
| **Member tags** (`messages.tag`) | It gives people who write or join in the house groups a tag (a short label by their name) built from their premise and residency status. It never changes a tag someone else set; if you allow it, it updates its own tag when the person's premise changes. The module never learns who they are. Make the bot an admin of those groups with the right to manage tags. |
| **Additional fields** (`fields`) | It reads, and maybe writes, the additional fields of ownership records it names, such as a property registry number. It sees a record's premise, never the owner's name. Each write follows the field's rules and is in the audit log. |
| **Ownership records** (`property.read`) | It reads a premise's ownership records: shares, dates and whether each is checked, rejected or ended, with the owner as a card number only, never a name. A register check on the premise card needs it. |
| **Housing stock** (`stock.read`) | It reads houses, entrances and premise numbers, so it can write "Apt 45, entrance 2" instead of a number only it knows. It also learns which premises the person pressing its buttons lives in, and their residency status there. It never learns who lives anywhere else. |
| **Resident actions** (`actions`) | Buttons residents get in the bot and the cabinet, such as "Open the barrier". Each action needs a permission the module declares for it: to give it to every resident, add that permission to the **Residents** role in **Residents → Roles**; to give it to some people, add it to another role and give them the role (nobody may use it until you do). Labels never open an action. The core checks every press before the module runs. An admin can also hang an action at [a QR code at a door](doorbell.md#actions). |
| **Permissions for roles** (`permissions`) | Rights of the module's own that you can put into roles, such as "reset the boiler"; a risky one is marked. The proposal lists them under **Permissions for roles**. The module learns which of them whoever pressed its message's button holds, never who it is, and must check that itself before it shows or does anything privileged. See [Permissions for roles](modules.md#permissions). |
| **Sites** it calls (`http`), and the webhooks it sends there | Are these the services you expect, and nothing else? Should a webhook be signed? |
| **Webhooks** | Which device will call them? |
| **Topics** it publishes, and those open to residents | Nothing about a person may be open to residents. |
| **Methods** (`methods`) and **calls** (`calls`) | What other modules may ask it to do, and which modules it asks. The proposal warns when a module that may see something about people is involved, when no installed module answers a call yet, and when an update takes away a method others call. A module in shadow mode never makes another one act for real. |
| **Settings** | What you will set after installing: the chat or labels, the place, the time. |
| **Test scenarios** | Do they cover the normal day and what goes wrong? |

Say yes, or ask for changes ("post at 8:00 instead", "no heat warnings"). A good agent waits for your yes.

### 4. Draft and test {#test}

The agent saves a **draft** (`module_draft_save`), which checks the manifest, the permissions and the
code, and then **tests** it (`module_test`) in a sandbox with a fake clock. In a test:

- the module reads the real data it may read, but **nothing is written or sent**: writes, messages and
  events are only recorded;
- the agent gives the answers of the sites the module calls, so the test does not depend on them;
- the agent sees what the module would have done (`actions`), its log and its metrics.

Ask the agent to tell you the result in words, for example: "at 7:30 it would post *Today: overcast,
0.4…4.2 °C, gusts up to 28 km/h* to the house chat, and warn right away about tomorrow's frost down to
−6 °C". Testing goes on until every event passes.

### 5. Apply the proposal {#proposal}

The agent proposes the draft (`module_propose`), and you get a message in the bot with a link to
**Proposals** in the panel. The proposal shows:

- the agent's note and what the module may do (events, data, messages, sites, webhooks, settings);
- the test's result and what the module would have done;
- the whole code; for an update, only what changed and the permissions it adds.

![A proposal to install the weather module: the agent's note, what the module may do, the passed test and the code](/screenshots/en/admin-module-proposal-light.webp){.shot .light-only}
![A proposal to install the weather module: the agent's note, what the module may do, the passed test and the code](/screenshots/en/admin-module-proposal-dark.webp){.shot .dark-only}

**Apply** installs the module and turns it on; the audit log records it as you. **Reject** with a
comment tells the agent why. If the agent changes the draft after proposing, the proposal fails and the
agent has to test and propose again.

### 6. Set it up and watch it in shadow mode {#shadow}

Open **Modules and integrations → Modules → Modules built by AI agents → Open** ([the module's page](modules.md#installed)).

1. On **Settings**, fill in the form: where to post (the house chat or a forum topic), the building's
   latitude and longitude (any online map shows them for a point you click), the time, the language.
2. A new module starts in **Shadow mode**: its messages come to admins privately in the bot, headed with
   the chat they would have gone to. Everything else (data, schedules) works for real.
   To spare the other admins, pick a label under **Who gets the messages in shadow mode** (say, one
   given only to you): then only its chats and people get them.
   On a schedule, **Run now** runs it at once, so you need not wait for the time.
3. When the messages look right, switch **Shadow mode** off. From then on it posts to the chat.

### 7. Keep an eye on it {#watch}

See [Reading the log and metrics](#log) below. If something is wrong, tell the agent in the same chat:
it reads the same log (`module_logs`, `module_metrics`), fixes the draft and proposes an update. While
an update waits, the installed version keeps running. **Versions → Roll back** returns to an earlier
one at once. A module you no longer need is removed on its page; its data waits 30 days in case you
change your mind (see [A removed module's data](modules.md#removed)).

## More ideas {#ideas}

Each line is the start of a request; add when, where to post and what can go wrong. Fuller recipes,
with a request to paste, what to check in the plan and how to set the module up, are in the
[Module playbook](module-playbook.md).

- **Meter readings.** "A meter in the basement sends its reading to a webhook every hour; keep a table
  of readings and post the month's total on the 1st." You then create a
  [service account](modules.md#service-accounts) for the meter.
- **Backup batteries.** "The inverter sends its charge to a webhook; keep the state for the site, open it
  to residents' Home Assistant and tell the chat when it falls below 20%."
- **Meeting reminder.** "The day before the date I set, post a reminder about the general meeting with
  the agenda I write in the settings."
- **Cleaning or waste days.** "Remind the chat the evening before the days I list in the settings."

## Reading the log and metrics {#log}

**Log** (on the module's page, and `module_logs` for the agent), newest first:

- one line per run: the event, how long it took and its result (`ok` or an error code);
- the module's own lines (`info`, `warn`, `error`, `debug`);
- phones, e-mails, tokens and secret settings are masked; the log keeps up to 10 000 lines or 7 days.

When modules work together, [Event trace](modules.md#trace) (`module_trace` for the agent) follows one event through all of them: what
started it, which modules got it, what each did and where it failed. It is kept as long as the log, without the
events' contents.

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
  a [service account](modules.md#service-accounts) you create in the panel. Ask the agent to give
  each webhook a description and an example: **Copy instructions** on the service account and its
  OpenAPI description (`/api/v1/hooks/openapi.json`) hand them to whoever connects the device.
- A topic the module opens to residents (`"visibility": "residents"`, such as the power state) can be
  followed by residents' own systems, such as Home Assistant, with their
  [API tokens](../residents.md#api-tokens).
- A module can also tell another system that something happened: an **outgoing webhook**
  (`http.send`) to a site its manifest lists. The request leaves only when the module's run succeeds,
  is retried for about two and a half hours when the other side fails, and can be signed with a
  secret from the module's settings. Each attempt is in the module's log; in shadow mode nothing is
  sent. A module reaches only the sites its manifest lists.
- **Devices in the building's own network**, such as Home Assistant or a controller, are closed to
  modules until an admin lists their addresses under **Modules → Local network** (`192.168.1.20:8123`,
  `homeassistant.local`). A module then calls one, over http or https, only when its manifest lists it
  too. The server itself and link-local addresses (169.254.x.x, where clouds keep their metadata) stay
  closed whatever the list says.

## Limits at a glance {#limits}

| What | Limit |
|---|---|
| One event | 2 s of the module's own code, 32 MiB of memory |
| Code | 512 KiB |
| Messages | 4000 characters; 10 per event, 120 an hour |
| Site requests | 5 per event, 10 s each, 512 KiB an answer, HTTPS to listed hosts only |
| Outgoing webhooks | 10 per event, 1000 waiting per module, 5 attempts over about 2.5 hours |
| Log | 200 lines per run, 2000 characters a line |
| Webhook | 64 KiB a call, 60 calls a minute per service account |
| Failures | 3 retries per event; paused after 10 failed runs in a row |
| Own storage (kv) | 64 KiB a value, 10 000 keys; a key with a TTL lives up to a year, a key without one until the module deletes it; the log warns from 80% of a value |
| Data space | a value up to 64 KiB; a table up to 1000 rows and 50 columns |

This is the short list. The agent reads the full one in `module_guide`, built from the very numbers
the server checks, and `module_test` warns it when a value its module keeps is already half a limit.
