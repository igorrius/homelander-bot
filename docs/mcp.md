# Connecting an AI agent through MCP

Homelander has an [MCP](https://modelcontextprotocol.io) server at `<PUBLIC_URL>/mcp`. An admin can
connect an AI agent such as Claude or ChatGPT to it; the agent then reads and changes the **data space** and
writes **drafts of the site**: the home page `index.html` at `/` and more pages such as
`contacts.html` at `/contacts`. It never publishes: an admin previews a draft (switching between its
pages) and publishes the whole site in the panel (**Admin → Site → Pages**). Every page an agent
writes carries a visible "Powered by homelander-bot" link to the repository, and loads nothing from
other sites (no CDNs, web fonts, analytics or outside images, which could set third-party cookies); a
draft that breaks either rule is refused. Fonts and libraries the site needs are uploaded as files of
the version. Pages get the visitor's light or dark choice live, and Homelander serves each page
with its own stylesheets and scripts put inside it, minified, so the agent writes them readable
(`page_guide` explains both). A site you upload yourself as a zip is not checked.

By default the site's pages sit under Homelander's own header (with login, registration and the
account menu). A site can instead take the **whole window**: its `homelander.json` says
`"layout": "full"`, and every page then carries the account widget `<homelander-account>`, which
Homelander fills in with **Log in** and **Register** for guests, **My cabinet** (and **Admin panel**
for admins) when signed in, and the language switch. The agent places and styles it to fit the
design; a full-layout draft whose pages lack it is refused. While the page loads, visitors see a plain
loading screen (which the site may colour to match itself), never Homelander's header or built-in home
first. If the site's page does not load, visitors get the built-in home page instead, so they can always
log in.

The browser tab shows each site page's own `<title>`, and the community's name on pages without one
and on Homelander's own pages (cabinet, admin), from the very first moment.

Everything the agent does is done as the admin who connected it, and the audit log shows it as
"*admin* · via MCP (*agent*)".

## Who can connect an agent

Only a user with both **Admin** and **MCP** turned on. Any admin can switch MCP on or off for any
admin, including themselves, on the user card (**Admin → Users → the user → Roles → MCP**). The
switch has no effect without Admin. Only Administrators can use MCP (see [Roles and permissions](guide/people.md#roles)), and every
admin gets a message from the bot when MCP is turned on for someone or an agent is connected.

Turning MCP or Admin off, or disabling the user, disconnects every agent of that user at once; turning
it back on does not bring them back — each agent needs a new approval.

## Connect Claude

1. Turn MCP on on your own user card.
2. In Claude (claude.ai, Claude Desktop or the mobile app): **Settings → Connectors → Add custom
   connector**. Name it, and set the URL to `<PUBLIC_URL>/mcp` (for example
   `https://home.example.org/mcp`). No client ID or secret is needed.
3. Claude opens a Homelander page that asks to log in (phone + code in Telegram, as usual) and then
   shows **"Allow Claude to act as you in Homelander?"** with the address the answer goes to. Check
   that it is `claude.ai` (or `claude.com`), untick anything you do not want the agent to do (see
   [Permissions](#permissions)), then press **Allow**.
4. Ask Claude to look at the data (`data_catalog`) or to design the home page. It reads the page
   guide first, writes a draft and gives you a link like `<PUBLIC_URL>/admin/pages/12` to preview
   and publish.

Claude Code works the same way (`claude mcp add --transport http homelander <PUBLIC_URL>/mcp`); it
uses a loopback address (`http://localhost:<port>/…`) for the answer.

## Connect ChatGPT

1. Turn MCP on on your own user card.
2. Open [chatgpt.com/plugins](https://chatgpt.com/plugins), press **+ → Add custom MCP server**, give
   it a name and set the URL to `<PUBLIC_URL>/mcp`. Choose OAuth if asked; no client ID or secret is
   needed (ChatGPT registers itself). Custom MCP servers are not available on every ChatGPT plan; in
   Business, Enterprise and Edu workspaces an admin may have to allow them first.
3. ChatGPT opens the Homelander login and consent page. Check that the answer goes to
   `chatgpt.com`, then press **Allow**.

ChatGPT uses the fixed callback `https://chatgpt.com/connector_platform_oauth_redirect` because
Homelander returns the issuer (`iss`, RFC 9207) in every authorization response. *(A real ChatGPT
connection has not been tried yet.)*

## Permissions {#permissions}

The consent page lists what the agent asks to do, each with a checkbox:

| Permission | What the agent may do |
|---|---|
| Read (always) | read the data space, site and simple pages, reports and the guides |
| Data (`data`) | create and change data items and rows, set their visibility, upload images, propose deletes ([proposals](#proposals)) |
| Pages (`pages`) | write drafts of the site, of simple pages, of news posts and of advanced polls (questionnaires; never publish; publishing, closing and cancelling one are [proposals](#proposals)) |
| Settings (`settings`) | change the site's name and texts, its languages and their translations, residency statuses, modules and their settings, labels, chats and where notices go, projects' estimates and expenses; turning a module off, deleting a label and leaving a chat need an admin ([proposals](#proposals)) |
| Modules (`modules`) | [build modules](#modules): save drafts, test them in a sandbox, propose installing them; only an admin installs |
| Personal data (`personal`) | see phone numbers in the data space and contacts in modules' own storage (`module_kv`) as they are (without it they are [masked](#masking)); read the ownership register and import owners (`property_export`, `property_import`); tax numbers and sensitive field values only when the connecting person holds `property.sensitive` |
| Housing stock (`stock`) | set up houses, entrances, premises and floor rules; removing premises needs an admin ([proposals](#proposals)) |
| Roles (`roles`) | [read and change roles](#roles-scope): create, rename and narrow them; widening one in use, deleting a held one and giving a role are [proposals](#proposals). Never ticked by default; only an Administrator ticks it |

Untick a permission to keep the agent from it; reading is always allowed. An agent that asks for
nothing in particular (most do) asks for read, data and pages, which is what every agent could do
before permissions existed; agents connected before keep those. **Housing stock**, **Settings**, **Modules**, **Roles** and **Personal
data** are never ticked by default: the consent page shows them unticked, and you tick them when you want the
agent to set up the stock or the community, or to work with roles (connect the agent again to give them to one connected
before).

The agent sees only the tools its permissions allow. If it calls another one anyway, it gets the
error `insufficient_scope` naming the permission it lacks, and nothing changes.

### Masked phone numbers {#masking}

The data space may hold contacts (a table with a `phone` column, a `phone` value). Unless the agent
has **Personal data**, it sees every digit but the last two masked: `+380501234567` becomes
`+••••••••••67`. It can still tell numbers apart, add rows and change other cells; it cannot write a
masked number back (that would lose the real one), so it leaves those cells out. Other tools never
return residents' names or phones. Ticking or unticking **Personal data** is recorded in the audit
log like any permission change.

## See and revoke connected agents

The user card shows **Messengers → Connected agents**: the agent's name, when it was connected and
last used, and its permissions. Untick a permission there to take it away at once (audited as "AI
agent's permissions changed"); to give one back, connect the agent again and leave it ticked.
**Revoke** disconnects it at once (its tokens stop working); connecting again needs a new approval.

## Proposals: changes an admin approves {#proposals}

Some changes are hard to undo or show data to more people, so the agent cannot make them alone. It
**proposes** them, and an admin applies or rejects them in the panel:

- deleting a data item (`data_delete`), a premise (`stock_premise_delete`) or an entrance
  (`stock_entrance_delete`);
- turning a module off (`module_disable`; turning one on happens at once);
- deleting an added language and its translations (`language_delete`);
- installing a module the agent built, or updating it (`module_propose`, see [Modules](#modules)), and removing
  one (`module_remove`);
- deleting a label (`label_delete`) and making the bot leave a chat (`chat_leave`);
- publishing, closing or cancelling an [advanced poll](guide/questionnaires.md) (`questionnaire_publish`,
  `questionnaire_close`, `questionnaire_cancel`);
- applying floor rules that remove premises (`stock_rules_apply`; an Apply that only creates and
  updates happens at once);
- adding permissions to a role someone holds, or that an open invitation or a pending `role_assign` names
  (`role_save`), deleting a role someone holds (`role_delete`) and giving a role to a person (`role_assign`), see [Roles](#roles-scope);
- letting a type of guest pass give more, or deleting one with live passes (`guest_pass_type_save`, `guest_pass_type_delete`), see
  [Roles](#roles-scope);
- opening a [document](guide/documents.md) to everyone, a new file of a public one (`document_save`), and deleting one (`document_delete`);
- merging a person's duplicate account into the one to keep, by two phones (`person_merge`, needs `personal`; see
  [Merging duplicate accounts](guide/people.md#merge));
- showing a data item to more people: `admins` → `residents` → `public` (through
  `data_set_visibility` or `data_set_value`). Making an item visible to fewer people, creating items
  and changing values and rows still happen at once. When `data_set_value` changes a value and widens
  its visibility, the value changes at once and only the visibility waits.

The agent's answer then carries the proposal with a link, which the agent gives you. The admin who
connected the agent also gets a bot message with the link. **Admin → Agents' proposals** lists them
(the navigation shows how many wait, and so does Overview). Not only the admin who connected the agent can
decide: whoever holds the permission the change needs can:

- The page shows what applying does **now**: it is checked against the current data each time the
  page opens (for visibility, from → to and who will see it; for a delete, what is lost).
- **Apply** does it, as you, in the audit log ("Agent's proposal applied", naming the agent). If the
  data changed since you opened the page, nothing happens: the page shows the new version and you
  decide again. If the change became impossible (the item is gone), the proposal is **failed** with
  the reason.
- **Reject** takes an optional comment that the agent reads.

A new proposal for the same item and change replaces the waiting one (**replaced**). A proposal
nobody decides on within 14 days **expires**. Proposals are never deleted. The agent reads its own
proposals and their outcome with `proposal_list` and `proposal_get`; another agent of the same admin
does not see them.

## Modules {#modules}

An agent with the **Modules** permission can build a module for the community with you: a small
JavaScript program that reacts to events (it was installed, its settings changed, a schedule, a
message in a group, a change in the data space, another module's event, a press of a button it sent)
and keeps its own data in the data space. A module may also post to a chat or forum topic you choose
in its settings, and fetch data from the sites its manifest names (HTTPS, public addresses only).
A module can also take data from systems in the building (a meter, an inverter) through its webhooks,
called with a [service account](guide/modules.md#service-accounts) you create in the panel, and open a
topic to residents, whose own systems follow it with their [API tokens](residents.md#api-tokens). Private
messages to people are not supported. A module may also offer residents **actions** ("Open the barrier",
"Status"), each guarded by one of the module's own permissions: they appear in the bot and the cabinet only for
the people whose role holds it ([Permissions for roles](guide/modules.md#permissions)), and the core checks it on
every call. The agent follows the process in `module_guide`:

1. **Requirements and plan.** It asks what should happen and tells you, in plain words, what the
   module will listen to, which data it will write (only keys starting with its code, such as
   `power.*`) and read, and its settings. It waits for your yes.
2. **Draft.** `module_draft_save` checks the manifest, the permissions and the code; nothing runs.
3. **Test.** `module_test` runs the draft in a sandbox on a scenario of events with a fake clock:
   it reads the real data the module may read, but every write, key-value change, event and message
   it sends is only recorded and shown to the agent ("what the module would have done"), with its log
   and metrics. The agent gives the answers of the sites the module calls. Nothing is written or sent.
4. **Proposal.** `module_propose` needs a passing test of the draft as it is. You get a link; the
   proposal page shows what the module may do, the test's result and the whole code. **Apply**
   installs it and turns it on; it is recorded as you in the audit log. If the agent changes the
   draft after proposing, the proposal fails and the agent proposes again.
5. **Updates** are new drafts with a higher version, tested and proposed the same way. While an
   update waits, the installed version keeps running. Its proposal shows the permissions the update
   adds (or that it adds none) and the code changes line by line.

A new module starts in **shadow mode**: its messages go to admins privately (headed with where they
would have gone) until you switch the mode off on the module's page in the panel. Admins have different
duties, so on that page you can also choose labels for shadow mode: its messages then go only to the
chats and people carrying them (say, the admin who builds the module or a test group) instead of every admin. There you also change its settings, read its log and metrics,
turn it off (its data is then not shown on the site or to residents), roll back to an earlier
version and remove it. An agent can ask to remove a module with `module_remove`, a proposal; the
removed module's data waits hidden for 30 days. See [Modules built by AI agents](guide/modules.md#installed).

Once installed, a module acts as `module:<code>` in the audit log. Phones, e-mails, tokens and secret
settings are masked in its log. `module_logs`, `module_metrics` and `module_kv` (its own storage) let the agent see how it is doing
and propose a fix; `module_trace` follows an event from one module to the next. A module that fails ten times in a row is paused, and admins get a bot message.

For admins, [Build a module with an AI agent](guide/build-a-module.md) walks through it step by step on
a weather module: connecting the agent, a request to paste, the plan, the test, the proposal and shadow
mode, with a diagram of how a module works inside.

## Roles {#roles-scope}

An agent with the **Roles** permission helps an Administrator set up who may do what. It acts as the Administrator who
connected it and only ever sees roles, never people: a role shows how many active people hold it, not who. The
tools are `role_list`, `role_get`, `permission_catalog` (every permission a role can grant: the core ones in English
and those of installed [modules](guide/modules.md#permissions), with risky ones marked), `role_save`,
`role_delete`, `role_assign` and `role_unassign`.

- **At once:** creating a role, renaming it, taking permissions from it, deleting a role nobody holds, and
  `role_unassign`.
- **Proposals:** adding permissions to a role in use (someone holds it, whatever their status, or an open invitation
  or a pending `role_assign` proposal names it), deleting a role someone holds, and `role_assign`. Whoever holds the right the change needs decides in
  **Admin → Agents' proposals**, and applying checks again, as that person, that they may give these rights and, unless they
  are an Administrator, are not changing their own roles. Adding a risky permission to a role and an agent's proposal to widen a role in use or to
  give one also alert the Administrators in the bot.
- **The Administrator role is never changed through an agent**: not created, edited, given or taken.
- **Residents**, the role every resident holds automatically, can only have its permissions changed (modules'
  ordinary ones): adding one is always a proposal, removing one happens at once. It is never given,
  taken or deleted, and its holders are counted, never listed.
- **Giving a role** is always a proposal. The admin gives the agent a phone (`+<country code> …`); `role_assign`
  answers the same whether or not anyone has it, and the agent never learns who it is. `proposal_get` shows the phone
  masked and no preview or result, and `audit_list` hides people as targets. The admin sees who has the phone only in
  the panel; once they apply or reject the proposal, its status shows whether someone had that phone. A phone nobody
  has can only be rejected: a proposal never creates an account. With `until` the role
  [ends by itself](guide/people.md#temporary-roles) at that time; for someone who holds the role already the proposal
  changes when it ends.
- **Taking a role from a phone** (`role_unassign`) happens at once and gives the same answer whether or not anyone has
  that phone or held the role. It is a real change all the same: it is in the audit log with the agent's name, so the admin sees
  every such step. An agent that uses it on the connecting admin's own phone, for a role that admin holds, is refused,
  because an agent changes no roles of the admin who connected it.

- **Types of [guest passes](guide/people.md#guest-passes)** (`guest_pass_type_list`, `guest_pass_type_save`,
  `guest_pass_type_delete`): a change that only narrows a type, a new type that is off, and deleting one without live passes happen at
  once. What lets people do or give more, and deleting a type with live passes, is a proposal. The agent sees how many passes
  live, never whose, and issues none. The tools need the **Guest passes** module on (`module_enable`, code `guestpasses`).

More in [Roles and permissions](guide/people.md#agents-and-roles).

## Other agents

To keep strangers from registering a fake "Claude" that sends approvals to their own server,
Homelander accepts only agents whose answer address is on an allow-list. The default list is:

```
https://claude.ai/api/mcp/auth_callback
https://claude.com/api/mcp/auth_callback
https://chatgpt.com/connector_platform_oauth_redirect
http://localhost:*
http://127.0.0.1:*
```

`*` stands for any port and is allowed only for `localhost` and `127.0.0.1` (local tools such as
Claude Code). To allow another agent, set `MCP_REDIRECT_URIS` to the full comma-separated list,
including the defaults you want to keep, and restart:

```
MCP_REDIRECT_URIS=https://claude.ai/api/mcp/auth_callback,https://claude.com/api/mcp/auth_callback,https://chatgpt.com/connector_platform_oauth_redirect,http://localhost:*,http://127.0.0.1:*,https://agent.example/oauth/callback
```

## What the agent can do

| Tool | What it does |
|---|---|
| `data_catalog`, `data_get` | read data items (values, tables with rows) |
| `data_set_value`, `data_create_table`, `data_update_table_columns` | create and change items |
| `data_rows_upsert`, `data_rows_delete` | change table rows |
| `data_set_visibility` | set who reads an item (`public`, `residents`, `admins`); showing it to more people is a [proposal](#proposals) |
| `data_delete` | propose deleting an item and its rows (an admin [applies it](#proposals)) |
| `stock_guide` | how the housing stock works and how to set it up from photos, floor plans or tables (also the resource `homelander://guide/stock`) |
| `stock_overview`, `stock_house_get` | read houses, entrances, saved rules and premises (numbers, types, floors, areas, rooms); never people |
| `stock_rules_preview` | what applying rules would do: numbers to create, update and remove, numbers by entrance; changes nothing |
| `stock_house_save`, `stock_entrance_rename`, `stock_premise_save` | create and change houses, name entrances, create and change single premises |
| `stock_import` | create and update premises from CSV text in the [import format](guide/stock.md#import); a dry run unless `dry_run` is false |
| `fields_list`, `fields_save` | read and define [additional fields](guide/property.md#additional-fields) of ownership records (registry numbers); defining needs `settings` |
| `property_export` | the ownership register as CSV (owners' names, shares, starts, exported fields; no scans), audited; needs `personal` |
| `property_import` | [import owners](guide/property.md#import) and field values from CSV (a register extract, an old table, another instance's `property_export`): a dry run unless `dry_run` is false; new records wait for a check with a scan; needs `personal` |
| `stock_rules_apply` | save a house's rules and make its premises; a [proposal](#proposals) when it would remove premises |
| `stock_premise_delete`, `stock_entrance_delete` | propose deleting a premise or an empty entrance |
| `site_get`, `site_save` | read and change the community's name and welcome text per language, its language, the built-in home page's cards, the residents' phone menu (`mobile_menu`: the middle button and the order of the rest) and the site's icon (`icon_asset_id`: an image uploaded with `asset_upload`; `0` returns the default icon) |
| `language_list`, `language_enable`, `language_disable` | see which [languages](guide/site.md#languages) the community uses and turn one on or off; texts in a language turned off are kept, and agents write only the languages that are on |
| `language_add`, `language_strings_get`, `language_strings_save`, `language_validate` | [add a language](guide/site.md#add-a-language) the system does not ship and translate the site's and the bot's texts into it, part by part; each text is checked (placeholders, plural forms) |
| `language_delete` | propose deleting an added language and its translations |
| `status_list`, `status_save` | read, create, change and archive residency statuses (owner, tenant…), and turn each one's [label by status](guide/chats.md#labels-by-residency-status) on or off (`auto_label`) |
| `module_list`, `module_enable`, `module_disable` | list the modules (built-in ones, modules built with an agent, with the methods others may call, and their drafts) and turn a built-in one on; turning one off is a [proposal](#proposals) |
| `module_guide` | how to [build a module](#modules) with the admin: the process, the manifest, events, settings, the host API, limits, an example (also the resource `homelander://guide/module`) |
| `module_get` | an installed module (manifest, code, state, settings with secrets hidden) and its draft with the last test |
| `module_draft_save`, `module_test`, `module_propose` | save a module's draft, run it in the sandbox on a scenario of events, propose installing it |
| `module_remove` | propose removing an installed module (its data waits hidden for 30 days) |
| `module_logs`, `module_metrics` | an installed module's log (masked) and its metrics of the last minutes |
| `module_map` | how the installed modules depend on each other: events, data and calls between them, the rules that open requests, and the links that are broken |
| `module_trace` | chains of module runs of the last 7 days: what started each, which modules got it, what each did, how long it took and where it failed |
| `module_kv` | an installed module's own storage (kv), read only: keys with sizes, totals and limits, or one key's value (phones, e-mails, tokens and secret settings in it masked unless the agent has the personal scope) |
| `module_files` | the photos and PDFs people attached in an installed module's forms: name, size, who and when, with a link that opens for about an hour (each opening is journaled); how much the module keeps |
| `module_settings_get`, `module_settings_save` | read a module's settings with what each means, and change some of them (feed, penalties, pages, projects, vehicles, pets, the doorbell, and every module you installed; a secret setting is filled only in the panel) |
| `vehicles_stats` | the [Vehicles](guide/vehicles.md#modules) module's numbers: cars, owners, plates and the "call the owner" calls by day with the answer rate; never names, phones or plates |
| `pets_stats` | the [Pets](guide/pets.md#mcp) module's numbers: pets by kind, owners, codes and tags, and the calls about found animals by day with the answer rate; never names, phones, descriptions or photos |
| `doorbell_stats` | the [Doorbell](guide/doorbell.md) module's numbers: rings by day, answered, missed, spam; never who visited whom |
| `doorbell_point_list`, `doorbell_point_save`, `doorbell_point_remove` | the places with a shared QR code (entrances, houses, gates, barriers): read them with their bare codes and the actions modules offer, add or rename one, choose whether its code rings and [what it opens](guide/doorbell.md#actions); removing one is a [proposal](#proposals) |
| `sign_guide` | how to design a printed sign with a QR code: the [template's format](guide/sign-format.md) (also the resource `homelander://guide/sign`) |
| `sign_template_list`, `sign_template_get`, `sign_template_save`, `sign_template_delete` | read the designs of signs, and add, change or delete [the community's own](guide/doorbell.md#designs), for every house or one, for entrances or flats' doors |
| `community_life` | the numbers of the Overview's [Community life](guide/index.md#overview): apartments with residents by day and the entrances with the fewest, chat messages by day and topic, how many people write and how many of them are not registered, cars and calls, open requests; never names, phones, plates or texts |
| `requests_setup_get`, `requests_stats` | the [Requests](guide/requests.md#mcp) module's setup (categories with their teams, urgency levels, processes) and numbers: open and closed requests by category, urgency and step; never a request, a name or a text |
| `requests_category_save`, `requests_urgency_save` | create, change or archive a request category (its team, how new requests are handed out, a label to post them to, whether residents may file) or an urgency level; needs `settings` |
| `requests_rule_save`, `requests_rule_try`, `requests_rule_delete` | the [rules](guide/requests.md#rules) that open requests from modules' events. A rule is saved turned off; turning one on or changing one that is on is a proposal; needs `settings` (`requests_rule_try` only `read`) |
| `requests_deadline_save`, `requests_deadline_delete`, `requests_work_hours_save` | the [deadlines](guide/requests.md#deadlines) of requests: how long a step or the whole request may take and what happens then, and the working hours they count; needs `settings` |
| `requests_guide`, `requests_process_get`, `requests_process_validate`, `requests_process_save` | how a request process is built (steps, moves, fields, conditions, approvals), read a process with its draft and versions, check a graph, save a draft; saving needs `settings` |
| `requests_project_list`, `requests_project_link`, `requests_project_unlink`, `requests_project_create` | [requests done in a project](guide/requests.md#projects): list the projects requests can move into or a project's requests, move requests (by number) into a project or a stage, take one out, make a draft project of requests; needs `personal` |
| `project_list` | the [projects](guide/projects.md) with their status and what each keeps (estimate, expenses) |
| `project_estimate_get`, `project_estimate_save` | a project's [estimate](guide/projects.md#estimate): lines, plan and fact by stage, and the expenses with the line each pays for (never the receipts or who recorded them); switch it on, add, change and delete lines, let a collection's target follow it, attach a contractor's quote; needs `settings` |
| `project_expense_save`, `project_expense_delete` | record a bill's rows as [expenses](guide/projects.md#expenses), each on its estimate line, with the bill attached, correct one with a reason, delete one with a reason; needs `settings` |
| `person_merge` | propose to [merge a duplicate account](guide/people.md#merge) into the one to keep, by the two phones the admin gives; always a proposal, the answer never names the people; needs `personal` |
| `requests_process_publish` | publish a process draft as a new version, optionally moving open requests with a step mapping: a [proposal](#proposals); needs `settings` |
| `meeting_list`, `meeting_get`, `meeting_create`, `meeting_save`, `meeting_file_upload`, `meeting_sheet` | prepare a [general meeting](guide/meetings.md): its texts, agenda, settings and files, and look at the voting sheet people get; changing one needs `pages` |
| `meeting_start`, `meeting_close`, `meeting_cancel`, `meeting_delete` | start, close or cancel a voting, delete a draft: always a [proposal](#proposals); needs `pages` |
| `meeting_voters`, `meeting_voter_sheet` | who votes with their shares and weights, and one owner's filled-in sheet; needs `personal` |
| `meeting_results`, `meeting_turnout` | the count of a voting, and which premises took part (never how they voted) |
| `meeting_remind` | have the bot remind those who can vote in the cabinet and have not yet, once a day at most; needs `pages` |
| `meeting_protocol_get`, `meeting_protocol_save` | the [minutes](guide/meetings.md#protocol) as a PDF or what the board wrote in them, and filling them in; saving needs `pages` |
| `meeting_vote_list` | the PDF with who voted and how; needs `personal`, every one is recorded |
| `meeting_sends_get`, `meeting_sends_save`, `meeting_send_now` | which of a voting's reports go to which chats and when; changing the rules and sending now are always [proposals](#proposals) and need `pages` |
| `meeting_owners_total` | say how many co-owners there are, for questions counted one owner, one vote; needs `pages` |
| `meeting_find_voters`, `meeting_ballots` | who a sheet belongs to, and the votes entered; needs `personal` |
| `document_list`, `document_upload`, `document_upload_link`, `document_save`, `document_sections_save`, `document_delete` | the community's [documents](guide/documents.md): read the list, send a file or get a one-time link to upload a big one, add and change documents, set the sections; opening one to everyone, a new file of a public one and deleting are [proposals](#proposals); changing needs `data` |
| `meeting_scan_upload`, `meeting_ballot_add`, `meeting_ballot_scans`, `meeting_ballot_annul` | enter a paper sheet with its scan, or annul a vote entered by mistake; needs `personal` |
| `label_list`, `label_save`, `label_delete` | read [labels](guide/chats.md#labels) with the chats and topics they hang on, create and rename them; deleting one is a [proposal](#proposals). Labels with `status_id` are [kept by the system per residency status](guide/chats.md#labels-by-residency-status): they cannot be renamed or deleted |
| `notifications_save` | choose who gets one kind of the system's notices (new applications, withdrawn consents, module problems): nobody, every admin, or some labels |
| `chat_list` | read the chats and channels the bot is or was in, with their state, the bot's rights, topics and labels; never messages or members |
| `chat_accept`, `chat_mute`, `chat_set_labels` | accept a new chat, mute or unmute one, set the labels of a chat or a topic |
| `chat_leave` | propose that the bot leave a chat |
| `audit_list` | read the [audit log](guide/index.md#audit-log) of the parts the agent can manage (data, pages, site and statuses, housing stock, labels, chats, modules, proposals, news posts), filtered by target, action or area, time, agents only or this agent only; never people's records, votes or logins, and other admins only as "another admin" |
| `feed_list` | read the [news feed](guide/modules.md#feed)'s posts, drafts and published, with their text, flags and labels |
| `feed_create_draft`, `feed_update_draft` | write and change draft news posts (text, image, important, until when pinned, labels); an admin publishes them in the panel and nothing reaches chats before that; published posts are not changed |
| `questionnaire_guide` | how to build an advanced poll (a questionnaire): the process, question types, conditions, who fills it in, settings, results (also the resource `homelander://guide/questionnaire`) |
| `questionnaire_list`, `questionnaire_get` | read the [advanced polls](guide/questionnaires.md): form, audience, settings, state and counts |
| `questionnaire_save_draft`, `questionnaire_validate` | write a draft questionnaire from a description, a photo of a paper form or another form tool, and run every check publishing runs; open questionnaires are not changed |
| `questionnaire_publish`, `questionnaire_close`, `questionnaire_cancel` | propose publishing a draft, or closing or cancelling an open questionnaire (an admin [applies it](#proposals)); the answers are read with `report_data` / `report_file`, kind `questionnaire`, never with texts, phones or names |
| `role_list`, `role_get`, `permission_catalog` | read [roles](#roles-scope) with how many people hold each (never who), and every permission a role can grant, the modules' included; needs `roles` |
| `role_save`, `role_delete`, `role_assign`, `role_unassign` | create, rename and narrow roles and delete one nobody holds at once; widening a role in use, deleting a held role and giving a role are [proposals](#roles-scope); `role_unassign` takes a role from a phone you give it, at once and audited; needs `roles` |
| `guest_pass_type_list`, `guest_pass_type_save`, `guest_pass_type_delete` | read and set up the types of [guest passes](#roles-scope); widening a type or deleting one with live passes is a proposal; needs `roles` |
| `proposal_list`, `proposal_get` | read the agent's own proposals: status, what they would do, the admin's comment and the result |
| `asset_upload` | upload an image for image values and cells |
| `asset_list`, `asset_delete` | list uploaded files and whether anything uses them; delete one nothing uses |
| `page_validate`, `simple_page_validate` | run every check of a site draft or a simple page text without saving (for a simple page also its anchors, numbering warnings and what publishing still needs) |
| `site_settings_get`, `site_settings_save` | read and change the published site's own settings, declared in its `homelander.json` (a holiday theme by dates, a banner text); pages read them as the data item `site.settings` |
| `page_guide` | how a page is built here (also the resource `homelander://guide/page`) |
| `page_list_versions`, `page_get_version` | read site versions, their pages (with addresses) and files |
| `page_create_draft`, `page_update_draft`, `page_copy_to_draft` | write drafts (`page_update_draft` takes the draft's `updated_at`, see below) |
| `simple_page_guide` | how simple pages are written: Markdown, numbering and anchors (also the resource `homelander://guide/simple-page`) |
| `simple_page_list`, `simple_page_get`, `simple_page_list_versions` | read simple pages (`/p/<slug>`), their editions and drafts |
| `simple_page_create`, `simple_page_create_draft`, `simple_page_update_draft` | create a simple page and write its drafts |
| `report_guide` | how to make a custom report, poster or presentation from the reports, with the required credit (also the resource `homelander://guide/report`) |
| `report_list` | the [reports](guide/reports.md) the community has now: polls (both kinds), projects, votings of general meetings, the register, coverage, with their levels and files |
| `report_data` | one report's data as JSON at the open or closed level (premises only, no names or phones) |
| `report_file` | Homelander's own PDF, PNG card, SVG or CSV of a report |
| `system_health` | how Homelander itself is doing, from its own [metrics](configuration.md#metrics) of the last minutes: by default only what stands out (errors, a restart, a growing queue); with `metrics` (name globs such as `homelander_outbox_*`) their rates, quantiles and trends |

Every data item has a **visibility**:

- `public` — anyone, guests too; pages read it from `/api/v1/public/data`.
- `residents` — signed-in residents and admins. A page cannot ask for it (it runs in a sandbox
  without the visitor's session): the site header sends it to the page in a `homelander:data`
  message (see `page_guide`, section 3). Homelander adds a small script to every page it serves
  that asks for it with a one-time code from the frame address and a private `MessageChannel`, so
  the data reaches only the page the header opened: if the frame goes to another document (for
  example a link without `target="_top"`), nothing more is sent there. Images of such items come
  as signed links that work for about an hour.
  The same message tells the page where a signed-in viewer lives (`viewer.homes`: house,
  entrance, floor and type of each of their premises, never the premise number), so a page can
  show the visitor's own entrance first.
- `admins` — only admins, in the panel and through MCP; never served to the site.

Built-in modules keep their own items: the information feed owns every key starting with `feed.`
and publishes the latest 20 posts, plus any post still pinned, as the table `feed.posts`
(`residents` by default; columns `important`, `pinned` and `until` mark important posts). Such items
carry an `owner` (`module:feed`) and are read-only for the agent except their visibility; new keys
under a module's prefix are refused (`key_reserved`). Items of a module that is turned off stay in
the database but are not served to the site.

New items are `admins` unless the agent or the admin sets another visibility. A published page can
show `residents` data to any logged-in resident (and its script could pass it on, for example in a
link it opens), so publish only pages you have looked at.

**Simple pages** (the Pages module) are Markdown text in Homelander's own design at `/p/<slug>`,
such as the house chat rules. Each has drafts and numbered editions; numbered items get stable
anchors (`#3.2`) that links and other modules cite. The agent writes drafts; an admin publishes,
rolls back and deletes them, and only an admin changes who can read a published page. The Pages
module keeps the public item `pages.list` (published public pages with their links).

**Reports.** The agent reads the same four [reports](guide/reports.md#ai) the panel draws — polls,
projects, the register of ownership and who is in Homelander — so it can make custom ones: slides for
the general meeting, a poster for the notice board, a dashboard. `report_list` says what there is now
(drafts and cancelled polls are left out; the register only while Property is on); `report_data` gives
a report as JSON at the **open** level (what residents may see) or the **closed** one (admins and the
team); `report_file` gives our own PDF, PNG card, SVG or CSV. Reports are built in Ukrainian or English, only in those the community uses; with neither on, in English. A report is about premises: no names or
phones at either level. The report guide asks the agent to put a visible **"Powered by Homelander"**
credit with the repository link on everything it makes, to keep per-flat data off the public site,
and to write in the community's language. Every `report_data` call goes to the audit log as "Report
data read by an AI agent", and closed-level files as "Closed report downloaded", both via MCP. The
server draws one report at a time: when it is busy, the agent is told to try again in a minute.

**Two writers of one draft.** `page_update_draft` and `simple_page_update_draft` take the draft's
`updated_at` as the agent last read it. If another agent, or another chat with the same agent, changed
the draft since, the call fails with `conflict` and changes nothing; the agent reads the draft again
and redoes its change on top. So two writers never silently overwrite each other's files.

There is no tool to publish, unpublish or delete a page version or a simple page edition. Page names `admin`, `login`,
`register`, `oauth`, `site`, `api`, `mcp`, `healthz`, `my`, `p`, `assets`, `telegram`, `favicon`, `robots`
and `sitemap` are reserved. `projects` is the address of the [Projects](guide/projects.md#on-the-site)
module's default list: a draft may not add `projects.html` unless the published site already has it,
and then that page wins over the default list. `data_set_value` takes `url` and `phone` values as well.

## Technical notes

- OAuth 2.1 with PKCE (S256), Homelander as its own authorization server: metadata at
  `/.well-known/oauth-protected-resource/mcp` and `/.well-known/oauth-authorization-server`,
  dynamic client registration at `/oauth/register`, tokens at `/oauth/token`, revocation at
  `/oauth/revoke`. The consent page is `/oauth/authorize` in the web app. Authorization responses
  carry `iss` (RFC 9207). The `resource` parameter may be the MCP URL or the server origin.
- Scopes: `read`, `data`, `pages`, `stock`, `settings` (`scopes_supported` in both metadata documents). A request
  without `scope` gets `read data pages`; the admin may untick what was asked and tick what was not
  (`stock`, `settings`); the token answer returns the granted `scope`.
- Access tokens last 1 hour, refresh tokens 30 days and are replaced on every use. A replaced
  refresh token that comes back more than 30 seconds later means the token chain leaked: the agent
  is disconnected. A new approval ends the tokens of the earlier one. Only hashes of codes and
  tokens are stored.
- At most 300 MCP requests a minute per connected agent; 30 requests a minute per address on the
  OAuth endpoints.
