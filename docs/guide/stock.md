# Housing stock

The housing stock is every premise of the community: apartments, non-residential premises (shops,
offices), technical rooms, parking places and storage rooms. Each premise has its house, floor,
number and type. People register in a premise, polls count votes by premise, and the site shows
counts of premises.

Find it in the admin panel under **Community → Housing stock**. It has two views: **Floors** (one
floor grid per house) and **List**.

## Houses

A house is one building or one section of a big building: whatever residents pick when they
register. Each house has a **Building** kind:

| Kind | Meaning |
|---|---|
| **Residential house or section** | Has flats. Its premises are offered at registration. |
| **Non-residential building** | A separate parking building, a boiler house. It has premises and a place on the home page's map; its parking places and storage rooms can still be found at registration. |

A building with several entrances can be entered as one house per entrance, for example
"Bldg 2 · entrance 3".

**Floors** of a house is optional. When it is empty, the home page draws the house as high as its
highest premise.

Premises of the **whole community** that belong to no house (a boiler room or a parking lot shared
by the whole quarter) are under **Common**.

## Rules

A house's premises are made from floor **rules**. A rule says: floors *from* … *to* (floor 0 is
skipped, floors below ground are negative), so many premises **per floor**, of a **type**, numbered
with a **prefix** from the **first number**. Numbers run floor by floor upwards and continue from
floor to floor: with 6 per floor from 470, the 3rd floor gets 470–475 and the 4th 476–481.

A typical section:

| Floors | Per floor | Type | Prefix | First number | Makes |
|---|---|---|---|---|---|
| −2 … −1 | 8 | Parking place | П- | 1 | П-1 … П-16 |
| 1 … 2 | 4 | Non-residential | Н- | 1 | Н-1 … Н-8 |
| 3 … 25 | 6 | Apartment | | 470 | 470 … 607 |

Below the rules a summary shows what they make ("Will be: Apartments: 138 · Non-residential: 8 ·
Parking places: 16"). Changing rules changes nothing until you apply them.

![Rules and the floor grid of a section](/screenshots/en/admin-stock-light.webp){.shot .light-only}
![Rules and the floor grid of a section](/screenshots/en/admin-stock-dark.webp){.shot .dark-only}

## Apply

**Preview changes** compares what the rules make with the house's premises, by number:

| List | What happens |
|---|---|
| **Create** | Numbers the rules make that the house does not have yet. |
| **Update** | Numbers both have, where the floor or type differ. A premise left from the apartment range (no floor yet) gets its floor here. |
| **Remove** | Premises made by rules or left from the range that the rules no longer make. |
| **Keep as is** | Premises edited by hand (never touched), and premises with residents or votes (never removed). |

Check the lists and press **Apply**. Everything happens at once, with one entry in the audit log.

## The floor grid

Floors are rows, the highest at the top; premises without a floor are in a row of their own at the
bottom. Each row ends with **+**.

- **Click a premise** to edit it in a small window next to it: number, type, floor, notes, **Save**,
  **Delete**, and **Card**. The number is checked as you type: two premises of one house cannot share a
  number.
- **Click +** to add a premise on that floor. The next free number is proposed; closing the window
  without saving creates nothing. Esc or a click outside closes it.
- On a phone the window opens from the bottom of the screen.
- **Colour** by **Type** or by **Registration** (has residents / empty). Colours are for admins only;
  residents and the site never see who lives where or which premises are empty.
- A small red corner marks a premise **edited by hand**.

Editing the number, type or floor of a premise made by a rule makes it hand-made: from then on Apply
leaves it alone. Deleting a premise made by a rule is remembered, so the next Apply does not create
it again. A premise with residents or votes cannot be deleted.

Exceptions are made right on the grid: an apartment added later on a technical floor (click **+** on
that floor and type its number), a shop among the flats of the first floor (click the flat, change
its type), a storage room that was never built (delete it).

![Editing a premise in its popover](/screenshots/en/admin-stock-popover-light.webp){.shot .light-only}
![Editing a premise in its popover](/screenshots/en/admin-stock-popover-dark.webp){.shot .dark-only}
![The editor on a phone opens from the bottom](/screenshots/en/admin-stock-phone-light.webp){.shot .phone .light-only}
![The editor on a phone opens from the bottom](/screenshots/en/admin-stock-phone-dark.webp){.shot .phone .dark-only}

## List and card

**List** shows every premise with a search by number and filters by house, floor, type and
residents, 50 a page. A premise's **card** shows its fields, how it was made (from a rule, by hand,
from the apartment range) and the people registered in it, with links to their cards.

![The list of premises](/screenshots/en/admin-premises-light.webp){.shot .light-only}
![The list of premises](/screenshots/en/admin-premises-dark.webp){.shot .dark-only}

## Who sees what

| Who | Sees |
|---|---|
| Admins | Everything: grids with colours, lists, cards, who lives where. |
| Residents | Their own premises in the cabinet's **My home**: house, number, floor, type. |
| The site, AI-built pages, AI agents | The `premises.stats` data item: how many premises of each type per house and in total. No numbers, no occupancy. |

`premises.stats` is kept by the system and is public by default; on **Community → Data** you can
change only its visibility.

## Registration

The registration form has one field for the apartment: the person types the number and picks it
with its house ("Section 3 · apt 512"). When two houses have the same number, both are shown. Only
apartments, non-residential premises, parking places and storage rooms are offered, not technical
rooms. The search shows at most 20 matches, never who lives there.

An admin adds or changes someone's premises on their user card (**Premises** tab) the same way, and
may pick any type.

## After upgrading from apartment ranges

Before the housing stock, a house was a range of apartment numbers. The upgrade turns every number
of every range into an apartment **without a floor** (and keeps every number someone lives in or
voted for, even outside the range). Residents, votes and bot buttons keep working as before.


At leisure, open each house, add its rules and apply them: matching numbers get their floors, and
leftover numbers nobody uses are removed (a section stored as 470–1000 to fit apartment 1000 loses
the empty numbers in between). See [Upgrading](../upgrading.md#housing-stock).
