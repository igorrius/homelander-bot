# Chats and labels

**Chats** in the panel lists every group, forum, topic and channel the bot is in. Homelander never
writes to a chat ID: it writes to a **label**, and you decide which chats, topics and people carry
that label. "Send news to `residents`", "announce applications to `journal`", "send backups to
`backups`".

![Chats, topics and labels](/screenshots/en/admin-chats-light.webp){.shot .light-only}
![Chats, topics and labels](/screenshots/en/admin-chats-dark.webp){.shot .dark-only}

Before you start, set the bot up as described in [Telegram bot setup](../telegram-bot-setup.md):
privacy mode off, and the right rights in each chat.

## Adding the bot to a chat

| Who added the bot | What happens |
|---|---|
| An active admin of the system, with Telegram linked | The chat is **accepted** at once. |
| Anyone else | The chat waits as **New**. If no admin accepts it within two minutes, the bot leaves. |
| A group admin with "remain anonymous" on | Telegram does not say who; the chat waits as **New**. |

A chat that was in the group before the bot noticed it (for example, from an older version)
appears as **New** after anyone writes a message there.

On each chat: **Accept** or **Leave**. Chats the bot has left are under **Left chats**.

## Active or muted

Each chat has a **Bot writes here** switch.

- **Every new chat starts muted**, including one an admin added and one the bot rejoined. Try
  things out safely, then turn the switch on.
- A **muted** chat gets nothing from the bot: no messages to labels, no feed posts, no "Send to
  chat", no test messages, no answer to `/rules`. Messages waiting to be sent when you mute it are
  dropped.
- The bot still reads a muted chat (new topics, its own rights), and **penalties still work**
  there.

## Form for newcomers {#form-for-newcomers}

A group's **Form for newcomers** switch matters when the bot is the group's guard in Telegram
([Guard Mode](../telegram-bot-setup.md#guard-mode)). Then someone the community doesn't know who asks
to join the group gets the registration form inside their join request; people the community knows
(whatever their state) don't. Either way the request waits for the group's admins: Homelander never
lets anyone in by itself. The switch shows once the **Join requests** module is on in **Modules**
(it is off in a new community), and it is off for every chat until you turn it on. Turning the
module off stops the form in every group at once.

## Forums and topics

In a forum, each topic is listed under its forum and can carry its own labels. A topic the bot has
not seen created shows as "Topic #N (no name yet)" until someone replies in it or renames it. You
can **Rename** it yourself.

## Labels

The **Labels** tab creates, renames, describes and deletes labels. For each it shows **Where** it
hangs (chats, topics, people) and **Used by** (which setting or module sends to it). A label by
residency status, or one on more than 10 people, shows how many people it has ("People: 120")
instead of every name; hover it to see how many of them get messages now.

A label can also be put on a **person** (on their user card): they then get those messages
privately from the bot.

**Send test** sends a test message to everything the label reaches and shows the result next to
the button: delivered, or why not.

### Labels by residency status {#labels-by-residency-status}

Every [residency status](people.md#residency-statuses) (owner, tenant, registered, and any you
add) has a label that the system keeps for you, marked **By status** in the list. It is named after
the status and hangs on exactly the people with a premise of that status:

- a person gets it when they register or when an admin adds them a premise with that status;
- they lose it when that premise is removed or its status changes (an owner who is also a tenant
  elsewhere has both labels);
- a renamed status renames its label. If an admin's own label already has that name, the label
  gets a number: "Owner (2)".

Send to it like to any label: a poll announcement, a news post or a module message sent to
**Owner** reaches every owner privately (only those who are active and have the bot linked). You
can also hang it on chats and topics, for example on an owners-only group, and it then reaches
those too.

Such a label cannot be renamed, deleted, or given to or taken from a person by hand; its
description can be changed. To stop it, turn off **Label for its people** on the status in
**Community → Residency statuses**: the label then stays as an ordinary one with the people it had,
and you can delete it. Turning it on again creates a new label.

### Labels that grant access {#labels-that-grant-access}

A label on people can also say who **may use** something, such as a module's "Open the barrier". A
module that offers such a function has a setting of its own, "Who may use it", where you pick
labels. Then:

- the people carrying any of those labels may use it, only while they are active; a disabled
  person loses it at once;
- chats and topics carrying the label grant nothing: nobody knows who reads a chat;
- a residency status's label means everyone with that status ("every owner");
- nobody picked means nobody may.

On the **Labels** tab such a label shows 🔑 with the module and setting under **Used by**, and a
person's card lists under **Labels** what they **May use**. Putting the label on a person or
taking it off is an access change: the audit log names what it grants, and deleting the label
warns who loses access.

Typical labels:

| Label | On | Used for |
|---|---|---|
| `journal` | the private admins' group | **Notifications → New applications** |
| `residents` | the community group, or its "News" topic | Feed posts |
| `backups` | a private group of the owners, or the owners themselves | Encrypted backup files |
| `appeals` | the admins' group | Penalty appeals (optional) |

::: tip
Put labels that carry personal data (applications, appeals) only on admins' chats.
:::

## Houses, sections and entrances {#houses-sections-and-entrances}

There is no setting that ties a house or an [entrance](stock.md#entrances) to a chat: labels
already decide where messages go, so any layout works. Three common setups:

| Setup | Labels |
|---|---|
| Two small houses share one chat | One label on that chat, for example `houses-3-4`. |
| A forum with a topic per section | A label per section topic: "Section 3" on the Section 3 topic. |
| A forum with a topic per entrance | A label per entrance topic: "Entrance 2" on the Entrance 2 topic. |

You then pick those labels where you send. A poll's **Announce in chats** takes the labels of the
chats or topics where it should be announced: for a poll of entrance 2, the "Entrance 2" label. **Also
post to** in the [Feed](modules.md#feed) works the same way. Who may vote is set separately, by the poll's
[Houses and Entrances](polls.md#creating-a-poll).

## Warnings

**Chats** warns when:

- the bot cannot send messages in a chat (it is restricted there);
- the **Penalties** module is on and the bot lacks **Ban users** or **Delete messages** in a chat.

## Notifications

**Community → Notifications** chooses, for each kind of the system's own notices, who gets it:
**Nobody**, **Every admin** (privately in the bot, in each admin's language) or **Labels** (every
accepted chat, topic and person with the bot carrying any of the chosen labels). The kinds:

| Kind | When | By default |
| --- | --- | --- |
| **New applications** | someone applies; the name, house, apartment and status, never the phone number | nobody |
| **Withdrawn consents** | someone withdraws a consent the community can't serve them without (membership and the other non-optional ones), or it expires; what happens to the data, and a link to the person's **Consents** tab | every admin |
| **Module problems** | a module was paused after errors, or one of its actions keeps failing | every admin |
| **Data erase requests** | someone asked in their cabinet to have their data erased; a link to the person's card ([when someone moves out](people.md#moved-out)) | every admin |

The page warns when the chosen labels reach no accepted chat or person. Deleting a label takes it
out of these settings; a kind left without labels goes to nobody. Notices that someone got or lost
Administrator or AI agent rights always go to every admin and can't be routed elsewhere: a hijacked
account must not hand out access unseen.
