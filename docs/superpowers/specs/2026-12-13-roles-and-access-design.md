# Roles and access: staff who serve residents

- **Date:** 2026-12-13
- **Status:** Draft for the owner's review. Stage 2 built 2026-12-14; owner decisions D1–D3 (below) were built as the recommended defaults on 2026-12-14, the owner card is still open (a decline is a one-line revert)
- **Decision record:** [ADR-0004](../../adr/0004-rights-come-from-roles-residency-makes-a-resident.md)
- **Product design (Ukrainian, with the owner's answers):** the Claude Doc "Рольовий доступ (RBAC) у Homelander: solution design"
- **Replaces:** the operator role of #369 (`users.is_operator`, `internal/httpapi/roles.go`)
- **Later, not here:** temporary users (#412), the service desk (a separate core module on top of roles), roles limited
  to a house or section, agents for people who are not administrators.

## 1. Intent

Homelander treats every person as a resident. Access to the admin panel has two settings (admin or operator), and
"no role" means a person who can sign in but do almost nothing. The people who serve a building (a manager, an
engineer, an accountant, a concierge) don't fit. They need part of the panel, not all of it. Modules need to know what
the person who pressed a button may do.

Trigger: a community admin asked to let a "Manager" publish news and see poll results, and to let a "Chief engineer"
handle requests. The owner widened it: build a proper, flexible role system now, managed in the admin panel, so that
modules and agents use it too. The system is for every community, not one: build it right, not to one community's
wish list.

Success:

- an administrator makes a role from a catalog of permissions, gives it to a person, and that person sees and can do
  exactly that, in the panel, the cabinet and the bot;
- a module can ask "may the person who pressed this do X?";
- today's administrators notice nothing after the upgrade.

Anti-goals (a failure even if it works):

- two places that can disagree about the same fact (a flag and a residency, a client list and a server list);
- a way for a hijacked account or an agent to hand out more rights than it holds;
- admins flooded with alerts about routine role changes;
- an MCP tool that says who lives where.

## 2. Approaches

1. **Roles are sets of permissions from a fixed catalog; the admin composes them (chosen).** The core owns the
   catalog. Modules add their own permissions. A person may hold several roles, and their rights are the union.
2. **More fixed roles** (admin, operator, manager, …). Rejected: job titles differ between communities and countries,
   and every new need is a release.
3. **Labels that grant rights.** Rejected: labels route messages and are handed out freely, so they would become a
   quiet way to give rights. Today's label "grants" (#235, access fields in module settings) stay as they are, for
   module actions only.

For residents, two options were weighed: a "Resident" role, or residency as the fact. **Residency is the fact**
(owner, 2026-12-13). A status (owner, tenant, …) belongs to one premise, and a role belongs to the whole person. A
person can own flat 5 and rent flat 12. A role cannot say that.

## 3. Model

Rights have two independent sources:

| | Residency | Role |
|---|---|---|
| Who | residents | staff and administrators |
| Applies to | one premise | the whole person |
| Gives | voting, residents' data, a place in per-premise reports | parts of the panel, staff actions in the bot, module permissions |
| Set by | an approved application (premise + status) | an administrator in the panel (or an agent's proposal they apply) |

- **Resident** = an active person with at least one residency. `users.is_resident` is removed and computed when the
  user is loaded, never stored.
- **Staff** = an active person with at least one role.
- **Administrator** is the one system role: it holds every permission, including every module permission, now and
  later. It cannot be edited or deleted. `users.is_admin` becomes this role.
- **Residents** (owner, 2026-12-14; [ADR-0004 amendment](../../adr/0004-rights-come-from-roles-residency-makes-a-resident.md#amendment-2026-12-14-the-automatic-residents-role))
  is the second system role, key `resident`. Every resident holds it automatically: computed from residencies, never
  stored, never in `User.Roles`, so it makes nobody staff and counts for no escalation rule. It holds only modules'
  ordinary (not risky) permissions, so a status still gives no panel rights; its name is fixed, it can't be deleted
  or given by hand, and it has no label. `GET /admin/roles` counts residents as its holders and marks it
  `automatic`; its holders list is empty.
- No default Operator role (owner: it was a stub, no community has operators). No role templates (owner: job titles
  differ; admins make their own).
- Statuses never give panel rights (owner, Q8).
- Rights apply to the whole community. Limiting a role to a house or section is later (owner, Q5).
- Project teams (`project_perms.go`, ticks Project / Work / Money) stay as they are: they are rights on one project.
- A person with neither a residency nor a role can sign in and see their profile only. An invitation can't create
  such a person (§6).

### 3.1 Role labels

Each role has a system label, like the labels residency statuses keep (`status_labels.go`, `labels.residency_status_id`).
`labels.role_id` points to the role. The label follows the role's name and hangs on exactly the role's holders.
Admins can route messages and notices to it ("all managers"). The direction is one way: **role → label, never
label → role**. A label gives no rights.

## 4. Permission catalog

The core owns the catalog. Each permission has a key, a group, a name and description per language, and a risk
flag. The first version:

| Group | Key | Opens |
|---|---|---|
| People | `people.view` | the people list and cards: name, premises, roles |
| People | `people.contacts` ⚠ | phones and messenger contacts, everywhere they appear (§5.4) |
| People | `people.manage` | invite, change, disable a person; their residencies |
| People | `applications.review` | registration applications and group join requests |
| People | `property.manage` | ownership, powers of attorney, documents, checks |
| People | `people.erase` ⚠ | erase a person's data |
| People | `roles.assign` ⚠ | give and take roles (rules in §8) |
| Communication | `feed.publish` | news posts, with photos, to chosen chats and topics |
| Communication | `polls.manage` | create and close polls |
| Communication | `polls.results.view` | poll results and turnout |
| Communication | `questionnaires.manage` | questionnaires and their answers |
| Communication | `chats.manage` | chats, topics, chat labels |
| Communication | `pages.manage` | simple pages (rules and the like) |
| Communication | `invite.send` | the "invite residents" post to chats |
| Community work | `penalties.manage` | penalties and appeals |
| Community work | `projects.manage` | projects and collections |
| Community work | `vehicles.manage` | vehicles and calls to owners |
| Community work | `reports.view` | community reports |
| System | `roles.manage` ⚠ | create and change roles |
| System | `stock.manage` | houses, entrances, premises |
| System | `labels.manage` | labels, residency statuses, custom fields |
| System | `site.manage` | site, menu, languages, texts |
| System | `modules.manage` ⚠ | modules, proposals, module settings |
| System | `data.manage` | the data space |
| System | `notifications.manage` | who gets system notices |
| System | `privacy.manage` ⚠ | consents, erasure requests, bulk exports of personal data |
| System | `backups.manage` | backups |
| System | `audit.view` | the audit log, metrics, system health |
| System | `integrations.manage` ⚠ | MCP agents and service accounts |

⚠ = risk flag: shown apart in the role editor with a warning, and adding one to a role alerts the administrators (§8).
**D1 (built as recommended, 2026-12-14, owner card open):** `modules.manage` is risk-flagged too, because a module reads
and changes community data: seven flagged keys in all (`people.contacts`, `people.erase`, `roles.assign`, `roles.manage`,
`modules.manage`, `privacy.manage`, `integrations.manage`). An invitation for a role that holds any of them needs a phone.

Rules:

- **Dictionaries every staff role reads.** Houses, entrances, premises, stock, statuses, labels, fields, the
  community, the overview summary, the list of modules that are on, and assets open for `GET` to anyone with any
  role. These are today's `operatorReads`. In the code this is the pseudo-permission `staff` ("holds any role"),
  never shown in the editor.
- **Default deny.** Every admin route names its permission. A test fails when a route has none or names an unknown
  one (§5.2).
- **Module permissions** are `module:<code>.<key>` (§9). Only the module's manifest adds them, and they show in the
  editor under the module's name.
- **Implied reads (my call).** A permission may imply others, declared in the catalog: every `*.manage` implies
  the reads of its own area, `polls.manage` implies `polls.results.view`, and `people.manage`,
  `applications.review`, `roles.assign`, `property.manage` and `projects.manage` imply `people.view`, and `privacy.manage` implies `people.contacts`. `Can()` works on the *effective* set (roles'
  permissions plus what they imply), and the no-escalation rules of §8 compare effective sets too. The role editor
  ticks an implied permission and greys it out. A route still names exactly one permission. A page that links
  across areas (penalties to a person's card) shows the link only when the person may open it.
- A permission key, once released, is never renamed. A retired key is removed from every role by a migration, which
  logs the removal.

## 5. Checks

### 5.1 One function

```go
// domain
type Permission string
func (u User) Can(p Permission) bool  // active, and p ∈ union of the person's roles; Administrator: always
func (u User) Resident() bool         // active, and at least one residency (loaded with the user)
func (u User) HasRole() bool          // active, and at least one role (the `staff` pseudo-permission)
```

`Users.Get`/`GetByPhone`/session load fill `User.Roles` (ids and keys), `User.perms` (a set) and `User.resident`.
That is one query per load with joins, not one per check. `Staff()`, `ActiveStaff()`, `Role()`, `IsAdmin`,
`IsOperator` and `IsResident` are removed, so the compiler finds every call site.

`MCPEnabled()` becomes `IsMCP && Can(everything)`. In practice that means "holds Administrator", because agents
for people who are not administrators are later (owner, Q7).

### 5.2 HTTP

`RegisterAdmin` takes a route table whose values carry the permission:

```go
routes := map[string]adminRoute{
    "GET /api/v1/admin/users":       {perm: domain.PermPeopleView, fn: h.listUsers},
    "POST /api/v1/admin/invitations": {perm: domain.PermPeopleManage, fn: h.createInvitation},
    "GET /api/v1/admin/houses":      {perm: domain.PermStaff, fn: h.listHouses},
    ...
}
```

`RequirePermission(p)` answers 401 to nobody signed in and 403 to anyone without `p`. `RequireAdmin`,
`RequireStaff`, `roles.go` and `OperatorRoute` are deleted.

Tests:

- every route in the table has a known permission (default deny);
- a golden file `testdata/admin_route_permissions.txt` ("METHOD path → permission", sorted) makes every change of
  access show in the diff;
- a person with no role gets 403 on every admin route; a person with role R gets 2xx/4xx-not-403 exactly on the
  routes of R's permissions (table-driven over all routes).

The 263 routes fall into areas (users 29, property 28, simple-pages 17, penalties 17, questionnaires 15, modules 15,
chats 13, projects 12, premises 12, polls 12, feed 10, …). Mapping them is mechanical: one area mostly maps to one
permission, and the exceptions of today's `adminOnly` list become their own permissions (`people.erase`,
`privacy.manage` for the CSV exports, section settings under the section's permission). Where an area has reads and
writes with different audiences (polls: manage vs results), the route's permission says which. Phones are fields, not routes: §5.4.

### 5.3 Domain call sites

Each `Staff()` / `IsAdmin` / `IsResident` check becomes a named permission or `Resident()`:

| Where | Today | Becomes |
|---|---|---|
| `poll_service.go` eligibility, poll lists | `IsResident` + residency status | `Resident()` + residency status (the flag goes; the double source of truth with it) |
| `questionnaire_service.go`, `questionnaire_notify.go` | `IsResident` filter | the computed resident filter (SQL `EXISTS` on residencies) |
| `data_service.go` `CanReadResidents` | `IsResident \|\| Staff()` | `Resident() \|\| HasRole()` (owner, Q6: staff read the resident cabinet, read-only) |
| `vehicle_call.go` `canCall` | `IsResident \|\| Staff()` | `Resident() \|\| Can(vehicles.manage)` |
| `project_service.go`, `project_perms.go`, `project_contributions.go` | `Staff()` | `Can(projects.manage)`; `IsResident` → `Resident()` |
| `chat_service.go` | `Staff()` | `Can(chats.manage)` |
| `penalty_service.go` | `Staff()` | `Can(penalties.manage)` |
| `report_cards.go`, `report_library.go`, `report_cards_bot.go` | `Staff()` | the permission of the card's kind (my call): poll cards `polls.results.view`, questionnaire cards `questionnaires.manage`, the ownership register `property.manage`, community reports `reports.view` |
| `poll_report.go`, `poll_bot.go` report row | `Staff()` | `Can(polls.results.view)` |
| `questionnaire_files.go` | `Staff()` | `Can(questionnaires.manage)` |
| `simple_page_read.go` drafts | `Staff()` | `Can(pages.manage)` |
| `health_bot.go` | `IsAdmin` | `Can(audit.view)` |
| `user_leave.go`, `module_members.go` "never remove staff" | `Staff()` | `HasRole()` |
| `users_service.go` `guardStaff` (edit, disable, move out, phone change of an admin or operator) | the actor must be an admin | the actor must hold, in their effective set, every permission the target holds (my call: the no-escalation rule applied to acting on people). A "Manager" with `people.manage` can't disable an Administrator or anyone with more rights |
| erasing a person who holds roles (`user_leave.go`, today "must lose their role first") | refused | still refused until their roles are taken off (my call: erasure stays a deliberate two-step) |
| penalty appeals (`penalty_appeal.go`), vehicle escalations (`vehicle_notify.go`): `UserFilter{Staff: true}` | every admin and operator | holders of `penalties.manage` / `vehicles.manage` (my call). The settings that say "admins" are relabelled "people who manage penalties / vehicles" |
| `users_service.go` role changes | `IsAdmin` / `IsOperator` | the role service (§8) |
| `privacy_export.go` | `IsResident`, `IsAdmin` | `Resident()`, role names |
| `oauth.go`, `mcp_auth_service.go` | `IsAdmin`, `MCPEnabled()` | `MCPEnabled()` as in §5.1 |
| `notices.go` `NoticeToAdmins` | every active admin | every active holder of Administrator (unchanged meaning). Other audiences use a role's label through the existing `NoticeToLabels` |
| bus payloads `user.deactivated`, member events `resident` | `IsResident` | `Resident()` at the moment of the event |

The builder greps the remaining call sites. Each one is a deliberate choice of permission. None falls back to "any
role".

### 5.4 Phones and messenger contacts (`people.contacts`)

`people.contacts` is the one permission that hides **fields**, not routes. The owner chose (2026-12-13) that it
applies **everywhere in the panel and the bot**, not only on the people list.

- **Personal contacts** are a person's phone and their messenger account details: username and external id. A
  viewer without `people.contacts` gets them masked, using the format of today's `domain.MaskPhone` (`+380•••••67`),
  and gets no username.
- The masking happens in one place on the server: a helper the HTTP layer and the bot's staff messages call with
  the viewer, e.g. `domain.ContactsFor(viewer, person)`. It is never left to the client.
- **It covers** every place a phone or messenger account of a person shows to staff: the people list and cards,
  applications and join requests, the resident list (#371), property owners and powers of attorney, vehicles and
  vehicle calls and escalations, penalties and appeals, project contributions, questionnaire answers that carry a
  person, audit details, and staff notices in the bot. That includes the invitation-accepted message (§6): the
  inviter sees the phone only with `people.contacts`.
- **Exception (2026-12-14).** Penalties act on chat members by their messenger id, often people who aren't
  registered. So the penalties area keeps the messenger id for `penalties.manage` holders; the username is still masked.
- **Name fallback.** Where a nameless person is shown by phone (`dto.go` `userName`), a viewer without the
  permission sees `#<id>`.
- **CSV exports of personal data** stay under `privacy.manage`, which implies `people.contacts`.
- **Tests.**
  - A table test walks every admin `GET` route with a viewer who holds that route's permission but not
    `people.contacts`, against fixtures with known phones and usernames, and fails if a known phone or username
    appears anywhere in the response body.
  - The same test runs for the bot's staff messages.
- MCP is unchanged: it already masks phones unless the agent has the `personal` scope.

## 6. Invitations (how people who aren't residents get in)

Residents keep registering by application through the bot. Staff never apply: an administrator invites them. The
sign-in factor stays the same for everyone: **a phone verified by Telegram** (the bot accepts only the sender's own
contact, `telegram.go` `handleContact`).

Today an admin adds a person by phone and shows them the general bot link. That has two weak spots. The admin must
know the number, and a typo hands the account, with its role, to whoever owns that number. Invitations replace it.

**Creating.** `POST /api/v1/admin/invitations` (`people.manage`; listing roles also needs `roles.assign` and the
no-escalation rule of §8). Fields: name; roles; optional premises with a status; lifetime (default 7 days, at most
30); optional phone.

- At least one role or one premise is required.
- The phone is **required** when the roles include Administrator or any risk-flagged permission (owner, Q10). The bot
  then accepts the invitation only from that verified phone.
- The answer carries a one-time link `https://t.me/<bot>?start=inv_<code>`, a QR code and a ready text. The code
  holds 128 random bits, URL-safe, and is stored hashed like login codes.
- The admin sends it any way they like. The system can't: a Telegram bot can't write to a person first, and a person
  who isn't in the system has no other channel.

**Accepting.** `/start inv_<code>` routes to an `InvitationService.OnStart` (the existing `starts` router in
`buttons.go`). The bot asks for the contact. On the verified phone:

| Situation | Result |
|---|---|
| code unknown, used, revoked or expired | the neutral "not valid" answer, the same for every case |
| the invitation names a phone and it differs | the same neutral answer; the inviter is told a wrong number tried it |
| phone unknown | a new active account with the invitation's name, roles and premises, the Telegram account linked |
| phone known, active or awaiting activation | the roles and premises are added to that account (one account per phone: a single source of truth) |
| phone known, disabled | refused; the inviter is told the account is disabled and must be enabled first |
| phone known, with an open application (`pending_approval`) | refused; the inviter is told to approve or reject the application first (my call: one decision at a time on one account) |
| phone of a rejected person | that account is reused: it becomes active with the invitation's roles and premises, `RejectedAt` and the application note are cleared, history stays (my call; `users.phone` is unique) |
| phone of an erased person | treated as unknown: an erased account holds `#<id>` as its phone (#394), so a new account is made, as in #411 |

**Re-checked on acceptance (my call).** The invitation stores role ids, not a snapshot. On acceptance the core checks
again, as the inviter: the inviter is active and may still give every role in it (§8), and the phone rule holds for
the roles as they are now (a role that has since gained a risk-flagged permission needs a phone the invitation
doesn't have). If any check fails, the whole invitation is refused with the neutral answer, and the inviter is told
why.

Then:

- the person goes through the consent step new accounts get today (`OnActivated`);
- the inviter alone gets one message: who accepted (their Telegram name and phone), with a link to the card where a
  role is removed in one click;
- the invitation is marked used. Audit: `invitation.created`, `.accepted`, `.revoked`, `.expired`.

If a link is forwarded, whoever opens it first gets the role. That is acceptable for ordinary roles: the inviter sees
who accepted and can take the role back. It is not acceptable for Administrator or risk-flagged permissions, hence
the required phone.

**The claim step (as built).** `/start inv_<code>` of an open invitation records a claim of the opener's messenger account
on it (valid one hour; a stale claim falls to the ordinary `/start` path) and the bot asks for the phone. When the account
shares its own phone, the claim is accepted by the table above. A refused link gets one neutral answer and never the
registration form. An invitation that has lost all its premises (a premise or status deleted) and has no role is refused.
The inviter gets one message on acceptance, the phone and username shown through `ContactsFor` (masked without
`people.contacts`).

**Residents without Telegram (#242)** keep working, by a manual route. For an open invitation with a phone, a premise and
no role, an admin with `people.manage` presses "Activate without Telegram", in the creation dialog or from the Invitations
list. The same acceptance rules apply with the phone of the invitation; the account becomes active without a messenger and
the person still can't sign in until they share the phone in the bot. The audit actor is the admin who pressed it.

`POST /api/v1/admin/users` (add by phone) is removed. In the UI, "Add user" becomes "Invite a person". The "Resident"
checkbox and "No role" go.

## 7. Menus show only what the person may use

A menu item exists only when the server would allow the action. **Menus are built from the same permission set as
the checks.** No client keeps its own list.

- **`GET /api/v1/me`** returns `permissions` (keys, `staff` included), `resident` and `roles` (names). The panel's
  sidebar and pages declare the permission they need (one constant per page), and the client hides what the person
  lacks. `web/src/lib/roles.ts` (`operatorPages`, `operatorMayOpen`, `roleOf`, `rolePatch`) is deleted.
- **Cabinet.** `GET /api/v1/modules` (cabinet sections) and the home cards are filtered on the server for the person.
  Module actions already are (`/me/actions`).
- **Bot.** Today one command menu serves every private chat (`SetCommands`, scope `AllPrivateChats`, items from
  `InMenu(ctx)`). After:
  - The default menu (`AllPrivateChats`) is `/start` only: what a stranger sees.
  - Each active, linked person gets their own menu through `setMyCommands` with `BotCommandScopeChat{chat_id}`. The
    Bot API supports it, and so does gotgbot v2.0.0-rc.37, which we use.
  - A routed command declares who may use it: `InMenu(ctx)` becomes `InMenuFor(ctx, u User) bool`.
  - Menus are refreshed through a small queue: on activation, a role change, a residency change, a disable or erase
    (the chat scope is deleted), and when a module with commands is turned on or off (every active linked person,
    trickled).
  - The queue is limited to a few calls a second, well under Telegram's limits, and retried on 429.
  - Commands are still checked on use, so a stale menu only means a polite refusal.
- A person who arrived by invitation is known to the system. The bot never offers them the resident registration form.

## 8. Security

1. **No escalation.**
   - `roles.assign` gives or takes only roles whose every permission the assigner holds.
   - `roles.manage` adds to a role only permissions the editor holds.
   - Nobody changes their own roles, except an Administrator in the panel (owner, 2026-12-14): holding every
     permission, they gain nothing from a role but its label. They never take Administrator from themselves, and an
     agent never changes the roles of the admin who connected it. The last active Administrator can't lose the role or be disabled
     (`ErrLastAdmin`, as today).
2. **Administrator** is given and taken only by a holder of Administrator.
3. **The first administrator keeps today's protection (owner, Q9).** The account made from
   `BOOTSTRAP_ADMIN_PHONE` (`Source = bootstrap`) can't be disabled, erased, moved out, lose Administrator or have
   its Telegram unlinked (`ErrFirstAdmin`, as today). Otherwise it is an ordinary Administrator. The variable still
   makes the first administrator only while no active administrator exists. No recovery on sign-in: the protection
   already closes the "hijacked admin removes everyone" case, and another path to Administrator would be one more
   thing to attack.
4. **Audit, quiet alerts.**
   - Every role change is audited: `role.created`, `.updated`, `.deleted`, `.assigned`, `.unassigned`, with the actor
     and, for agents, the grant.
   - Alerts to every administrator (owner: no spam) only for:
     - Administrator given or taken (`adminGranted`, existing, and `adminRemoved`, new);
     - a risk-flagged permission added to a role (`riskPermissionAdded`);
     - an agent's proposal to widen rights (`agentRoleProposal`).
   - `operatorGranted` goes. Giving someone "Manager" is an audit entry only.
5. **Disabled, moved out or erased** people lose every role at once: the roles are removed and audited, not just
   ignored, so nothing comes back by surprise on enable. Their bot menu scope is deleted.
6. Checks run on the server for every request and bot action. Hiding menus is convenience.
7. **D2: taking someone out of use also needs `roles.assign`.** Disabling a person, or moving them out, removes their
   roles (item 5). When the person holds a role, the actor needs `roles.assign` and must cover that role, not only
   `people.manage`; otherwise `people.manage` would be a way to strip a peer's roles.
8. **D3: labels and self-service.**
   - The backup label can be given or removed only with `backups.manage`; labels that route system notices only with
     `notifications.manage`. This holds on people and on chats and topics (`chats.manage` alone does not reach them),
     and for removal as well as giving, so nobody is silently cut off from backups or notices.
   - Nobody but an Administrator changes their own labels.
   - Nobody but an Administrator adds, changes or removes their own residency. Nobody, Administrators included,
     approves their own application (bulk approval reports it as failed).

**Owner decisions D1–D3** (the risk flag on `modules.manage`, D2 and D3 above) were built as the recommended defaults
on 2026-12-14. The owner card is still open; the owner has not approved them. If one is declined, it is a one-line
revert.

## 9. Modules

**Manifest.** A new optional field:

```json
"permissions": [
  {"key": "gate.open", "name": {"en": "Open the barrier", "uk": "Відкривати шлагбаум"},
   "description": {"en": "…"}, "risk": false}
]
```

- `key` matches `^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$`, at most 32 characters, unique in the manifest. Its full key is
  `module:<code>.<key>`.
- Installing a version that adds permissions shows them on the install proposal. No role gets them, except
  Administrator, which holds everything.
- A version that drops a permission removes it from every role (audited).
- Removing a module hides its permissions with its data for 30 days (#208), then deletes them.

**Events.**
- Button presses (`module_messages.go`, today `{data, user, premises?}`) and action runs (`module_actions.go`) gain:
  - `permissions`: the presser's keys among **this module's own** permissions, short form (`["gate.open"]`). A
    module never learns the core permissions or another module's.
  - `resident`: a boolean.
- A module can thus tell a resident from staff and pick what to show, with no host call and no list of people.

**Actions.** An action in the manifest may name `permission` (a key of its own) instead of `access` (#235 label
field). Exactly one of the two. The core checks it before the run, as it does `access` today, and the cabinet and
bot show the action only to people who may run it (§7). Access fields keep working unchanged.

## 10. MCP

New scope `roles`. It is never in the default set, and only an administrator can tick it on the consent screen.
An agent acts with its administrator's rights, narrowed by scopes.

| Tool | Effect |
|---|---|
| `role_list`, `role_get` | direct. Roles, their permissions and **how many** people hold each. Never who |
| `permission_catalog` | direct. Core and module permissions with names and risk flags |
| `role_save` (create, rename, describe, set permissions) | direct when it creates a role or narrows one. Adding permissions to a role that has holders becomes a proposal |
| `role_delete` | direct for a role nobody holds; otherwise a proposal |
| `role_assign` (phone, role) | always a proposal |
| `role_unassign` (phone, role) | direct, audited |
| anything with Administrator | refused |

- The agent never gets a list of people and can't look anyone up (owner: MCP never says who lives where; people
  search is out of scope and would be researched separately).
- To give a role, the admin names a phone. `role_assign` **always** creates the proposal and never tells the agent
  whether the phone is known. Otherwise the tool would answer "is this number registered?". The panel shows the
  name and premises of the person found, or "no such person", and the administrator applies or rejects it.
- Applying `role_assign` for a phone nobody has: the administrator can only reject it (my call). To bring a new
  person in, they create an invitation in the panel; proposals never create accounts.
- Applying a proposal re-checks §8 as the applier: they must hold every permission it gives, and a proposal that
  widens the applier's own rights is refused.
- Agent role actions are audited with the grant.

## 11. Migration (one SQL migration, `0071_roles.sql`; the number is whatever is next)

1. Create `roles`, `role_permissions`, `user_roles`, `invitations` (with `invitation_roles` and
   `invitation_premises`, or JSON columns; the builder's call), and `labels.role_id`.
2. Seed the Administrator role (system, key `admin`) and its label.
3. Every `is_admin = 1` → a `user_roles` row for Administrator.
4. `is_operator = 1` (none are expected): create the role "Operator" holding the permissions of today's operator
   allowlist, assign it, and write an audit entry `migration.operator_role`.
5. Residency consistency, so that the computed resident equals today's:
   - `is_resident = 1` without residencies (none expected; owner: no manually added users exist): audit entry
     `migration.resident_without_residency`, nothing else. The person stops counting as a resident, which is what
     the data already says.
   - `is_resident = 0` with residencies: the residencies are **kept** (owner, 2026-12-13: a residency is the fact,
     and admins could add premises without ticking Resident, themselves included). One audit entry per person,
     `migration.residency_kept` with `{"premises":[…]}`, lets an admin review them. The person counts as a resident
     from then on, and the status labels are synced on next start. No residency is ever deleted by the migration.
6. Drop `users.is_resident`, `users.is_admin`, `users.is_operator`.
   - My call: dropped in the same migration, not kept a release. A kept column is a second source of truth someone
     could read.
   - The release notes ask admins to take a backup first. The migration runs in one transaction.
7. `is_mcp` stays (it is the "MCP allowed" switch, not a role).

A migration test runs it on a fixture database with each case above and checks the audit rows.

## 12. Stages (one release)

The owner wants stages 1–3 in one release, so modules get rights at once. They are separate PRs merged in order,
with the release cut after the last one.

1. **Foundation, no visible change.** Tables, migration, `Can`/`Resident`/`HasRole`, the route permission table
   and its tests, the domain call sites, contact masking (§5.4), alerts, the first administrator's protection carried over to the role. Proven by the route tests: Administrator sees
   exactly what admins see today, and a person without a role gets 403 everywhere.
2. **Roles in the panel.** Role editor (catalog grouped, risk flags apart), role holders, role labels, invitations
   (panel and bot), `/me` permissions, menus by permission (panel, cabinet, bot per-chat menus), removal of
   `roles.ts`.
3. **Modules and MCP.** Manifest `permissions`, events carry the presser's module permissions, `permission` on
   actions, role editor shows module permissions, MCP scope `roles` and its tools, proposals.

Docs in every stage (en + uk, `docs/` people pages, module playbook recipe for stage 3).

## 13. Left to the builder

- Table and column names beyond those named here; whether invitations keep roles and premises as rows or JSON.
- The exact route → permission table (the golden file makes it reviewable).
- Where the menu refresh queue lives (the outbox or its own small table) and its rate.
- Panel layout of the role editor and the invitation dialog, following today's admin navigation.
- Wording of bot and panel texts in every shipped language.
