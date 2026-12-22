# What's new

New and noticeably changed features, newest first: what each one is for and how to start using it. Fixes and small
changes are not here; the [Releases page](https://github.com/igorrius/homelander-bot/releases) lists everything. Before
you upgrade, see [Upgrading](upgrading.md).

Your version is at the bottom of the admin menu.

## 1.54: how the community is doing, on the Overview {#v1-54}

*December 22, 2026*

**What it is for.** The first page of the admin panel now shows what is going on in the community and where to act: the
entrance to put up the registration QR code in, neighbours who write in the chats but never registered, requests nobody
took yet.

**What it shows.** **Community life** covers the last 30 days:

- **Registration**: apartments with residents by day, and the entrances where the fewest are registered.
- **Chats**: messages by day and by topic, how many people write, and who of them is not registered (**Who** opens the
  list).
- **Vehicles**: registered cars, their owners, and how calls to owners ended.
- **Requests**: open ones, those nobody took, new ones per week, and how long closing usually takes.

**How an admin turns it on.** There is nothing to turn on: a card appears when its module is on, it has something to show
and your role may open its page. How many people write in the chats is known only with the
[Penalties](guide/penalties.md) module on. The chat chart fills up day by day after the upgrade; only numbers of
messages are kept, never texts.

**Cards from your modules.** An installed module can draw its own card there, such as whether the power is on. Modules do
not change by themselves: ask your AI agent to add an Overview card to the module, then apply its proposal.

**For AI agents.** The same numbers are in the `community_life` tool. See [AI agents (MCP)](mcp.md).

## 1.53: hand a message to a module {#v1-53}

*December 22, 2026*

**What it is for.** Someone posts an invoice in a work chat, or a neighbour writes to you with a problem. Before, you
had to retype it into a module's form. Now you hand the module the message itself, with its photos and PDFs.

**How people use it.** Both ways are only for people whose role allows it:

| | Forward to the bot | Reply with a command |
|---|---|---|
| Where | in the private chat with the bot | in a group an admin chose for the module |
| What to do | forward one or several messages, then tap what to do with them | reply to the message with the module's command, such as `/vote` |
| Best for | an album, several messages, a message from any other chat | one message in the chat where it is being discussed |
| Where the answer comes | in the same private chat | in private; the module may also post in the group, such as voting buttons |

**How an admin turns it on:**

1. **Get a module that can do it.** Ready-made modules do not change by themselves. Ask your AI agent to add this to
   yours: the playbook has a [request you can copy and an example](guide/module-playbook.md#message-vote). Then apply
   the agent's proposal.
2. **Give the permission.** In **Residents → Roles**, add the module's permission to the role of the people who should
   use it. Forwarding works from this moment.
3. **For commands, choose the chats** in the module's settings. Until you choose one, the command works nowhere.
4. **For commands, check the bot in those chats.** **Bot writes here** must be on. If the bot is not an admin of the
   group, turn its privacy mode off in BotFather, then remove it from the group and add it again.

**What the module learns.** Only the message it was handed, never the name of who wrote it. Other messages in the group
stay anonymous to modules. More: [Handing a message to a module](guide/modules.md#messages).

**For AI agents.** An agent with the `settings` scope can now also read and change the settings of modules you
installed, for example choose those chats. Secret settings are filled only in the panel. See
[AI agents (MCP)](mcp.md).

## 1.51: files in modules, one file store {#v1-51}

*December 21, 2026*

**What it is for.** A module's form can take photos and PDFs, for example an invoice with a question to the board, and
the module can show them on its page and send them in messages. All private files (scans, receipts, attachments,
signatures) are now kept in one place with one backup.

**How to start:**

- Ask your AI agent to add a file field to the module's form.
- If you use S3 for backups, files now live there too. Read [what changes](upgrading.md#file-store) before upgrading
  from an older version, and make a backup.

## 1.50: merging duplicate accounts {#v1-50}

*December 21, 2026*

**What it is for.** Someone registered twice, with two phones or two Telegram accounts, and their premises and roles
are split between the two.

**How to start.** Open the duplicate's card, choose **Merge with…** and pick the account to keep. You see what will move
before anything changes. More: [Merging duplicate accounts](guide/people.md#merge).

## 1.46–1.47: signatures from Diia and Vchasno, requests in projects {#v1-46}

*December 18–20, 2026*

- **Documents for signature** accept the files Diia makes by default and PDFs with the signature inside, such as from
  Vchasno. An admin can download a copy with a stamp for each valid signature. More:
  [Copy with stamps](guide/signatures.md#copy).
- **Requests in a project.** When many residents write about one problem, a dispatcher moves their requests into a
  project, and everyone hears about its progress. More: [Requests done in a project](guide/requests.md#projects).

## 1.44: tax numbers of owners {#v1-44}

*December 17, 2026*

**What it is for.** An owner's card can hold their tax number (РНОКПП), stored encrypted. Only roles with the
**Owners' sensitive data** permission see it, and every look goes to the action log. More:
[Tax number](guide/property.md#tax-id).

## Earlier versions

See the [Releases page](https://github.com/igorrius/homelander-bot/releases).
