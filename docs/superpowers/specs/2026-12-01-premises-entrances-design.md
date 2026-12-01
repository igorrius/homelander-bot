# Premises register — entrances (addendum)

- **Date:** 2026-12-01
- **Status:** Agreed with the owner (2026-12-01) after trying step 1 on the test client.
- **Extends:** [premises register design](2026-12-01-premises-register-design.md) (steps 1–2 merged as
  #119 and #121). Replaces its non-goal "entrance / section hierarchy inside a house".

## 1. Why

Step 1 assumed every entrance is entered as its own "house". That fits a big complex whose sections
are separate buildings (the owner's own: 7 sections, each a house with its own forum topic), but not
a small five-storey block with four entrances of 10–20 flats (the test client's house, 40 flats). There, a house with entrances inside is the natural picture, and the old Ukrainian numbering
runs through the entrances: entrance 1 bottom to top, then entrance 2, and so on.

**Any building layout must work**, and they mix in one community: sections as houses, houses with
entrances, houses with neither, one chat shared by two small houses.

## 2. Entrance is an entity

- `entrances`: `id, house_id, number` (1, 2, 3… order and default name), `name` (optional; shown as
  "Під'їзд N" / "Entrance N" when empty, e.g. "Секція А"), `sort_order`.
  `UNIQUE(house_id, number)`.
- `premises.entrance_id` nullable; when set, the entrance belongs to the premise's house. Apartments,
  technical rooms and any other type may have one.
- A house may have no entrances at all: it works exactly as in step 1. Sections modelled as houses
  stay as they are.
- An entrance with premises cannot be deleted; renaming changes it everywhere.
- Why an entity and not a text field (owner's decision): entrances will carry their own things —
  forum topics (§6), polls and posts for one entrance, stats and the floor grid per entrance,
  technical rooms of an entrance, later door / intercom control — and a name kept in one place.

## 3. Rules with entrances and exceptions

A rule gains **entrances from–to** (optional; empty = the house has no entrances or the rule ignores
them). Numbering of one rule runs **entrance by entrance, each bottom to top, floor by floor, left to
right**, continuing between entrances (entrances 1–4, floors 1–5, 2 per floor, from 1 → entrance 1:
1–10, entrance 2: 11–20…).

Each rule may have **exceptions**: rows "entrance · floor · N premises" (N may be 0: an entrance
hall, a pram room). The generator honours them while numbering, so later numbers shift exactly as in
real life (entrance 2 with one flat on floor 1 → entrance 2: 11–19, entrance 3: 20–29…). Exceptions
also work without entrances ("floor 1 · 1 premise"). Under the rules panel the summary shows the
number range per entrance ("entrance 2: 11–19"), so the admin can compare with reality before Apply.

Apply (step 1 §5.2) **creates missing entrances** the rules mention, sets `entrance_id` and floor on
matched `rule` / `migrated` premises (this is how a migrated 40-flat house get their
entrances and floors from one rule and one exception), and never removes an entrance. Exceptions are
part of the rule: changing them is a rule change and goes through the Apply preview.

## 4. Floor grid and the rest of the admin panel

- In a house with entrances, the grid shows **entrances side by side as column groups** with a header
  ("Під'їзд 2", or its name; click to rename), floor labels once on the left. Premises without an
  entrance form their own group at the end; premises without a floor stay in the "No floor" row.
  The house still scrolls inside its card; the layout check covers a house with 4 and with 7+
  entrances at 1280 and 375.
- The popover gains an **Entrance** select (the house's entrances, or none). Picking a different
  entrance by hand makes the premise `manual`, like number / type / floor.
- Premises list: entrance column and filter. Premise card: entrance.
- House stats: counts by entrance where the house has them.
- CSV import (step 2) and the CSV template / export gain an `entrance` column (number or name);
  an unknown entrance number in a house is created on Apply and listed in the preview.

## 5. Residents and polls

- Registration and the residency picker stay the same (a number is unique in its house); the label
  may add the entrance: "Будинок 2 · під'їзд 2 · кв. 17" **(call)**.
- Cabinet "My home" shows the entrance.
- Polls: next to **houses**, a poll can be limited to **entrances** (eligibility: residents of
  premises in those entrances). Where it is announced stays the poll's labels (§6).

## 6. Chats and topics: labels, no new link

Where a message goes is already decided by **labels** (chats and forum topics carry labels; a poll's
"Announce in chats" and the Feed's "Also post to" pick labels). That covers every layout without a
new house ↔ chat link (owner, 2026-12-01): a label "Секція 3" on the section's topic, one label on the
chat two small houses share, a label per entrance topic, or none. Nothing to build here; the docs
show these setups.

## 7. Migration and safety

New migration file: `entrances`, `premises.entrance_id`, rule entrance range and exceptions table.
Additive only: existing houses get no entrances, nothing else changes, so merging to `main` (which
deploys to the test client) is safe.

## 8. Docs

Housing stock guide (EN + UK): entrances, the rule with entrances and exceptions with a
four-entrance example (made-up address), the side-by-side grid, import column. No
presentation changes (updated once when the register is done).
