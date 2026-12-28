# Doorbell

The **Doorbell** module turns a QR code into a doorbell. A visitor scans the code at an entrance, a gate or on a flat's own
door, and the people of that flat get a message in the bot with buttons to answer. It needs no intercom, wires or app: the
visitor uses Telegram. It is off by default; turn it on in **Modules and integrations → Modules**.

There are two kinds of code:

- **a shared one**, at an entrance, a house or a gate, works like an intercom panel: the visitor types the flat's number. An
  admin makes it.
- **a flat's own one**, a sticker in place of the number on the door, rings that flat at once. Its residents make it
  themselves in the cabinet.

![A flat's sticker in the cabinet: designs to choose from, and the bare code](/screenshots/en/cabinet-door-sign-light.webp){.shot .phone .light-only}
![A flat's sticker in the cabinet: designs to choose from, and the bare code](/screenshots/en/cabinet-door-sign-dark.webp){.shot .phone .dark-only}

## How a visitor rings {#visitor}

1. They scan the code. A page of your site opens and leads to the bot.
2. The bot asks for their phone number, once. **Without a number there is no ring**, so no one rings anonymously. A resident who
   scans the code skips this step.
3. At a gate of several houses they choose the house. At a shared code they type the flat's number.
4. They say who they are: **Guest**, **Courier**, **Repair worker** or **Other**.
5. The bot passes the answer on, or says after 3 minutes that nobody answered.

The bot never tells a visitor who lives in a flat, or whether anyone from it uses the system: a flat nobody would hear from
simply doesn't answer.

## How a resident answers {#resident}

The message says where the visitor stands, their name in Telegram, their phone and who they say they are. The cabinet home
shows the same ring with the same buttons.

| Button | What happens |
|---|---|
| **🏃 I'm coming** | The visitor is told someone is coming. |
| **📞 Send my number** | The visitor gets the resident's phone number, without a name. |
| **🙅 I can't** | The others in the flat may still answer. When nobody else is left, the visitor is told. |
| **🚫 Spam** | This person can't ring this flat any more. The visitor isn't told why. |

The first **I'm coming** or **Send my number** answers the ring for everyone in the flat. A ring nobody answered becomes
**Missed ring**. **Doorbell** in the cabinet lists the flat's rings of the last 30 days.

The bot can't make a phone call; it sends a message. On a silenced phone a ring is easy to miss.

## Whom it rings {#who}

Everyone recorded in the flat who uses the bot, with one rule: **while a tenant of the flat gets the rings, its owner
doesn't**. When the tenant moves out or turns the rings off, they go to the owner again by themselves.

In **Doorbell** in the cabinet everyone sees, for each of their flats, whether they are rung and why, and can:

- turn the rings on or off for themselves. This choice is stronger than the rule; **Back to automatic** returns to it;
- press **Do not disturb for 8 hours**.

None of this affects the others in the flat.

## A sticker for the door {#sticker}

**Doorbell → Make a door sticker** in the cabinet. Choose a design with the flat's number, then download:

- **PDF**: a page of the sticker's real size, 120 × 170 mm;
- **PNG** for ordinary printing;
- **SVG** for a print shop, at any size;
- or **only the QR code** (PNG, SVG), for a design of your own.

The code belongs to the flat, not to the person: everyone who lives there sees the same one. **Replace the code** makes a new
one and **Turn off** removes it; either way everything already printed stops working.

## In the panel {#in-the-panel}

**Community affairs → Doorbell**.

![Places with a code in the panel](/screenshots/en/admin-doorbell-light.webp){.shot .light-only}
![Places with a code in the panel](/screenshots/en/admin-doorbell-dark.webp){.shot .dark-only}

**Places** has the shared codes, for those who may manage the housing stock. **Add a place**: an entrance, a house, or a
place with a name of its own, such as a gate of several houses. **Sign** opens the designs, 240 × 170 mm and in the same
formats. Renaming an entrance or a house changes the words on the next print; the code stays the same.

Above the list are the numbers of the last 30 days: rings, answered, couldn't come, missed, spam, and how many flats have a code of their
own. **They are counts only.** Neither the panel, nor the action log, nor an AI agent shows who visited whom.

### Designs of your own {#designs}

![Designs of signs: shipped ones and the community's own](/screenshots/en/admin-door-designs-light.webp){.shot .light-only}
![Designs of signs: shipped ones and the community's own](/screenshots/en/admin-door-designs-dark.webp){.shot .dark-only}

Four designs come with Homelander: **Enamel**, **Embroidery**, **Graphic** and **Art deco**, each for an entrance and for a
flat. The **Designs** tab adds your own, for every house or only for one:

- **with your AI agent.** Connect it by [MCP](../mcp.md), show it a photo of the door and ask for a design. It reads the
  rules, draws, saves the design and gives you a link to look at it. Only Administrators can connect an agent;
- **by hand.** Download **SVG template** of any shipped design, change it in a graphics editor and add the file here. The preview
  shows it with a sample number. If something in the file isn't allowed, the panel says what.

A design is one file for all the entrances or all the flats: Homelander puts the number, the words and the code in. The
format is described in [How a sign's design works](sign-format.md).

An enabled design is offered at once: one for flats to the residents, one for entrances to the admins. Deleting a design doesn't affect
signs already printed.

The tab needs the permission **Design signs** (`signs.manage`), so a designer can have a [role](people.md) with only this
right.

### Limits {#limits}

| Limit | Value |
|---|---|
| Rings a day by one person | 30, changed in **Settings** (1 to 500) |
| The same flat, by the same person | once in 2 minutes, 3 times an hour |
| Marked as spam by three flats in a day | can't ring anyone until tomorrow |

A visitor doesn't become a user. Their name and phone are erased 30 days after their last ring or
[call to a car](vehicles.md#qr), and the rings are kept for 30 days.

## With an AI agent {#mcp}

An agent can make and rename places, propose removing one, read the counts, get the bare codes of places, and make designs.
See [AI agents](../mcp.md).
