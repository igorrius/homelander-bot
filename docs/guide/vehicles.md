# Vehicles

The **Vehicles** module keeps residents' cars, so that an admin can find a car's owner by its
plate, and a resident can reach the owner at once with **Call the owner**. Residents add their own
cars in the cabinet; admins don't check them, but they see every car and can fix or remove one. It is
off by default; turn it on in **Modules and integrations → Modules**.

## Plates {#plates}

A plate is kept and shown in one form, whoever typed it and however: `ка 1609-тв` becomes
`KA1609TB` in the cabinet, the panel, the bot and the CSV, and every search matches that form. It
doesn't depend on a country's format. It only removes what differs when two people type the same
plate:

- upper case, with no spaces, dashes, dots or other separators;
- Cyrillic and Greek letters that look like Latin ones (А В Е І К М Н О Р С Т У Х and their Greek
  twins) count as Latin, so `АА 1234 ВВ`, `aa-1234-bb` and `AA1234BB` are one plate;
- every other letter stays as it is: `MÜ` and `MU`, or `Š` and `S`, are different plates, and so
  are `O` and `0`.

A plate has 2 to 16 letters and digits. Several residents may register the same plate (a family
car); one person can't add the same plate twice, and has at most 10 cars.

## In the cabinet {#in-the-cabinet}

**My cars** lists the resident's cars with **Add a car**, **Edit** and **Remove**. Other
residents never see anyone's list. Where the community's
[personal data rules](privacy.md) ask for consent to the register, the first car asks for it.
Withdrawing that consent removes the person's cars once the rule's retention passes. The person's
data download includes their cars.

## In the panel {#in-the-panel}

**Community affairs → Vehicles** lists every car with its owner, newest first. Type any part of a plate,
in any of the ways above, or the owner's name to find it. **Edit** fixes a plate or a name and
**Remove** deletes a car. **Download CSV** gives the whole register (plate,
the car's name, the owner, their premises, when it was added; no phones), and the download is in the
audit log. The person card has a **Cars** section (under Modules) with that person's cars. Every add, change and removal is
in the audit log.

The **Calls** tab is the log of every call of the last 90 days: when, the plate, who called and from
which premises, the reason, each owner's answer, and whether the admins were told. Calls older than
90 days are deleted. The **Settings** tab holds the [limits and escalation](#settings).

## Call the owner {#call}

A car blocks the way out, its lights are on, or someone hit it: any active resident or admin types its
plate, and everyone who registered that plate gets the call at once, in the bot and on the cabinet
home. A family car registered by two people reaches both.

- **In the cabinet**: **Call the owner** on the cabinet home and on **My cars**. Type the plate, choose
  what happened (**Blocking the way out**, **The car was hit**, **Lights left on**, **The alarm is
  going off**, **Other**) and, if you like, a few words (required for **Other**, up to 200 characters).
- **In the bot**: `/car`. The bot asks for the plate, then the reason with buttons; **Other** asks for
  the note. **Cancel** at every step; a step waits 10 minutes.

A plate nobody registered, or your own car, is refused at once with a word to ask the admins.

**Nobody is anonymous.** The owner sees the caller's name and premises. The caller's phone is never
shown to the owner.

### What the owner gets {#owner}

A private message in the bot with the car, the reason and who calls, and four buttons. The cabinet
home shows the same call with the same buttons.

| Button | What happens |
|---|---|
| **🏃 I'm coming** | The caller is told the owner is coming. The other owners' buttons go: the call is answered. The owner keeps **📞 Send my phone number**. |
| **📞 Send my phone number** | The caller gets the owner's name, premises and phone. The phone goes only on this press, only to this caller, only for this call. |
| **🙅 Can't come soon** | The caller is told at once, and the call goes to the [escalation](#settings) at once. Other owners may still answer. |
| **🚫 Spam** | The caller is told the call was declined, and the admins are told about the spam. Two spam marks in a day stop the caller from calling until the day is over. |

When everyone the call reached pressed **Can't come soon** or **Spam**, the call is declined. Once
someone answers or the call ends, every owner's message is updated and loses its buttons.

### What the caller gets {#caller}

The bot writes to the caller when an owner answers, when the admins are told, and when nobody
answered before the call ended. The cabinet shows the caller's calls of the last day with their
state, who answered and, when the owner sent it, the phone as a link to dial.

### Limits and escalation {#settings}

**Community affairs → Vehicles → Settings**:

| Setting | Default | |
|---|---|---|
| Calls an hour, Calls a day | 5, 20 | Per caller; 0 turns a limit off. |
| Same plate again after | 10 min | One caller can't call the same car sooner. |
| A call lasts | 60 min | After this the owners' buttons stop working and an unanswered caller is told. |
| Who hears about calls nobody answers | People who manage vehicles | **People who manage vehicles** (the `vehicles.manage` permission), **People with a label** or **Nobody**. |
| Announce in a group | off | A label; its chats and forum topics get a public post. |
| Tell them after | 10 min | If no owner answered by then. Used by both the escalation and the announcement. |

Apart from these settings, a person may try at most 20 plates an hour, found or not: past that every plate gets the same "try later", so nobody can try plates one after another to learn whose cars are here.

The escalation is a private message in the bot with the plate, the reason, the caller and the owners,
**with their phones**, so that someone can phone them. That is why a label sends it only to the people
who have the label, never to the label's chats. It also goes at once when an owner presses **Can't
come soon** (once per call) or **Spam**.

**Announce in a group** is separate from who hears the escalation. Hang a label on a chat or a forum
topic (say, a "Cars" topic) and choose it here. When no owner answers in time, that chat gets a
public post with the plate and the reason only, with no names, flats or phones:

> 🚗 The owner of the car **KA1609TB** is asked to come to it.
> Reason: it blocks the way out.

When an owner then answers, the post changes to "✅ The owner of the car KA1609TB has answered the
call", and when the call ends without one, to "The call has ended". An owner's **Can't come soon**
and **Spam** are never announced. A community whose admins don't handle cars can set the escalation
to **Nobody** and announce only in the group. The people who have the label get the same post
privately.

### Calls by a QR code {#qr}

**Call the owner** needs an account. With a QR code on the car, someone from outside can call too: a courier, a driver
from the next yard. Turn on **Calls by a QR code** on the **Settings** tab; it is off by default.

**The resident** presses **QR code** on a car in **My cars**, then **Make a QR code**, and downloads a page to print (PDF, A4):
a **card for the windshield**, a **small sticker** or a **sheet of 10 stickers**, each with the plate, so that
the codes of several cars are not mixed up, and the words "Is this car in your way? Scan the code to call its owner" in the
language of the cabinet. They are black on white, for any printer; cut along the frame. For a plate of their own there is
the bare code, with no text or design: PNG for ordinary printing, SVG for a designer. The code itself carries no plate, name, flat or phone, but it leads
to your community's site, so whoever scans it can tell which community the car is from. **Replace the code** makes a
new one and **Turn off** removes it; either way everything already printed stops working. Removing the car does the same.

**The person who scans it** opens a page on your site and goes on to the bot in Telegram. The bot asks for their phone
number first and says that the owner will see it. Without a number there is no call. Then they choose the reason,
and the bot tells them the owner's answer, or that nobody answered. A resident who scans the code gets the ordinary
`/car` dialog instead.

**The owner** gets a usual call, marked "not a resident, by the QR code", with the caller's name in Telegram and their
phone. The buttons are the same, with these differences:

- **📞 Send my phone number** sends the number alone, without the name and premises;
- **🚫 Spam** stops this person from calling this car for good; the admins are not told.

Such a call reaches only the resident who made the code, even when others registered the same plate. It is never
escalated to admins or announced in a group: the car may be anywhere in the city.

| Setting | Default | |
|---|---|---|
| Calls by a QR code | off | While it is off, the codes already printed don't work. |
| Calls a day from one outsider | 3 | Counts all cars. |
| Calls a day to one car | 10 | From everyone outside together. |

**Same plate again after** and **A call lasts** apply to these calls too.

An outsider doesn't become a user and never appears among the people or the applications. Their name and phone are erased
30 days after their last call; the log keeps the call with the **QR** mark. A spam block outlives that: it is
kept as a one-way hash, not as the number.

Every call, answer, shared phone, spam mark, escalation, announcement and change of a QR code is in the audit log.

## Modules and AI agents {#modules}

A [module](build-a-module.md) can use the register when the admin installs one that asks for it in its
manifest (`"vehicles": {"read": true, "call": true}`), say, a plate camera at the gate that calls the
owner of a car standing in the way:

- `vehicles.normalize(plate)` gives the plate's normalised form (anyone);
- `vehicles.lookup(plate)` says who registered it, as user and premise ids, never names or phones; every
  lookup is in the audit log (`read`);
- `vehicles.call(plate, reason, note)` calls the owners on the module's behalf: they see the module's
  name, and the limits above count the module's calls (`call`);
- the events `bus:vehicle.added`, `bus:vehicle.changed`, `bus:vehicle.removed` and `bus:vehicle.call`
  (made, answered, escalated, ended) reach a module with `read`.

An AI agent connected over [MCP](../mcp.md) gets `vehicles_stats`: the number of cars, owners and plates
and the calls by day with the answer rate, with no names, phones or plates. It reads and changes the
settings with `module_settings_get` and `module_settings_save` (code `vehicles`). Who owns which car stays
in the panel.
