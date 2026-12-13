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
   **I don't have Telegram** and types the number in the form. They fill in name, their apartment and **I am** (owner, tenant, …), and agrees to the terms. The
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
**Decline** act in Telegram at once and go to the audit log. Operators can use it too.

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
  current ownership records too (when the Property register is on). Admins and operators.
- **Erase data** takes the person's data out: name, phone, premises, labels, cars, document scans, the values of
  fields about them, personal tokens and connected agents; their contributions stay without their name. The account
  stays as an empty record **#id** for the history, and their ownership records stay in the register, no longer
  linked to the account. It cannot be undone. Admins only, and never on an admin's or operator's account: take the
  role away first.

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

## Users

**Users** lists everyone, with a tab per status, a search by name, phone or premise number, and filters
by house and role. **Add user** creates an account directly (phone, name, Resident and, for an admin, the role): it
starts as Awaiting activation, and the card shows a bot link to send the person.

![Users in the admin panel](/screenshots/en/admin-users-light.webp){.shot .light-only}
![Users in the admin panel](/screenshots/en/admin-users-dark.webp){.shot .dark-only}

### The user card

| Tab | What is there |
|---|---|
| **Details** | Name, phone and the **Language of bot messages**. **Resident**, **Role in the admin panel** (No role, Operator, Admin) and **MCP (AI agent)**. **Approve** / **Reject**, **Disable** / **Enable**, **Moved out** and **Erase data** ([when someone moves out](#moved-out)). **Labels**: messages sent to these labels reach this person in the bot. |
| **Premises** | **Add premise** (found by its number, any type; and the residency status), change or remove. A premise links to its card. |
| **Messengers** | The linked Telegram account and **Unlink** (the person goes back to Awaiting activation). **Connected agents** with their [permissions](../mcp.md#permissions) and **Revoke**, and how to connect an AI agent. |
| **History** | The person's recent actions from the audit log. |
| **Penalties** | The person's penalties, when the module is on. |

The phone cannot change while Telegram is linked: unlink first.

## Roles

| Role | What it gives |
|---|---|
| **Resident** | Reads data and pages meant for residents. Applicants get it automatically. Without it a person can still open the cabinet but sees no residents-only content, and their premises are ignored. |
| **Operator** | The day-to-day work in the admin panel, without the system (see below). |
| **Admin** | The whole admin panel, including the system. Only admins give and take roles. |
| **MCP (AI agent)** | Lets an admin connect an AI agent. Has no effect without Admin. Turning it or Admin off disconnects that person's agents. See [AI agents](../mcp.md). |

A person has one panel role at a time: none, **Operator** or **Admin**. Pick it on the user card
under **Role in the admin panel**.

### Admins and operators {#operators}

Give the people who look after residents every day the **Operator** role, and keep **Admin** for the
one or two people who run the system. If an operator's Telegram is ever taken over, the system stays
safe: an operator cannot hand out roles, connect AI agents, create service accounts, install modules
or download a backup.

| | Operator | Admin |
|---|:-:|:-:|
| Overview, applications, users: approve, reject, add, edit, disable, residencies, labels on a person | ✓ | ✓ |
| Property checks (ownership, powers of attorney, documents) | ✓ | ✓ |
| Chats (accept, mute, leave, labels of a chat), news feed, polls (both kinds), pages | ✓ | ✓ |
| Penalties and appeals, projects (not deleting one), cars and "call the owner" | ✓ | ✓ |
| Reports of polls, projects and the community | ✓ | ✓ |
| Roles of other people, MCP (AI agents), service accounts | | ✓ |
| Modules, agents' proposals, data, site, languages, residency statuses, houses and the housing stock | | ✓ |
| Labels, notifications, personal data settings, backups, audit log, metrics | | ✓ |
| Settings of the news feed, penalties, projects, pages and cars; deleting a project | | ✓ |
| Bulk exports (the property archive, premises and cars CSV) | | ✓ |

- An operator does not change, disable or unlink admins and other operators: their cards are read-only
  for an operator.
- The sections an operator cannot use are hidden from their menu; opening one by its address says it
  is for admins only.
- Operators get the work notices admins get: appeals against penalties, contributions waiting for
  confirmation, cars' escalations. Notices about the system (a paused module, a module's actions
  failing) go to admins only.
- Everyone who was an admin before operators existed is still an admin; the first admin always stays one,
  and the last active admin cannot be made an operator.

### Alerts about access {#access-alerts}

Every admin gets a private message from the bot when someone is made an admin or an operator, when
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
- **API tokens** are for residents' own systems: a resident makes one in the cabinet (the account
  menu, or the profile card) and it reads only what that resident sees there. A token cannot change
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
