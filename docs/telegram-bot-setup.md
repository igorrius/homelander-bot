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
5. In **Settings → Notifications**, pick the label for **New applications**. Each new application
   is announced there (name, house, apartment, status; never the phone number).

## 5. A group the bot was in before this version

Before chats and labels existed, the bot did not record the groups it was added to. For each such
group (for example the admins' journal):

- either write a message there and accept the group in **Chats**;
- or remove the bot from the group and add it again as an admin of the system — it is accepted
  at once, and step 1's privacy caveat is taken care of at the same time.

Either way the group comes back muted: turn on **Bot writes here** in **Chats**.

## Registration from the bot

Nothing to configure. A person who shares their phone with the bot and is not registered gets a
one-hour link to the registration form with the number already filled in. After an administrator
approves the application, the person can log in at once; the bot tells them about the decision.
Links in bot messages are buttons when `PUBLIC_URL` is `https`, plain text otherwise (local
development).

## Penalties

Turn the module on in **Settings → Modules**. A Homelander admin (an active admin with a linked
Telegram account) replies to the offending message in the chat with a command. The bot deletes the
command at once, carries out the penalty, and answers only in the admin's private chat; it never
writes in the group. Commands from anyone else are deleted silently.

| Command | What it does |
|---|---|
| `/mute 24h [note]` | The person reads but cannot write until the time is up (`30m`, `2h`, `1d`, `7d`, `forever`; at least 5 minutes). |
| `/media 2h [note]` | Text only: no photos, videos, stickers or links. |
| `/warn [note]` | A warning; nothing is restricted. |
| `/del` | Deletes the replied message. |
| `/purge 6` | Deletes the person's messages of the last 6 hours (at most 48: Telegram cannot delete older ones). |
| `/kick [note]` | Removes the person; they may come back by an invite. |
| `/ban [7d] [note]` | Asks you privately first: a ban deletes **every** message of the person in the chat. You can choose a mute for the same time instead. The question is open for 10 minutes. |
| `/lift` | Lifts the person's active penalties in this chat. |

Every command except `/lift` can cite a rule: put the item number right after the duration (or the hours
of `/purge`), for example `/mute 24h 3.1 insults`, `/warn 2.4`, `/ban 7d 5`, `/purge 6 3.1`. The number is
checked against the rules page of this chat or forum topic (the Pages module). An unknown number, or a
chat without a rules page, refuses the command and tells you why privately. The person's notice then
quotes the item and links to that edition of the rules.

In your private chat with the bot, `/penalties` lists the active penalties in every chat (up to 20),
each with a "Lift" button. It is not in the bot's command menu, because that menu is the same for
everyone.

- Turn **Remain anonymous** off: the bot cannot tell who an anonymous admin is and ignores their commands.
- Chat owners and chat admins cannot be penalised.
- The person gets a private notice (without your name) if they have ever started the bot.
- Penalties end by themselves. An unmute done by hand in Telegram is recorded as "lifted in Telegram".
- Everything is in **Penalties** in the admin panel and on the person's user card.
- **From the panel**, "Give a penalty" (on the Penalties page, a person page or the user card) issues one at
  once in several chats, with a rule picker and a preview of the notice the person gets. A ban from the
  panel is not asked about again; the form warns about it instead. Panel penalties have no copy of the
  message. An active mute, no-media or ban can get a new end ("Change end"), and a `/ban` waiting for your
  answer can be cancelled on its page.
- **Settings** (a tab of the Penalties page): whether the person gets a notice, the quick durations the
  panel offers, and where notices about appeals go.

### Appeals

The notice to the person has an **Оскаржити** (appeal) button. Pressing it makes the bot ask for one
message explaining why the penalty is unfair (up to 1000 characters) and wait 30 minutes for it.
Commands keep working while it waits. A person signed in to the cabinet can appeal on **My penalties**
instead (a card on "My home" leads there while they have a recent penalty).

- Any penalty can be appealed within 14 days, and one still in force at any time. One appeal per
  penalty. A `/ban` that was never confirmed, or one Telegram refused everywhere, cannot be appealed.
- New appeals are announced with an "Open in the panel" button: by default privately to every admin with
  a linked Telegram account; or, in **Settings**, to the chats with chosen labels. Put such a label only
  on an admins' chat: the message has the person's name and their text.
- Decide on the penalty's page (or from the **Appeals** tab). **Accept** lifts the penalty wherever it is
  still in force and marks it "annulled on appeal": it no longer counts in the 30-day numbers or the
  statistics. **Reject** needs an answer. Either way the bot sends the person the decision and your
  answer, without your name, even when notices are switched off.

### Statistics

The module keeps the data item `penalties.stats` (Data): penalties per month (UTC), kind and cited rule
for the last 24 months, with no names. It is visible to admins only until you widen it, and the site
agent can read it like any other data item.
