# Pets

The **Pets** module helps an animal get home. Residents add their pets in the cabinet; whoever finds one scans the code on its
tag or sends a photo, and the owner gets a message in the bot at once. Everything stays inside your community's Homelander: no
outside service learns whose pet it is. The module is off by default; turn it on in **Modules and integrations → Modules**.

## My pets {#mine}

**My pets** in the cabinet has the resident's pets. For each one:

- **Kind**: dog, cat or other;
- **Description**: one line with the name and the looks, such as "Lara, a red dachshund";
- **Photo**, if they like: seen by the owner, the people the pet is shared with and the admins. It is kept
  small (up to 1280 pixels), so it opens quickly, and without the place the phone writes into a photo;
- **QR code the tag already has**, if the pet wears [another service's tag](#tags);
- **Shared with the people I live with**: see [below](#household).

Other residents don't see the list, except for the pets shared with them. One person may have up to 10 pets. If the community's
[personal data rules](privacy.md) ask for consent to the register, it is asked with the first pet, and withdrawing it deletes the
person's pets. "My data" downloads include them.

![My pets and a found dog waiting for an answer](/screenshots/en/cabinet-pets-light.webp){.shot .phone .light-only}
![My pets and a found dog waiting for an answer](/screenshots/en/cabinet-pets-dark.webp){.shot .phone .dark-only}

### One pet for the whole household {#household}

Nobody at home needs to add the same dog twice. While **Shared with the people I live with** is on, the other residents of the flat:

- see the pet in their own **My pets**, and can edit its description, photo and codes;
- are called too when it is found. The first answer counts, and the others see that someone is already on the way.

Only the person who added the pet can remove it, stop sharing it or show a phone number on the code's page; the number shown is theirs.

The people you live with are the residents registered in the same flat; the form names them. An owner and a tenant of one flat
don't count as living together, and neither do people who share a parking space or a storeroom. For a new pet the switch is on
when someone else is registered in the flat; for pets added before version 1.69 it is off.

## The pet's own QR code {#qr}

Press **QR code** by a pet, then **Make a QR code**. Two kinds of files are ready:

- **Round tag, 32 mm**: black on white with a hole for the ring. SVG is for an engraving or print shop, PNG for ordinary printing;
- **only the QR code**, for a tag of another shape.

Homelander does not make tags: take the file to any shop that engraves or prints them, and try the code on one tag before you
order several.

**Whoever scans it** with an ordinary phone camera opens a page of your site and goes on to the bot in Telegram. The bot asks for
their phone number first, then where the animal is: a few words or a location. The owner gets the call with the finder's name,
phone and the place on the map. The code has no name, flat or phone in it, but it leads to your community's site.

**A finder without Telegram** can't use the bot. An owner who wants to be reached by them too turns on **Show my phone on the
code's page** for that pet. Then everyone who scans the tag sees the number, so it is off until the owner turns it on.

**Replace the code** makes a new one, **Turn off** removes it; either way a tag with the old code stops working, as it does when
the pet is removed.

![A pet's QR code with files for a tag](/screenshots/en/cabinet-pet-qr-light.webp){.shot .phone .light-only}
![A pet's QR code with files for a tag](/screenshots/en/cabinet-pet-qr-dark.webp){.shot .phone .dark-only}

## A tag of another service {#tags}

Many pets already wear a tag with a QR code, such as Animal ID. Such a code is a link to that service, so an ordinary phone
camera always opens their site; Homelander can't change that, and the tag goes on working there. But when a resident scans the
same tag **in Homelander**, the owner is called here.

The owner writes the tag down once, in the pet's card: **Scan** with the camera, **From a photo**, or type the short code printed
beside the QR. Letters and digits that look alike on a small tag (A and 4, O and 0, I, L and 1) count as the same when a tag is
looked up.

## Found an animal {#found}

**I found an animal** is on the cabinet home and in **My pets**.

- **It has a tag**: scan it, read it from a photo or type the code. Both the codes made here and other services' tags work. The
  owner gets a message at once. If nobody has registered the tag, send a photo instead.
- **No tag**: choose the kind and add a photo. The photo goes privately to the residents who have registered such a pet, with the
  buttons **It's mine** and **Not mine**.

In both cases the finder can write where the animal is.

**In the bot** it is the command `/pet`, also in the bot's menu. Send the animal's photo and choose its kind, or type the code from
the tag; then write where it is or send a location. **📷 Scan the tag** opens the scanner in the cabinet: the bot itself can't read a
QR code from a photo.

![The form of someone who found an animal](/screenshots/en/cabinet-pet-found-light.webp){.shot .phone .light-only}
![The form of someone who found an animal](/screenshots/en/cabinet-pet-found-dark.webp){.shot .phone .dark-only}

What the owner can answer:

| Button | What happens |
|---|---|
| **🏃 I'm coming** or **🐾 It's mine** | The finder is told. **📞 Send my number** stays. |
| **📞 Send my number** | The finder gets the owner's number: only after this press, and only they. |
| **🙅 Can't come** or **Not mine** | The finder is told that the owner can't come; "not mine" tells nobody. |
| **🚫 Spam** | For a call by a code. The person can't call about this pet any more. |

Several people may press **It's mine** on one photo: the first may be wrong, so the finder decides whom to give the animal to.
The finder ends the search with **End the search** once the animal is home.

**Who sees whom.** An owner called by a code sees the finder's name and premises. On a photo only someone who pressed **It's
mine** sees them. The finder never sees the owner's name, flat or phone unless the owner sends the number.

## Showing the photo in a chat {#announce}

An animal without a tag may belong to someone who never registered it. Choose a [label](chats.md#labels) in **Show the photo in a
chat**: if nobody has claimed the animal in time, the photo and the place go to the chats and forum topics with that label,
without the finder's name. The finder is told so before they send the photo. Any resident can then answer **It's mine** in **My
pets**, and the post changes once the owner turns up. Animals with a tag are never shown.

## In the panel {#in-the-panel}

**Community affairs → Pets** has three tabs, for people with the permission **Manage pets**:

- **Pets**: everyone's pets with their owners, found by the description, the tag's code or the owner's name. An admin can remove
  one, not change it. **Download CSV** gives the register without phones and needs the permission to manage personal data.
- **Found**: the animals found in the last 90 days, who found them, where, and what the owners answered.
- **Settings**.

![Pets in the panel](/screenshots/en/admin-pets-light.webp){.shot .light-only}
![Pets in the panel](/screenshots/en/admin-pets-dark.webp){.shot .dark-only}

| Setting | Default | |
|---|---|---|
| Calls by a QR code | on | Off: codes made here stop working, and residents can't make new ones. |
| A call lasts | 24 h | After that it can't be answered. 72 hours at most. |
| Calls a day from one person | 5 | Residents and outsiders alike. |
| Wait for an answer | 15 min | Then the finder is told that nobody has answered yet, and the photo goes to the chat, if one is chosen. |
| Show the photo in a chat | off | The label whose chats get it. |

A person's card has a **Pets** section. Every added, changed and removed pet, every call, answer and sent phone is in the audit
log.

Found animals and their photos are deleted after 90 days. An outsider's name and phone are erased 30 days after their last call.

## AI agents {#mcp}

Through [MCP](../mcp.md) an agent reads `pets_stats`: how many pets, owners and tags there are and the calls by day with the answer
rate, never names, phones, descriptions or photos. It reads and changes the settings with `module_settings_get` and
`module_settings_save` (code `pets`). Whose pet is whose is only in the panel.
