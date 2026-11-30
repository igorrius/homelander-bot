# Resident cabinet

The cabinet at `/my` is the residents' side of Homelander: a small web app they can install on the
phone's home screen. Every active account can open it; admins have **My cabinet** in the panel.

## Getting in

- `/cabinet` in the bot sends a one-time link (5 minutes): one tap and they are in.
- Or `/login`, the phone and a code from the bot.

## What residents see

On a wide screen the sections are in a sidebar, on a phone in a bottom bar: **My home** and the
sections of modules that are on (**News** from the feed, **Polls**).

![The resident cabinet on a phone](/screenshots/en/cabinet-home-light.webp){.shot .phone .light-only}
![The resident cabinet on a phone](/screenshots/en/cabinet-home-dark.webp){.shot .phone .dark-only}

**My home** is a column of cards. Each appears only when it has something to show:

| Card | Shows |
|---|---|
| **Latest news** | Pinned [important posts](modules.md#important-posts) first, highlighted, then the newest feed posts, with **All posts**. |
| **Waiting for your vote** | Open [polls](polls.md) where the person's apartment has not voted yet. |
| **Penalties** | When the person has an active penalty, an open appeal, or a penalty in the last 90 days. Leads to **My penalties**. |
| **Community pages** | Published pages the person may read: rules, contacts, how-tos. |
| **Install the app** | Installs the cabinet. On iPhone: **Share → Add to Home Screen**. |
| **My home** | Apartment, house, floors and residency status. |
| **Profile** | Name, phone, whether Telegram is linked, language. Changes go through an admin. |

**My penalties** lists the person's penalties with status, end and reason, and lets them
[appeal](penalties.md#appeals).

## Languages

The cabinet, the site and the panel are in Ukrainian and English; the **Language** switch is in the
header. Texts admins write (welcome text, posts, pages, data) can be filled per language; a missing
translation falls back to another language with a note. The bot writes to each person in the
**Language of bot messages** set on their card.
