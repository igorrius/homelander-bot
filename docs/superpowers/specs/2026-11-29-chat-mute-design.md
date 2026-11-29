# Chat mute: an "active / muted" switch per chat

Status: approved by the owner (2026-11-29).

## Why

The owner adds the bot to a group to experiment and must not send anything
there by accident. They also want to cut the bot off from a group right away
without making it leave. A switch on each chat says whether the bot may write
there.

## What muted means

- The bot **sends nothing** to a muted chat or any of its topics. That covers
  sends to labels and broadcasts, feed posts, the "Send to chat" of a page,
  application notices sent to a label, test sends, and the `/rules` answer.
- The bot **still reads and tracks** the chat: new topics, members, its own
  rights, and the message log.
- **Moderation keeps working** (owner's decision). Restricting, banning,
  kicking and deleting messages, and admins' `/mute` and other commands, work
  as in an active chat. Penalty notices go to people's private chats, not to
  the group, so they are not affected.
- Commands in a muted chat get no reply (`/rules` stays silent).
- Messages already queued for the chat when it is muted are not delivered.
  The outbox marks them failed with the error "chat muted". They are not held
  for later.

## Defaults

- **A chat the bot first sees from now on starts muted** (owner's decision).
  That includes a chat an active admin added, which is accepted at once but
  stays silent until someone switches it on.
- Chats that exist when the migration runs stay active.
- A chat the bot is added to again after it left starts muted too (implementer's call after review: a fresh start, like a new chat).
- When a group becomes a supergroup (a new chat id), the merged chat keeps
  the old chat's switch.

## Approaches considered

- **A. A separate `muted` flag next to the state (picked).** The check sits in
  three places: resolving a label target to a destination (`Notifier.target`),
  the outbox worker just before it sends, and the bot's `/rules` answer.
  Moderation still sees the chat as accepted. Anything new that sends through
  the outbox gets the check for free.
- B. A new chat state "muted". Rejected: moderation, the message log and
  penalty checks test `State == accepted` and would stop in a muted chat,
  which is against the owner's decision. It would also touch the penalties
  module that another session is working on.
- C. A check in the Telegram adapter's `Send`. Rejected: the adapter has no
  database, queued rows would fail with odd errors, and `/rules` sends
  directly and would still need its own check.

## Design

- Migration `0014_chat_mute.sql`: `ALTER TABLE chats ADD COLUMN muted INTEGER
  NOT NULL DEFAULT 0`. New rows are created muted by the domain, not by the
  column default, so existing rows stay active.
- `domain.Chat.Muted bool`. `ChatService.getOrCreate` sets it on a new chat.
  `merge` copies it from the old chat.
- `ChatService.SetMuted(ctx, id, muted, actor)`: refused (`ErrConflict`) for a
  chat the bot has left. Setting the value it already has does nothing and
  writes no audit entry. Otherwise the change is written to the audit log as
  `chat.muted` / `chat.unmuted`, target `chat:<id>`.
- `ChatService.IsAccepted` is unchanged (it gates reading and moderation).
  A new `ChatService.MaySend(ctx, messenger, externalID)` is true for an
  accepted chat that is not muted. The bot uses it for `/rules`.
- `Notifier.target` skips a muted chat and its topics, the same way it skips
  one that is not accepted. Test sends to a muted chat or topic therefore
  queue nothing.
- `OutboxWorker.deliver`: before sending to a destination that is a known
  chat, it reloads the chat. If the chat is muted, the row fails with
  "chat muted" and nothing is sent. Private chats are not in the chats table
  and are not affected.
- HTTP: `POST /api/v1/admin/chats/{id}/mute` and `.../unmute` (204), and
  `muted` in the chat DTO.
- Label `users[].reachable` is unchanged (people only). The web's
  `reachesSomeone` stops counting muted chats.

## Admin panel

- Each chat card that is not left has a switch, "Bot writes here" (on means
  active). When the chat is muted, the card shows a "Muted" badge next to the
  state badge, and a short note: "The bot sends nothing here: no broadcasts,
  feed, pages or /rules. Moderation still works."
- Test-send buttons are hidden on a muted chat and its topics.
- A label that reaches only muted chats shows the existing "reaches nobody"
  warning.

## Not in scope

- Muting a single topic (the switch is per chat).
- Changes to the penalties module's files.
- An MCP tool for the switch.

## Left to the builder

The exact wording of texts (uk/en), where the switch sits on the card at
375 px, and test layout.
