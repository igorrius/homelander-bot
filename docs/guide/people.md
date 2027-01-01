# People and registration

Homelander knows each person by a verified phone number and a linked Telegram account. Nobody has a
password: people sign in with a one-time code that the bot sends.

## How a resident joins

**Waiting for approval** → an admin approves → **Awaiting activation** → the person shares their
phone in the bot → **Active**

![The registration form on a phone](/screenshots/en/register-light.webp){.shot .phone .light-only}
![The registration form on a phone](/screenshots/en/register-dark.webp){.shot .phone .dark-only}

1. **Apply.** The person opens the registration link (`/register`, pinned in the chat). It first
   sends them to the bot: they share their phone there, and the bot opens the same form with the
   number already confirmed, so approval lets them in at once. Someone without Telegram presses
   **I don't have Telegram**, confirms in a short warning that they really have none and will contact
   the admins themselves to confirm the account, and types the number in the form. They fill in name, their apartment and **I am** (owner, tenant, …), and agrees to the terms. The
   apartment is found by its number: typing "512" offers "Section 3 · apt 512", so there is no house
   to pick. Parking places, storage rooms and non-residential premises can be found the same way (see
   [Housing stock](stock.md#registration)). **Add another premise** lists more of them in the same
   application, each with its own **I am**: an apartment, a parking place and a storage room, say.
   **Additional information** (optional, up to 500 characters) is for anything the admins should
   know, such as "the flat changed owner recently"; it shows in the application and on the card.
2. **Approve.** The application appears in **Applications** and on **Overview**, and the label chosen
   in **Notifications** gets a short notice (never the phone number). Open the person to correct the
   details, then **Approve** or **Reject**.
3. **Activate.** Whoever confirmed the phone in the bot is **Active** as soon as you approve. Anyone
   else opens the bot, presses **Start** and shares their phone. The account is now **Active**, and the bot says so with a one-time link that opens their cabinet without a code.

**No Telegram?** If the person cannot use the bot, open their card and press **Activate without
Telegram** (not offered for admins). They become **Active** and count wherever active residents
count, for example in polls, but they cannot sign in to the site or get bot messages. Record their
[consent on paper](privacy.md) if your rules need it. If they later share their phone in the bot,
their Telegram is linked to the same account.

A person who starts in the bot instead (shares the phone before applying) gets an **Apply** button
that opens the form right inside Telegram, as a Mini App, for an hour, with the number already filled
in and marked "Confirmed in Telegram". When they send it, the form offers to go back to the chat.
Their account is linked already, so approving it makes them active at once. Either way the bot tells them the
decision.

Too many pending applications at once close the form for a while ("Too many applications are
waiting right now"), which protects you from floods. The limit is 200 by default; change it in
**Applications → Settings** before you invite a large community. People on the
[auto-approve list](#auto-approve) who confirmed their phone in Telegram are let through anyway.

**Relation to the premise:** next to each premise the row shows what the person claimed (owner, tenant,
family member and so on). If it is wrong, click it and pick another before approving; the change is
recorded in the action log. Anyone who may review applications can do this while the application waits.

**Approve several at once:** tick applications (or **Select all**) and press **Approve selected**.

### Rejecting an application {#reject}

When you can't confirm who applied, you may simply leave the application waiting. **Reject** asks
for confirmation and takes an optional **Reason**: the bot sends the person "Your application was
not approved" with the reason under it, so they know what to do (say, "send a document showing you
own the flat"). The audit log keeps the reason. Rejecting also:

- declines the person's pending requests to join the community's groups in Telegram (the audit log
  shows `chat.join_declined` with the reason `user_rejected`); someone already in a group stays;
- leaves the door open: the person may share their phone with the bot and apply again. Their new
  application is marked **Rejected before** with the date, in the notice and in the list.

Rejected applicants' data (name, phone, premises, consents, the additional information) is erased
after 30 days unless they apply again; change the days, or set 0 to keep it, in
**Applications → Settings**. Only an empty account (#id) stays, for the audit log, and nobody is
taken out of a group for it. To erase it sooner, use **Erase data** on the card.

### Auto-approve by phone {#auto-approve}

When you already have the phone numbers of your residents (from the management company, a meeting,
an old chat), put them on **Applications → Auto-approve** (admins only), and their applications
approve themselves. It is not a register of residents: only numbers to match applications against.
People already registered are not on it.

1. Press **Add a list**. Paste cells copied from Excel or Google Sheets, or pick a CSV file. The
   first line names the columns: **Phone** (required), **Premise**, **House**, **Status** and
   **Note** (optional, in English or Ukrainian). A premise is found by its number ("478" or
   "apt 478"); add **House** when two houses share the number. Without a header line the columns
   are phone, premise, status, note. Numbers may be written any way: the community's
   phone region fills in a missing country code.
2. Press **Check**. You see how many numbers will be added, which lines have errors (not a phone,
   no such premise, an unknown status) and which repeat. Nothing is saved yet.
3. Press **Save to the list**. Applications already waiting that the list covers are approved at
   the same time.

An application is approved by itself when **both** are true:

- the person confirmed the phone in Telegram (applied from the bot, or shared the phone in the
  bot later): a number typed on the site alone is never enough;
- every premise of the application is on the list for that phone, with the same status when the
  list names one. A line without a premise accepts any premise.

Otherwise the application waits in **Applications** as usual, marked **On the list** (approved by
itself once the person shares the phone in the bot) or **List: other premise** (check it first).
The person gets the usual "approved" message in the bot, and the audit log has `user.approved`
with `auto: resident_list`.

The table shows each number masked (`+380 50 ••• ••67`), its premise, status, note and state:
**Not registered yet**, **Application to review**, **Registered** (with a link to the person),
**Rejected** or **Disabled**. To find a number, type it whole in the search. Delete a line, or the whole list, at any time:
accounts stay as they are.

The people on the list have not agreed to anything yet, so Homelander keeps their numbers only as
a keyed hash (with the server's `APP_SECRET`) and a masked form: nobody can read the list back as
numbers, and it never reaches AI agents or modules. If you change `APP_SECRET`, upload the list
again.

### Requests to join the groups {#group-requests}

**Applications → Group requests** lists who asked to join the community's Telegram groups and how
far each person got: no form shown (the form for newcomers is off, or the bot is not the group's
guard), form not opened, form not finished, phone confirmed but form not sent, registration awaiting
approval, or an approved resident. A link opens the person's registration or card. **Let in** and
**Decline** act in Telegram at once and go to the audit log. Anyone who may review applications can use it.

Once a registration is approved, the bot lets the person in itself: the list is for the requests
that wait on something else. It shows requests made since version 1.19, for the last 30 days.

**Time to send the form.** When the bot shows the registration form with a join request, it also
tells the person how many hours they have to send it (1 by default). If no application comes in
time, the bot declines the request itself and the audit log says so; the person can simply ask to
join again. Change the hours, or set 0 to never decline, in **Applications → Settings**.

### Invite a chat that already exists {#invite-a-chat}

Often the community's chat was there before Homelander. To bring its people in, press **Send to
chats** under **Invite residents** (on **Overview** and in **Applications**), pick the labels of the
chats and press **Send**. The bot posts the invitation to every accepted chat and topic carrying
them, with a **📲 Join** button that opens the bot. The text is in the community's language and can
be edited first; **Pin the invitation** pins it silently (on by default, if the bot may pin).

The button starts the bot, which asks for the phone number:

- someone you already added (or imported) is connected at once;
- anyone else gets the form with the number already confirmed, as above, and is active as soon as
  you approve them.

People who carry the labels do not get the invitation privately: they are registered already. The
QR code is for print; in a chat people tap the button. Each sending is in the **Audit log**
(`invite.posted`).

## Account statuses

| Status | Meaning |
|---|---|
| **Waiting for approval** | Applied; an admin has not decided yet. |
| **Awaiting activation** | Approved or added by an admin; Telegram is not linked yet. |
| **Active** | Can sign in and gets messages from the bot. |
| **Rejected** | The application was not approved ([rejecting](#reject)). Sharing the phone with the bot again offers a new application. The data is erased after the days set in Applications → Settings. |
| **Disabled** | Signed out and cannot sign in until enabled again. |

### When someone moves out {#moved-out}

Nothing is deleted outright, so votes, contributions and the audit log keep adding up. On the person's card:

- **Moved out** closes the account (as **Disable** does), takes the person off all their premises and stops counting
  them as a resident. Tick **Also end their ownership records** and give the new owner's first day to end their
  current ownership records too (when the Property register is on). People with the right to manage people.
- **Erase data** takes the person's data out: name, phone, premises, labels, cars, document scans, the values of
  fields about them, personal tokens and connected agents; their contributions stay without their name. The account
  stays as an empty record **#id** for the history, and their ownership records stay in the register, no longer
  linked to the account. The list of people and its search hide such records; turn on **Show erased and merged**
  to see and find them (marked **Erased**). It cannot be undone. Administrators only, and never on the account of someone who holds a role: take
  the role away first.

A person can ask for it themselves under **My data and consents → Delete my data** in the cabinet. The admins hear
about it in the bot (Settings → Notifications → **Data erase requests**), the **Overview** lists the requests, and the
card shows **Erase data** and **Decline**. Declining tells the person in the bot to talk to the admins.

Leaving the Telegram groups is a module's decision: the system tells the modules (`bus:user.deactivated`, with the
reason `moved_out`, `disabled` or `erased`), and a module with `members.remove` takes the person out with
`chat.remove` (see [Build a module](build-a-module.md)). The Telegram account of an erased person is kept for a day
for that, then deleted.

**Coming back.** Someone who moved out may move in again. When they share their phone in the bot, it gives them the
registration form as to anyone new; the application reuses their account, so their history stays theirs, and
**Applications** marks it **Coming back · moved out** with the date. Once approved, the account works again with the
premises from the application. To stop a person who moved out from applying again, press **Disable** on their card.
Someone blocked with **Disable** cannot apply again: only **Enable** opens the account. An erased person registers as
someone new.

### Merging duplicate accounts {#merge}

Someone who registered twice (two phones, two Telegram accounts) has two accounts, with their premises, ownership
records and roles split between them. On the duplicate's card, **Merge with…** (Administrators, or anyone with
`people.erase`) asks for the account to keep and shows what would happen before anything changes:

- moved to the kept account: the premises the person lives in, roles, labels, owner cards and powers of attorney,
  cars, requests (theirs, on their behalf, followed, assigned), project teams, the values of fields about the person,
  a confirmed qualified signature, and the staff note (added to the kept one's);
- what the kept account already has stays with the duplicate: the same premise, role, car plate or field value;
- in **open** polls counted per person and open questionnaires, a vote or answer moves over; when both accounts voted,
  the duplicate's second vote is taken out (the poll's history records it). Closed polls stay as they were;
- the kept account keeps its own phone and Telegram. The duplicate's Telegram moves over only when the kept account
  has none; otherwise it is unlinked. A person has one phone: the duplicate's number goes to the action log;
- who did what (approved, created, signed) stays with the duplicate: it is history.

The duplicate is closed for good and its card links to the kept account. Like erased accounts, it is hidden from the
list of people and its search until **Show erased and merged** is on (marked **Merged**). It can't be
enabled again, and there is no undo. Two accounts with different confirmed qualified signatures are two people and
are not merged; an Administrator's duplicate is merged only into an account that is Administrator too. Modules hear
`bus:user.merged` `{from, into}` and move what they keep; a merge is not "deactivated", so the person is not taken out
of the groups. An AI agent with the personal permission proposes a merge by the two phones (`person_merge`); an admin
applies it under **Proposals**.

## Users

**Users** lists everyone, with a tab per status, a search by name, phone or premise number, and filters
by house and role. **Invite a person** adds someone new ([below](#invitations)); the **Invitations** tab lists the
invitations made.

![Users in the admin panel](/screenshots/en/admin-users-light.webp){.shot .light-only}
![Users in the admin panel](/screenshots/en/admin-users-dark.webp){.shot .dark-only}

### The user card

| Tab | What is there |
|---|---|
| **Details** | Name, phone and the **Language of bot messages**. Staff without the right to see contacts get the phone masked (`+380•••••67`, say) and no messenger username. The person's **Roles** (a badge for each, and an **Add role** select) and **MCP (AI agent)**. **Approve** / **Reject**, **Disable** / **Enable**, **Moved out** and **Erase data** ([when someone moves out](#moved-out)). **Labels**: messages sent to these labels reach this person in the bot. |
| **Premises** | **Add premise** (found by its number, any type; and the residency status), change or remove. A premise links to its card. |
| **Messengers** | The linked Telegram account and **Unlink** (the person goes back to Awaiting activation). **Connected agents** with their [permissions](../mcp.md#permissions) and **Revoke**, and how to connect an AI agent. |
| **History** | The person's recent actions from the audit log. |
| **Penalties** | The person's penalties, when the module is on. |

The phone cannot change while Telegram is linked: unlink first.

## Inviting a person {#invitations}

Residents apply for themselves. Staff, and residents you want to add yourself, are **invited**: on **Users**, press
**Invite a person**.

![The invitation dialog](/screenshots/en/admin-invite-light.webp){.shot .light-only}
![The invitation dialog](/screenshots/en/admin-invite-dark.webp){.shot .dark-only}

1. Give the **name** and choose **Roles**, **Premises** (each with a residency status), or both. At least one is
   required. You are offered only the roles whose rights you hold yourself.
2. **Valid for, days**: 7 by default, at most 30.
3. **Phone number**: optional, **required** when a role is Administrator or carries a
   [sensitive permission](#sensitive). Then only that verified number can accept the invitation.
4. **Create invitation.** You get a personal one-time link (`t.me/<bot>?start=inv_…`), a QR code and a ready text.
   **They are shown once**: the system keeps only a hash of the code, so copy the link now or make a new invitation.
   Homelander cannot send it for you: a bot may not write to someone first. Send it any way you like.

For someone who helps only for a while, fill in **Roles valid until**: the roles end by themselves at that
time ([temporary roles](#temporary-roles)). Premises have no end.

**What the person does.** Opens the link, which starts the bot, and shares their phone. The bot accepts only their
own contact. What follows depends on who owns the number:

| The number is… | Result |
|---|---|
| Unknown | A new active account with the invitation's name, roles and premises, linked to their Telegram. |
| An active account, or one awaiting activation | The roles and premises are added to it. One account per phone. |
| A disabled account | Refused. Enable the account first. |
| An account with a waiting application | Refused. Approve or reject the application first. |
| A rejected person | The account is reused, with the invitation's name, roles and premises; the old application's premises are dropped. |
| An erased person | Treated as unknown: a new account. |
| Another number than the invitation names | Refused. |

Before accepting, the system checks again, as the inviter: the inviter is still active, still may give each role,
and the phone rule holds for the roles as they are now. If anything fails, the invitation is refused. A refused
link gets one neutral answer, the same for an unknown, used, revoked, expired or otherwise refused link, and the bot
never offers such a person the registration form. New people go through the usual consent step.

**You are told.** The inviter gets one message when it is accepted: who accepted, with the phone masked unless you
may see contacts, and a link to the card. If it is refused for a reason you can fix (a disabled account, a waiting
application, a wrong number), you are told that too. If someone forwards the link, whoever opens it first gets the
role, which is why a phone is required for the roles that matter most.

**Invitations tab.** Each invitation has a status: **Open**, **Accepted**, **Revoked** or **Expired**, with who
invited, until when and the account made. **Revoke** an open one and its link stops working. The audit log records
`invitation.created`, `.accepted`, `.revoked` and `.expired`.

**No Telegram?** For an open invitation that has a phone and a premise and no role, **Activate without Telegram**
(in the dialog right after creating it, and in the Invitations list) makes the account at once, as on
an application (see **No Telegram?** above): active, but it cannot sign in or get bot messages until the person
shares their phone in the bot. It is never offered for an invitation with a role.

## Roles and permissions {#roles}

What a person may do in the panel comes from their **roles**, and a role is a set of permissions. Roles are
managed under **Residents → Roles** (for people with the right to manage roles).

![The role editor](/screenshots/en/admin-roles-light.webp){.shot .light-only}
![The role editor](/screenshots/en/admin-roles-dark.webp){.shot .dark-only}

- **Administrator** is the built-in role. It holds every permission, now and in later versions, and it cannot be
  edited or deleted. On the user card, **Add role** gives it and the **×** on its badge takes it away, after a
  confirmation. It takes the right to assign roles, and only an Administrator can give or take Administrator. Only an Administrator gives and takes their own roles, on their own card (say, a board-member role, to get
  its label's messages): they hold every permission already, so it changes none of their rights. They cannot take
  Administrator from themselves; another Administrator can. The first administrator keeps
  the Administrator role (it has no **×**), and the first administrator and the last active one cannot be
  disabled.
- **Residents** is the second built-in role. Everyone who lives here holds it automatically, from their premises:
  it is never given or taken by hand, a person gains it with their first premise and loses it with the last one
  (or when disabled), and it does not show among the person's roles or open the panel. It holds only modules'
  ordinary permissions, never the panel's or [sensitive](#sensitive) ones. To let every resident use a module's
  function, such as opening the barrier, add that permission to it. Its name cannot change and it cannot be
  deleted; its **People with the role** tab shows how many residents there are instead of listing them.
- **Temporary roles** end by themselves: see [below](#temporary-roles).
- **New role** asks for a **Name**, a **Description** and ticks. The ticks are in folded sections, **People**,
  **Communication**, **Community work** and **System**, then one per module. Each section shows how many of its
  permissions the role has; open it to tick them, or tick the box before its name to give all its ordinary
  permissions at once ([sensitive ones](#sensitive) never come that way). **Find a permission** searches names and
  descriptions and opens the sections that match. On the right, **The role can** lists everything the role gives,
  counts its sensitive permissions and says when there are unsaved changes. A permission that another one includes
  is ticked and greyed out: **Manage polls** includes **See poll results**, and so on.
- **Modules add permissions of their own.** A module built with an AI agent may declare rights such as "reset the
  boiler" (see [Modules](modules.md#permissions)). They appear in the editor in a section of their own headed by the
  module's name, a risky one marked **Sensitive** there. An Administrator holds them all, now and for
  every module installed later. When a module update (or a roll back) drops a permission, the system takes it
  from every role that had it and records each change in the audit log (`role.updated`, reason
  `module_upgrade`). Removing a module that left no data takes its permissions from the roles at once; when its data
  waits, they stay in the roles but hidden and not working, and are taken when the data is deleted or kept (or
  after 30 days). Installing the module again within that time brings them back.
- **You cannot give what you do not hold.** The editor lets you add only permissions you have yourself, and the
  invitation dialog and the **Roles** field on a card offer only roles your rights cover. Nobody but an Administrator changes their own
  roles. A role that carries rights you lack can be changed only by someone who has them.
- **Each role has its own label** (the **Label** under the role's name), kept by the system on everyone who holds the
  role, so a message to the label reaches them. Delete a role and its label goes too, with the role taken from
  everyone who had it and any open invitation that names it revoked. It works one way: labels only route messages,
  and no label gives a right, a module's resident actions included.
- There is no **Operator** any more. If your database had operators, the update turned them into a role called
  **Operator** with the same rights, so nobody lost access.
- Taking someone out of use (**Disable**, **Moved out**) also strips their roles. When the person holds a role this
  needs the right to give roles, not only to manage people.
- **MCP (AI agent)** lets an Administrator connect an AI agent. It has no effect without the Administrator role.
  Turning it or Administrator off disconnects that person's agents. See [AI agents](../mcp.md).

Menus and buttons show only what the person may use. The panel's side menu lists only the pages the person's roles
open, and a section they cannot use says so when opened by its address.

### Roles with an end date {#temporary-roles}

Any role except Administrator can be given until a date and time, for a contractor or anyone who helps for a while.
Set the date when you invite the person (**Roles valid until**) or on their card: **Add role** asks for it (**Valid until**), and the clock on a role's
badge changes it later, longer, shorter or with no end. Leave the field empty for a role with no end.

- **The end is exact.** From that minute the person's rights are gone and they are logged out. The bot tells them that the
  role ended; administrators get no message. The audit log has `role.unassigned` with the reason `ended`, and
  `role.until_changed` for each change of the date.
- **An invitation adds, never shortens.** If the person already holds the role, the later of the two ends counts. The
  link itself stops working when the access it gives would be over.
- **What happens to their data.** Someone left with no role and no premise after a temporary role ends has their data
  erased 30 days later; the card shows the date. It is not erased if they get a role or a premise in that time, or if
  they are in the ownership register. The history stays without their name.
- **If they live here**, they can apply as a resident through the bot (`/start`) on the same account.

### Guest passes {#guest-passes}

A guest pass lets someone from outside use a function of a [module](modules.md#permissions) for a while: a visitor, a courier, a
repair crew. The guest gets a one-time link, opens it in Telegram and shares their phone number. From then on the bot shows them only
what the pass opens (`/services`). A guest has no role, no cabinet on the site and sees no residents' data.

**Turn it on** in **Modules and integrations → Modules → Guest passes**. While it is off, nobody can issue or accept a pass, and the
accepted ones open nothing. Turned on again, passes whose time is not over work as before.

**Then make a type** in **Residents → Guest passes → Types**. This needs the permission to manage roles. A type says:

- **The guest may**: which modules' ordinary permissions the pass gives. Sensitive ones are never offered. While no installed module
  declares permissions, there is nothing to give.
- **Who may issue**: whoever may manage people always can. Add all residents, residents with a certain status, or people with a
  role if they should be able to. They must hold the permissions the pass gives themselves (for residents, through the
  **Residents** role): nobody gives a guest more than they may do. The form warns when a chosen role lacks one.
- **Longest time** for one pass (up to 30 days) and **Passes at once** for one issuer.

**Issue a pass** on the same page, in the cabinet under **Guests**, or with `/guest` in the bot. The issuer chooses how long it
lasts; in the cabinet also a later start (up to 30 days ahead), a note for themselves and the guest's phone. With a phone, only that
number can accept the pass. Without one, it works for the first person who opens the link. The link is shown once.

**Without a link, by the phone.** When the pass names a phone and what it opens hangs at [a QR code](doorbell.md#actions), the
guest only scans the code on the spot and shares their number: the pass is accepted right there. The form names these places.

- **Whoever issued it** hears in the bot who accepted the pass, sees it in their list, can move its end within the type's limit
  and revoke it. Administrators see every pass and can revoke any.
- **It ends** when its time is up, when it is revoked, when its type is turned off or deleted, or when the issuer may no longer issue such
  passes. The access stops from that minute, and the bot tells the guest.
- **How often a function may be used** is up to its module, not the pass.
- **The guest's data** (name and phone) is erased 30 days after their last pass ended, unless they have other access here. Guests are
  not listed among **Users**.
- The audit log has `guest_pass.issued`, `guest_pass.accepted`, `guest_pass.end_changed` and `guest_pass.ended` with the reason.

For someone who helps run the community for a while, such as a contractor, give a [role with an end date](#temporary-roles) instead.

### Sensitive permissions {#sensitive}

Eight permissions open personal data, other people's rights or the whole system: see contacts, erase personal data,
give roles, manage roles, manage modules, manage privacy, manage integrations (agents and service accounts), and
set up [requests](requests.md) (it decides who sees a category's closed part).
A module can mark a permission of its own as risky too (one that moves something physical, say). In the editor
each is marked **Sensitive** in its own section, with the warning on hover. Adding one to a role alerts every Administrator in the bot, and an
invitation for a role that carries one needs a phone. Managing modules is on the list because a module can read
and change community data.

### AI agents and roles {#agents-and-roles}

An Administrator can let a connected [AI agent](../mcp.md#roles-scope) work with roles. This needs the **Roles**
permission on the consent page, which is never ticked by default and only an Administrator can tick. The
agent acts as you, and the Administrator role never goes through it: it cannot be created, changed, given or taken
by an agent.

- **At once:** reading roles and permissions, creating a role, renaming one, taking permissions from one, deleting
  a role nobody holds, and taking a role from a person whose phone you gave the agent.
- **A proposal you decide:** adding permissions to a role in use (someone holds it, whatever their status, or an
  open invitation or a pending proposal to give it names it), deleting a role someone holds, and giving a role to a person. Whoever holds the
  permission the change needs applies or rejects it in **Admin → Agents' proposals**, and applying checks
  again, as that person, that they may give these rights and, unless they are an Administrator, are not changing their own roles.
- **The agent never sees people.** It gets no names, phones or premises: a role shows how many people hold it,
  never who. Giving a role is always a proposal, and the agent gets the same answer whether or not anyone has the
  phone; the proposal shows the phone masked to the agent. You see who has the phone only in the panel, and when you
  apply or reject the proposal its status shows whether someone had that phone. An unknown phone can only be
  rejected: a proposal never creates an account.
- **Taking a role from a phone happens at once**, with the same answer whether or not anyone has that phone or
  held the role. It is still a real change: the audit log records it with the agent's name, so you see every
  such step. An agent that calls it on the phone of the admin who connected it, for a role that admin holds, is
  refused: an agent changes no roles of the admin who connected it.

### Labels and other rules about self-service {#self-service}

- The backup label needs the right to manage backups. Labels that route system notices need the right to manage
  notifications. This holds on people and on chats and topics, for giving and for taking away, so nobody silently
  cuts someone off backups or notices.
- Nobody but an Administrator changes their own labels.
- Nobody but an Administrator adds, changes or removes their own residency. Nobody, Administrators included, approves their own application.

**Phones and messengers.** Seeing a person's phone or messenger username takes the **See contacts** permission
(`people.contacts`). Staff without it see the phone masked (`+380•••••67`, say) and no messenger username,
everywhere in the panel and in the bot's messages to staff. People who manage penalties still see the messenger id
they need to apply a penalty.

**Staff notes.** A person's card can carry a free-text **Staff note** ("can weld", "don't call after 9 pm") under
**Details**. Only staff with the **Staff notes** permission (`people.notes`) see it, write it and find people by it
in the people search; the person never sees it, and neither do modules, AI agents or reports. The audit log records
that the note changed and who changed it, never its text. Erasing the person's data deletes the note. Keep it to
facts the team needs: it is personal data about the person.

### Who is a resident {#who-is-a-resident}

A resident is simply an active person with at least one premise. There is no **Resident** checkbox:
add a premise to the person's card and they count, remove the last one and they stop counting. Polls,
the cabinet's residents-only content and the counts on house pages follow the same rule.

When the update moved to this rule, nobody lost a premise. People who had premises but no **Resident**
tick became residents. Each of them is listed in the **Audit log** as `migration.residency_kept`, so an
Administrator can review them.

### Alerts about access {#access-alerts}

Every Administrator gets a private message from the bot when someone is made an Administrator or loses the role, when a
risky permission (a core one or a module's) is added to a role, when an AI agent proposes to widen a role in use or to give a role, when
MCP is turned on for someone, when an AI agent is connected, and when a service account is created or
gets a new token. The message says who did it. If you did not expect it, open the **Audit log** and
disable the account on the person's card: that signs them out at once and disconnects their agents.

## Service accounts and API tokens {#service-accounts}

Other systems work with the community through its API, each with a token of its own.

- **Service accounts** (**Modules and integrations → Service accounts**) are for systems an admin connects: a meter or
  an inverter in the building, a display in the lobby, Home Assistant, an outside site. Each one does
  only what you tick, in two parts:
  - **Sends data** (write): readings, telemetry or events go to the webhooks of installed modules;
    the module checks them, stores them in its data and acts on them. Systems write only through a
    module: when no installed module takes data yet, ask your AI agent to build one with a webhook.
  - **Reads**: the data items you choose (whatever their visibility) and module events.

  Each module's page has a **Webhooks** tab with its addresses and the accounts that may call them.
  Creating, changing and revoking are in the audit log. The details of each call:
  [Service accounts and webhooks](modules.md#service-accounts).
- **API tokens** are for residents' own systems: a resident makes one in the cabinet (on their
  Profile page) and it reads only what that resident sees there. A token cannot change
  anything. See [API tokens](../residents.md#api-tokens).

## Houses and premises

A house page (**Houses** → a house) shows how many apartments have residents (and the other premise
types below; by entrance too, when the house has [entrances](stock.md#entrances)), people by residency status and by account status, and the house's settings. **Open
floor grid** leads to its premises in the [housing stock](stock.md), where clicking a premise shows
who is registered in it. People's premises are changed on their user card.

The residency status a person picks ("I am owner") is their own statement. It is not a check of
ownership.

## Residency statuses {#residency-statuses}

**Community → Residency statuses** lists what a person can be in a premise. Owner, tenant and
registered (lives or is registered at the flat but does not own it) exist from the start;
registration opens once there is at least one.

- **Add status**: a **Code** (Latin letters, digits and `_`; it cannot change later), a **Name** in
  each language and an **Order** in lists.
- **Archived** takes a status out of the registration form. People who already have it keep it, and
  admins can still pick it on a user card.
- [Polls](polls.md) choose who votes by these statuses, and the house page counts people by them.
- **Label for its people** (on by default) keeps a [label named after the status](chats.md#labels-by-residency-status)
  on everyone with a premise of that status, so a message to the label reaches, say, every owner.

## Signing in

| Way | How |
|---|---|
| **Code** | `/login`: phone → **Send code** → the six-digit code from the bot. Valid 5 minutes, 5 tries. The page remembers the sent code for those 5 minutes, so closing it to read the code costs nothing. |
| **Link from the bot** | `/cabinet` in the bot sends a one-time link, valid 5 minutes. The code message and the greeting after activation carry one too. |

Only active people with a linked Telegram get a code; the page never says whether a number exists.
Sessions end after 12 hours without activity or 7 days in all (`SESSION_IDLE_TTL`,
`SESSION_MAX_TTL`). Admins land in the panel, everyone else in the [cabinet](cabinet.md).
