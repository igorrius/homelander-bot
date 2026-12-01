# Resident cabinet

The cabinet at `/my` is the residents' side of Homelander: a small web app they can install on the
phone's home screen. Every active account can open it; admins have **My cabinet** in the panel.

## Getting in

- `/cabinet` in the bot sends a one-time link (5 minutes): one tap and they are in.
- Right after a person shares their phone in the bot, the bot sends the same kind of link, so the
  first visit needs no code.
- Or `/login`, the phone and a code from the bot. The code comes with a **🔑 Log in without the code**
  button, so in Telegram one tap is enough.

Telegram opens links in its own browser, which hides the chat. The login page remembers for
5 minutes that a code was sent: a person can close it, read the code in the bot and open the page
again without being asked for the phone or getting a new code.

## What residents see

On a wide screen the sections are in a sidebar, on a phone in a bottom bar: **My home** and the
sections of modules that are on (**News** from the feed, **Polls**).

![The resident cabinet on a phone](/screenshots/en/cabinet-home-light.webp){.shot .phone .light-only}
![The resident cabinet on a phone](/screenshots/en/cabinet-home-dark.webp){.shot .phone .dark-only}

**My home** is a column of cards. Each appears only when it has something to show:

| Card | Shows |
|---|---|
| **Latest news** | Pinned [important posts](modules.md#important-posts) first, highlighted, then the newest feed posts, with **All posts**. |
| **Waiting for your vote** | Open [polls](polls.md) where one of the person's premises has not voted yet. |
| **Penalties** | When the person has an active penalty, an open appeal, or a penalty in the last 90 days. Leads to **My penalties**. |
| **Community pages** | Published pages the person may read: rules, contacts, how-tos. |
| **Install the app** | Installs the cabinet. On iPhone: **Share → Add to Home Screen**. |
| **My home** | Each of the person's premises: house, entrance (when the house has them), number and type ("apt 512", "parking П-14"), floor, the house's floors, the total and living area and rooms (when an admin filled them in), and the residency status. Never anyone else's. |
| **Profile** | Name, phone, whether Telegram is linked, language. Changes go through an admin. |

**My penalties** lists the person's penalties with status, end and reason, and lets them
[appeal](penalties.md#appeals).

## Languages

The cabinet, the site and the panel are in Ukrainian and English; the **Language** switch is in the
header. Texts admins write (welcome text, posts, pages, data) can be filled per language; a missing
translation falls back to another language with a note. The bot writes to each person in the
**Language of bot messages** set on their card.
