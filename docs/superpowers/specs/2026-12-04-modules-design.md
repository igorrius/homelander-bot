# Modules a model builds: the core as an "operating system" for modules

- **Date:** 2026-12-04
- **Status:** Approved by the owner on 2026-12-04
- **Issues:** epic #4; #182–#191. Later: #6 (visual flows), #108 (signed marketplace). First real module: #5.
- **Builds on:** built-in modules (`ModuleDef`, `module:<code>` owner and actor), the data space,
  the outbox, MCP per-agent scopes (#150) and proposals (#149), personal-data purposes (#142).
- **Engine:** [ADR-0003](../../adr/0003-module-engine-quickjs-on-wazero.md)

## 1. Intent

An admin asks their own model (any MCP client) to build a module, and the model does it through the
house's Homelander MCP: it agrees a plan with the admin, writes the code, tests it in a sandbox and
proposes it. **Only a person installs and turns a module on.** The marketplace (#108) is a later,
second channel on the same API.

Worked example: the **Power** module (#5) keeps a log of outages, counts how long the power was off
and posts to a group topic.

Principles:

- The core is an "operating system": a module sees only a small, stable host API, never Go internals.
- Reuse what exists: data space, outbox, proposals, scopes, audit, personal-data purposes.
- The model only writes drafts. Installing, widening permissions and turning on are a person's.
- Host API v1 is derived from what the Power module needs, not designed "just in case".
- Modules are written by the instance's own admins, not by strangers: behaviour (how often a module
  posts) is the module's and the approving admin's responsibility. The core gives only technical
  guards against bugs (endless loops, memory leaks).

## 2. Architecture

```
admin's model ──MCP──▶ Homelander MCP (guide · draft · test · propose) ──proposal──▶ admin in the panel
                                                                                        │ installs
┌─ Homelander core, one process ───────────────────────────────────────────────────────▼──────┐
│  events (go-vein bus + SQLite queue) ──on_event──▶ wazero sandbox: QuickJS + module.js        │
│  host API v1 (manifest checks)  ◀──── calls ─────  (no files, network, env or clock of its own)│
│  data · outbox · module log · metrics · audit                                                 │
└───────────────────────────────────────────────────────────────────────────────────────────────┘
```

Model-written modules are JavaScript, run inside a prebuilt QuickJS WASM engine (ADR-0003). Go `.wasm`
modules come later and see the same host API. The boundary is WASM: inside, a module can only call our
host functions, and each call is checked against its manifest.

## 3. Manifest and permissions

```json
{
  "code": "power",
  "version": "1.0.0",
  "api": "homelander/v1",
  "name": {"uk": "Світло", "en": "Power"},
  "description": {"en": "Outage log and posts to the group"},
  "events": ["schedule:*/1 * * * *", "webhook:meter"],
  "publishes": [{"topic": "power.state_changed", "schema": {"on": "bool", "since": "time"}}],
  "webhooks": [{"name": "meter", "schema": {"voltage": "number[]", "on": "bool"}}],
  "data": {"own": ["power.*"], "read": ["house.address"]},
  "messages": {"send": true, "dm": false},
  "http": ["api.example-grid.ua"],
  "personal_data": [],
  "settings": {"fields": ["…see §5"]}
}
```

- **Own prefix.** Module `power` creates and writes only `power.*` keys, owned by `module:power`
  (the rule `ModuleService.Reserved` already applies to built-in modules).
- **Other data read-only**, listed keys only, including another module's data. `admins`-visibility
  items only when explicitly approved.
- **Personal data** (residents, private messages) only with a declared purpose (`Purposes`, #142). An
  empty list means the module never sees people: names and phones are stripped from its events.
- **Own actor in the audit:** `module:power`, as for built-in modules.
- **No quotas in the manifest.**

**Install and update** are proposals (#149), new kind `module.install`. Any admin can approve. The
admin sees the code, the manifest in plain words ("writes power.*, posts to one topic, calls
api.example-grid.ua") and the last test result; `previewHash` guarantees what is applied is what was
seen. An update that widens permissions (new host, keys, purpose) needs a new approval; a narrower or
equal manifest with new code is a short review of the code diff. Every version is kept; rollback is one
button. A removed module's data stays turned off for a grace period, then is deleted unless an admin
keeps it.

## 4. Host API v1 and events

The module calls the core through a small set of "system calls", JSON in and out, namespace
`homelander_v1`; the core calls the module's single export `on_event(event)`. Functions are only
added; a breaking change is `v2`.

| Call | Does | Checked |
|---|---|---|
| `data.get(key)` | a value, or a table's metadata | key in `own` or `read` |
| `data.set(key, value)` | writes a value, creating it if missing | `own` only; type checked by `DataService` |
| `table.rows(key, filter, limit)` | table rows | `own` or `read` |
| `table.upsert(key, rows)` / `table.delete(key, ids)` | changes rows | `own` only |
| `kv.get(k)` / `kv.set(k, v, ttl)` | the module's private state, not in the data space | — |
| `settings.get()` | settings, already validated against the schema | — |
| `bus.publish(topic, payload)` | an event for other modules (§6) | topic in `publishes`, payload by schema |
| `msg.send(dest, text, buttons)` | a message to a chat or topic through the outbox | `messages.send`; `dest` from settings |
| `msg.dm(user, text)` | a private message | `messages.dm` + a personal-data purpose |
| `http.fetch(req)` | an HTTP request | host in `http`; timeout; response size |
| `log(level, msg, attrs)` | module log entry | §8 |
| `metric(name, value, labels)` | counter or gauge | §8 |
| `now()` / `random()` | time, random numbers | faked in tests |

| Event | When | Carries |
|---|---|---|
| `schedule:<cron>` | on schedule | fire time |
| `group.message` | a message in an accepted group | chat, topic, text, kind; no name or phone without a purpose |
| `bus:<topic>` | another module published | topic, payload, publisher |
| `webhook:<name>` | an outside system called the module's webhook | body (checked by schema), service account |
| `data.changed:<key>` | a key the module reads changed | key, who changed it |
| `settings.changed` | an admin saved settings | new settings |
| `button:<data>` | a button the module sent was pressed | who pressed (id), button data |
| `install` / `upgrade` | install and upgrade | previous version |

A failed event is retried three times, then logged and counted; after N failures in a row the module
is paused and admins are told.

## 5. Settings: a declarative schema, no custom HTML

The manifest describes fields; the panel draws the form from standard components. A module has no HTML
or JS of its own in the panel: safer, and every module looks like part of the panel.

```json
"settings": {"fields": [
  {"key": "topic", "type": "destination", "label": {"uk": "Куди писати"}, "required": true},
  {"key": "min_minutes", "type": "number", "label": {"uk": "Не писати про відключення коротші за, хв"}, "min": 1, "max": 120, "default": 5},
  {"key": "template", "type": "template", "label": {"uk": "Текст повідомлення"}, "vars": ["duration", "since"]},
  {"key": "quiet", "type": "time_range", "label": {"uk": "Тихі години"}}
]}
```

| Field type | Panel component | Module gets |
|---|---|---|
| `text`, `textarea`, `localized_text` | input | string or `{uk, en}` |
| `number`, `bool` | number with bounds, switch | number, boolean |
| `select`, `multiselect` | list of the manifest's options | option value(s) |
| `time`, `time_range`, `schedule` | time, range, schedule pickers | `HH:MM`, pair, cron |
| `template` | text with variables and a preview | template |
| `secret` | write-only field | value to the module only, never in the panel or MCP |
| `destination` | chat + topic among connected chats | opaque destination id |
| `label` | resident label picker | label id |
| `data_key` | data space key picker | key (added to `read`) |
| `house`, `entrance` | pickers from the register | id |

System pickers are what make modules usable: the admin chooses, never types ids. `msg.send` accepts only
a destination chosen in settings. Settings live in `ModuleState.Settings` like built-in modules', are
validated by the core against the schema, and audited; a module may export `validate_settings` for a
friendly error.

The module page in the panel: **Settings**, **Data** (its keys, read-only), **Log**, **Metrics**,
**Versions** (history, rollback). Modules show things to residents only through the data space and the
site pages that read it; no module pages in the cabinet.

## 6. Reactive bus between modules

**Changed 2026-12-27:** modules may also call each other's declared methods and wait for the answer (`methods`, `calls`,
`modules.call`; see the module guide, "Calling another module"). Events stay for telling whoever cares.

Modules talk to each other through events, not calls. Power publishes `power.state_changed`; any module
subscribed to `bus:power.state_changed` reacts.

- The event contract (topic + payload schema) is in the publisher's `publishes`; the core checks the
  payload on publish.
- Subscriptions are visible in the install proposal ("listens to Power: power.state_changed").
- System events (`group.message`, `data.changed`, `webhook:*`) use the same bus.
- Delivery is at least once through a SQLite queue: handlers must be idempotent (the guide says so).
- Loop guard: every event carries a hop count; past 8 hops it is dropped and logged.

This is the base of visual flows (#6): a topic is a block's output, a subscription its input, the
schemas type the wires.

**Inside the core** the bus is [go-vein](https://github.com/igorrius/go-vein) (#183): typed Go events,
non-blocking fan-out, replacing today's single `GroupSink` (group messages reach only penalties).
go-vein drops on overflow and does not survive a restart, so delivery **to modules** goes through the
SQLite queue a go-vein subscriber fills. Event names follow NATS-subject style (`group.message.<chat>`).
**No NATS for now** (one binary, one replica, SQLite, home deployments behind NAT); it becomes another
transport if there is ever a second replica, an out-of-process module or an outside subscriber.

## 7. Webhooks, service accounts and the external read API

A module opens no port. Outside data comes through the core:

```
POST /api/v1/hooks/power/meter
Authorization: Bearer hl_svc_…
{"voltage": [228, 231, 0], "on": false}
→ 202 Accepted   (the module gets webhook:meter)
```

An unknown or disabled module, or a body not matching the manifest's schema, is refused without
calling the module.

**Service accounts** are systems with a token and a clear set of permissions:

| Kind | Created by | Example | May |
|---|---|---|---|
| Building service account | any admin | "Meter in the switch room", "Inverter" | call named webhooks (`hook:power.meter`); optionally read chosen keys |
| Resident's personal token | any verified resident, in the cabinet | Home Assistant at home | read only what the resident sees anyway (`public` + `residents`) |

Tokens are shown once and stored hashed, with a prefix, last use, optional expiry and one-click revoke;
actions are audited as `service:<name>`. A personal token stops working when the resident is
deactivated. Permissions are scopes as for MCP agents, so one permission model covers people, agents,
modules and service accounts.

**External read API:** `GET /api/v1/ext/data/<key>` with the site's visibility rules and `ETag`/`304`;
`GET /api/v1/ext/events?topics=…` (Server-Sent Events) for topics a module marks as visible to
residents; per-token rate limit (`internal/ratelimit`), `429` with `Retry-After`.

**Outbound webhooks** (changed 2026-12-05; first decided against, so as not to push data to domains we
do not control): a module calls another system with `http.send`, only to a host its manifest lists, as an
admin approved at install. The request is saved in the run's transaction, so it leaves only when the run
commits, and a sender beside the event loop delivers it, retrying after 1 min, 5 min, 30 min and 2 h on a
network error, 408, 425, 429 or 5xx. It can be signed (HMAC-SHA256 of `<timestamp>.<body>` with a secret
setting), carries a delivery id for deduplication, and in shadow mode is only logged. Outside systems can
still read the API or the event stream. Devices in the building's own network are reachable only at the
addresses an admin lists (settings key `modules.local_network`) and the manifest lists too; loopback and
link-local addresses never are. An instance behind NAT (`docs/no-domain.md`) takes webhooks only from
its LAN or through a tunnel, which usually suits devices in the building.

## 8. Telemetry

Homelander has none today (no Prometheus or OTel; logs are slog JSON on stderr).

**Module log.** `log(…)` writes to a per-module ring buffer in SQLite (e.g. 10 000 lines or 7 days),
not to the console. Before writing, the core masks phones, e-mails, tokens and `secret` settings and
caps length and rate. The core adds its own entries per run (event, duration, result, host calls,
refused permissions, JS errors and stack), all tied by a `run_id`. Stdout gets only safe metadata
(module, event, duration, error code). Shown in the panel's Log tab and through `module_logs`.

**Metrics.** The core uses the OpenTelemetry Metrics API with a Prometheus exporter: per module runs,
duration histogram, errors, host calls by function, refusals, memory, messages sent; for the core the
outbox and event queues, HTTP, Telegram, MCP calls and SQLite transaction time. Module metrics via
`metric(…)` are namespaced `module_<code>_*`, with capped metric and label counts (a technical guard).
Metrics live in memory: **no history is stored**. `/metrics` is served on a **separate listener**, off by
default (`METRICS_ADDR=:9090`), never on the public server: the Railway private network
(`<service>.railway.internal`), an unpublished Docker port, or a LAN address. Whoever wants history
scrapes it with their own Prometheus, VictoriaMetrics or OTel Collector.

**[PromTop](https://github.com/igorrius/promtop)** reads the same Prometheus format in-process:
`promtop/dash` in the panel behind admin auth (the Metrics tab), `Render` to a PNG for admins in the bot,
and `FormatSummary` with `Notable` (`promtop.summary/v1`) as the answer of `module_metrics` and
`system_health` in MCP; its `analyzing-metrics-with-promtop` skill seeds that part of the guide. History
there is the dashboard's in-memory window (300 samples per series). PromTop needs Go 1.27.3.

**Traces:** `run_id` ties event → module calls → log for v1; OTLP traces later without changing the
module API.

The model uses the same `log`/`metric` in `module_test` during development and `module_logs` /
`module_metrics` (scope `read`) after install, so it can say "the module failed 12 times today because
the grid API answers 503; here is a new version with a retry".

## 9. MCP tools and the process with the admin

The contract lives in the MCP server itself, like `page_guide`, so the model always sees this instance's
API and the admin installs nothing.

| Tool | Scope | Does |
|---|---|---|
| `module_guide` (+ resource `homelander://guide/module`) | `read` | host API, manifest / event / settings schemas, guards, examples, the process |
| `module_list` / `module_get` | `read` | installed modules and drafts, manifests, state |
| `module_draft_save` | `modules` (new) | saves a draft: code + manifest; checks syntax and schema |
| `module_test` | `modules` | runs a draft in the sandbox on a scenario of events with a fake clock; writes, messages and HTTP are recorded, not done |
| `module_propose` | `modules` | install / update proposal; returns `admin_url` |
| `module_logs` / `module_metrics` | `read` | the module's log and metrics |

`module_test` is where quality comes from: reads go to real data within the manifest, writes, messages
and HTTP are returned as a list ("what the module would have done") with the log, metrics, errors, memory
and time. HTTP can be stubbed with canned responses.

The process the guide sets for the model:

1. **Requirements.** What should happen, when, where the signal comes from, where to post, who sees
   the data.
2. **Plan.** The manifest (permissions) in plain words, the settings fields and 2–3 test scenarios;
   wait for the admin's yes.
3. **Code** and save the draft.
4. **Test** until green; show the admin what the module would do.
5. **Propose**; give the admin the link.
6. **Shadow mode** after install: the module runs for real, but its messages go to the admin privately
   until the admin switches it to the group.
7. **Support:** when something is wrong, read `module_logs` / `module_metrics` and propose a new version.

A Claude Code skill on top of the guide is optional; the process can also be an MCP prompt.

## 10. Stages (one PR each)

1. #182 spike QuickJS on wazero → ADR-0003 (this PR).
2. #183 core event bus on go-vein instead of the single `GroupSink`.
3. #184 core telemetry: OTel metrics, internal `/metrics`, PromTop dashboard, `system_health`.
4. #185 runtime, manifest, host API v1, event queue, module log.
5. #186 MCP tools; scope `modules`.
6. #187 install through proposals; module page; shadow mode.
7. #188 messages, HTTP, schedules; the Power module (#5) built end to end by a model.
8. #189 service accounts and webhooks.
9. #190 resident tokens and the external read API.
10. #191 docs (EN + UK): building a module with a model.

Later: visual flows (#6), Go `.wasm` modules and the signed marketplace (#108), OTLP traces, NATS if needed.

## 11. Decisions (2026-12-04)

| Question | Decision |
|---|---|
| Module pages in the cabinet | No: data space only; the standard data output or model-made pages show it |
| Reading another module's data | Yes, via `read`; the main way to interact is the event bus |
| Who approves installs | Any admin |
| Default limits | No quotas in manifests; only technical guards against hangs and leaks |
| Telemetry | OTel metrics + PromTop |
| Metric history | Not stored; internal `/metrics` for one's own Prometheus |
| Bus | go-vein in the core, SQLite queue for delivery to modules; no NATS now |
| Resident personal tokens | Available to all verified residents |
| Outbound webhooks | Yes, since 2026-12-05: `http.send` to the manifest's hosts, queued with the run, retried, optionally signed |
