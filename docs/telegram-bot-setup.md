# Setting up the Telegram bot for chats and labels

Homelander keeps a list of the groups, forums and topics its bot is in (admin panel → **Chats**).
You hang **labels** on them — "journal", "residents", … — and the system writes to a label, not to a
chat ID. This guide covers the bot settings that make that work. The bot creation itself is in
[Deploying on Railway](deploy-railway.md), step 1.

## 1. Privacy mode off

In @BotFather: `/setprivacy` → choose the bot → **Disable**.

With privacy mode on, Telegram shows the bot only commands and replies to it, so it cannot see the
messages that reveal a chat or its forum topics.

**The change only applies to groups the bot joins afterwards.** If the bot was already in a group
when you turned privacy off, remove it from that group and add it again, or make it an
administrator there (an administrator bot sees every message regardless of privacy mode).

## 2. Who may add the bot to groups

Anyone can add a bot to a group. Homelander protects itself in two ways:

- a chat the bot was added to by an **active admin of the system** (with Telegram linked) is
  accepted at once;
- a chat the bot was added to by **anyone else** is left automatically after two minutes, unless an
  admin accepts it in **Chats** first. (The pause exists because turning on topics in a group gives it
  a new ID, and Telegram may report the bot as "added" to the new ID by whoever turned topics on.)

For a second lock, BotFather's `/setjoingroups` controls whether the bot can be added to groups at
all. Enable it while you add the bot to the system's groups, then **Disable** it again. While it
is disabled nobody, you included, can add the bot to a group.

If a group admin adds the bot while "remain anonymous" is on, Telegram does not say who did it; the
chat then waits in **Chats** as **new** until an admin accepts it.

### Active or muted

Every chat in **Chats** has a **Bot writes here** switch. A **muted** chat gets nothing from the
bot: no messages to labels, no feed posts, no "Send to chat" of a page, no test messages and no
answer to `/rules`. Messages that were waiting to be sent when you muted it are dropped (their
error says "chat muted"). The bot still reads a muted chat: it notices new topics and its own
rights, and the **Penalties** module keeps moderating there.

**Every new chat starts muted**, also one an admin of the system added, and so does a chat the bot is added to again after it left. Experiment in it safely,
then turn the switch on when the bot should start writing there. Chats that existed before this
version stay active. Each change is written to the audit log.

## 3. Rights per chat

| Chat | What the bot needs |
|---|---|
| Admins' journal (notices, later gate logs) | A regular member is enough: it only writes there. |
| Community group or forum | Make it an **administrator with no extra rights**. It then sees every message whatever the privacy mode, and later milestones will need the join/leave events only administrators get. |
| Telegram channel | An administrator with "Post messages". The bot only posts; it does not read channels. |

If the bot is restricted so that it cannot send, **Chats** shows a warning on that chat.

With the **Penalties** module on, a community group or forum also needs the rights **Ban users**
and **Delete messages**; **Chats** warns about chats where one is missing. Mute and media
restrictions work only in supergroups (every forum is one); in a basic group only warnings and
message deletion work.

A group or forum that gets [important feed posts](guide/modules.md#important-posts), or pages sent
with **Pin**, also needs **Pin messages**: the bot pins those copies and unpins them later. Without
the right the copy is still sent, just not pinned.

Modules ask for their own rights, and the admin installing one is told which:

| Module permission | Right in the group |
|---|---|
| `messages.delete` (deletes join notices, for example) | **Delete messages** |
| `members.admit` (lets residents into the group) | **Invite users via link**; for join requests also turn on **Approve new members** in the group's invite settings |
| `messages.tag` (member tags such as "2 / 45 / O") | **Manage tags** |

The whole path from registration to a tagged member of the group is in
[From registration to the group](guide/resident-group.md).

### Guard Mode in BotFather {#guard-mode}

BotFather has a **Guard Mode** switch: "allows the bot to gate group joins through a custom mini app
and approve, reject, or queue each request". It is optional. With it on and the bot made a group's
guard in the group's settings, Telegram asks the bot about each join request and waits 10 seconds
for an answer. Homelander never decides who gets in: it puts every request in the queue for the
group's admins (and for modules that approve join requests, such as letting active residents in).
What Guard Mode adds is the **Form for newcomers**: turn on the **Join requests** module in
**Modules**, then the form for the group in **Chats**, and
someone the community doesn't know who asks to join gets the registration form right in their
request. They share their number with the bot from the form, apply, and the request then waits for
the admins together with the application. If they close the form, the request is queued after
15 minutes anyway.

Without Guard Mode, Homelander lets residents in with ordinary join requests and invite links, which
need no BotFather setting.

Telegram's documentation does not say what happens to a request whose query the bot never answers,
how long a query stays open while the form is shown, or whether admins and modules can still approve
a request after it was queued. The 15 minutes are Homelander's own limit, and a restart of
Homelander forgets the waiting forms (a person who applies after it still gets their request
queued). Guard Mode is new in Telegram: try it on a test group first.

## 4. Check that it works

1. As an admin of the system, add the bot to a test group. It appears in **Chats** as **accepted**
   and **muted**. Turn on **Bot writes here** for the next steps.
2. In a group the bot was already in, write any message. The group appears as **new**: accept it or
   make the bot leave.
3. In a forum, write in a topic. The topic appears under its forum; a topic the bot has never seen
   created shows as "Topic #N (no name yet)" until someone writes a reply in it or renames it. You
   can also name it yourself.
4. Create a label, hang it on a chat or topic, and press **Send test**. The result shows next to
   the button: delivered, or the reason it was not.
5. In **Community → Notifications**, pick the label for **New applications**. Each new application
   is announced there (name, house, apartment, status; never the phone number).

## 5. A group the bot was in before this version

Before chats and labels existed, the bot did not record the groups it was added to. For each such
group (for example the admins' journal):

- either write a message there and accept the group in **Chats**;
- or remove the bot from the group and add it again as an admin of the system — it is accepted
  at once, and step 1's privacy caveat is taken care of at the same time.

Either way the group comes back muted: turn on **Bot writes here** in **Chats**.

## Registration from the bot

Nothing to configure, in BotFather either. A person who shares their phone with the bot and is not
registered gets a button that opens the registration form inside Telegram (a Mini App) with the
number already filled in; it works for an hour. Opened inside Telegram without a proven number (the
hour ran out, or it came from the bot's menu), the form asks to share the number right there and takes no
typed one, so the application always carries the Telegram account. The form checks Telegram's signature with the bot's
token to know whose number it is, so no link with a secret is sent. Telegram Web shows it in a
frame: only `/register` may be framed, and only by `web.telegram.org`. Links in bot messages are
buttons when `PUBLIC_URL` is `https`, plain text otherwise (local development). The whole flow
is in [People and registration](guide/people.md).

## Penalties

Turn the module on in **Modules and integrations → Modules**, and give the bot **Ban users** and **Delete
messages** in each community group or forum (step 3). Commands, rule citations, appeals and
settings are in [Penalties](guide/penalties.md).
