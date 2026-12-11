# Housing stock

The housing stock is every premise of the community: apartments, non-residential premises (shops,
offices), technical rooms, parking places and storage rooms. Each premise has its house, floor,
number and type, and an entrance when its house has them. People register in a premise, polls count
votes by premise, and the site shows counts of premises.

Find it in the admin panel under **Housing → Housing stock**. It has four tabs: **Floors** (one
floor grid per house), **List**, **Areas** (statistics) and **Import** (areas and premises from a
spreadsheet).

## Houses

A house is one building or one section of a big building: whatever residents pick when they
register. Each house has a **Building** kind:

| Kind | Meaning |
|---|---|
| **Residential house or section** | Has flats. Its premises are offered at registration. |
| **Non-residential building** | A separate parking building, a boiler house. It has premises and a place on the home page's map; its parking places and storage rooms can still be found at registration. |

A big complex whose sections are separate buildings is entered as one house per section, as
before. A block with several entrances is one house with [entrances](#entrances) inside.

A house has no floor count to set: it is counted from its premises. The home page draws a house as
high as its highest premise, and a resident's **My home** shows how many floors their own entrance
or section has (the highest floor of its premises), so sections of different heights in one house
each show their own.

Premises of the **whole community** that belong to no house (a boiler room or a parking lot shared
by the whole quarter) are under **Common**.

## Entrances {#entrances}

Entrances are an optional part of a house. A house without entrances works exactly as before, so
houses that are sections of a complex need none.

Each entrance has a **number** (1, 2, 3…) and an optional **name**. Without a name it is shown as
"Entrance 2"; with one, as the name, for example "Section A". Entrances are usually created by
[Apply](#apply) from the rules, or by an [import](#import).

Click an entrance's header in the [floor grid](#the-floor-grid) to rename it or remove it. A new
name shows everywhere at once: grid, lists, polls, the cabinet. An entrance that has premises
cannot be removed.

## Rules

A house's premises are made from floor **rules**. A rule says: floors *from* … *to* (floors below
ground are negative; floor 0 is a ground floor, see below), so many premises **per floor**, of a **type**, numbered
with a **prefix** from the **first number**. Numbers run floor by floor upwards and continue from
floor to floor: with 6 per floor from 470, the 3rd floor gets 470–475 and the 4th 476–481.

A typical section:

| Floors | Per floor | Type | Prefix | First number | Makes |
|---|---|---|---|---|---|
| −2 … −1 | 8 | Parking place | П- | 1 | П-1 … П-16 |
| 1 … 2 | 4 | Non-residential | Н- | 1 | Н-1 … Н-8 |
| 3 … 25 | 6 | Apartment | | 470 | 470 … 607 |

Below the rules a summary shows what they make ("Will be: Apartments: 138 · Non-residential: 8 ·
Parking places: 16"). Changing rules changes nothing until you apply them. A rule or exception that
cannot work (an exception outside its rule's floors or entrances, floors backwards) is marked red on
its own row, and the summary waits until it is fixed.

Once a house has rules, they are shown folded, one line each, so the floor grid stays in view;
**Edit rules** opens them and **Collapse** folds them again.

**Floor 0, the ground floor.** A house on a slope often has a floor below the first in some
entrances, with flats in it. Use floor 0 for it: the grid calls it **Ground floor** and shows that
row only when something is on it. Parking and cellars stay at −1, −2…

![Rules and the floor grid of a section](/screenshots/en/admin-stock-light.webp){.shot .light-only}
![Rules and the floor grid of a section](/screenshots/en/admin-stock-dark.webp){.shot .dark-only}

### Rules with entrances {#rules-with-entrances}

In a house with entrances, fill in **Entrances from** … **to** in the rule. Left empty, the rule has
no entrances. Numbers then run entrance by entrance: entrance 1 from the bottom floor to the top,
then entrance 2, and so on, continuing from one entrance to the next.

Real houses are rarely even: the ground floor of one entrance has a single flat, another has a pram
room instead of a flat. For that, add an **Exception** under the rule (**+ Exception**): entrance ·
floor · premises. That floor of that entrance gets that many premises instead of "per floor"; 0 means
none. All later numbers shift, exactly as they do in the house. A rule without entrances takes
exceptions too, then just floor · premises.

Under the summary, **Numbers by entrance** shows the range each entrance gets ("Entrance 2:
11–19"). Compare it with the numbers on the doors before you apply.

An example: 7 Example Street is a five-storey block with 4 entrances and 2 flats per floor, but
entrance 2 has a single flat on the first floor. One rule and one exception describe it:

| Floors | Per floor | Type | Entrances | First number |
|---|---|---|---|---|
| 1 … 5 | 2 | Apartment | 1 … 4 | 1 |

with one exception under it: entrance **2** · floor **1** · **1** premise.

Numbers by entrance: entrance 1: 1–10, entrance 2: 11–19, entrance 3: 20–29, entrance 4: 30–39.

If entrance 5 of the same street stands lower and has a ground floor with three flats below its
first floor, give it its own rule with floors **0** … **5** and an exception: entrance **5** · floor
**0** · **3** premises. Its numbers then start on the ground floor and run on upwards.

![A house with four entrances: one rule, one exception, and the numbers of each entrance](/screenshots/en/admin-stock-entrances-light.webp){.shot .light-only}
![A house with four entrances: one rule, one exception, and the numbers of each entrance](/screenshots/en/admin-stock-entrances-dark.webp){.shot .dark-only}
![The entrances scroll sideways on a phone](/screenshots/en/admin-stock-entrances-phone-light.webp){.shot .phone .light-only}
![The entrances scroll sideways on a phone](/screenshots/en/admin-stock-entrances-phone-dark.webp){.shot .phone .dark-only}

## Apply

**Preview changes** compares what the rules make with the house's premises, by number:

| List | What happens |
|---|---|
| **Create** | Numbers the rules make that the house does not have yet. |
| **Update** | Numbers both have, where the floor or type differ. A premise left from the apartment range (no floor yet) gets its floor here. |
| **Remove** | Premises made by rules or left from the range that the rules no longer make. |
| **Keep as is** | Premises edited by hand (never touched), and premises with residents or votes (never removed). |

When the rules mention entrances the house does not have yet, the preview also says which will be
created ("New entrances: 1, 2, 3, 4").

Check the lists and press **Apply**. Everything happens at once, with one entry in the audit log.
Apply creates the missing entrances and gives premises made by a rule, or left from the apartment
range, their entrance and floor. It never removes an entrance.

## The floor grid

Floors are rows, the highest at the top; premises without a floor are in a row of their own at the
bottom. Each row ends with **+**.

In a house with entrances, the entrances stand side by side as groups of columns, each with its
header on top (click it to rename the entrance), and the floor numbers are on the left once.
Premises with a floor but no entrance form a group of their own, **No entrance**, at the end; those
without a floor stay in the bottom row. Many entrances scroll sideways inside the house's card.
**+** in an entrance's group adds a premise in that entrance.

In a tall house the grid scrolls with the page: the entrance switcher and the entrances' headers
stick to the top of the screen on any floor, and the floor numbers on the left stay in place when the
grid scrolls sideways. The sideways scrollbar is right under the headers.

With two or more groups, an **entrance switcher** sits above the grid: **All** or one entrance (each
with how many premises it has), and the **‹ ›** arrows go to the next one. One entrance takes the
whole width and ends at its own top floor. Switching keeps the same floor in view: looking at floor 3
of one entrance, you see floor 3 of the other. The chosen entrance is kept in the page address
(`?section=2`), so a reload, Back and links lead to it.

- **Click a premise** to edit it in a small window next to it: number, type, floor, entrance (in a
  house with entrances), total area, notes, **Save**, **Delete**, and **Card**. The number is
  checked as you type: two premises of one house cannot share a number.
- **Click +** to add a premise on that floor. The next free number is proposed; closing the window
  without saving creates nothing. Esc or a click outside closes it.
- On a phone the window opens from the bottom of the screen.
- **Colour** by **Type** or by **Registration** (has residents / empty). Colours are for admins only;
  residents and the site never see who lives where or which premises are empty.
- With the [Property](property.md) module on, **Colour** also has **Ownership**: green **Verified**,
  yellow **To check**, grey **No verified owners**.
- A small red corner marks a premise **edited by hand**. It shows only when the house has rules:
  without rules (say, everything came from an [import](#import)) it means nothing.

Editing the number, type, floor or entrance of a premise made by a rule makes it hand-made: from then
on Apply leaves it alone. Deleting a premise made by a rule is remembered, so the next Apply does not create
it again. A premise with residents or votes cannot be deleted.

Other one-offs are made right on the grid: an apartment added later on a technical floor (click **+** on
that floor and type its number), a shop among the flats of the first floor (click the flat, change
its type), a storage room that was never built (delete it).

![Editing a premise in its popover](/screenshots/en/admin-stock-popover-light.webp){.shot .light-only}
![Editing a premise in its popover](/screenshots/en/admin-stock-popover-dark.webp){.shot .dark-only}
![The editor on a phone opens from the bottom](/screenshots/en/admin-stock-phone-light.webp){.shot .phone .light-only}
![The editor on a phone opens from the bottom](/screenshots/en/admin-stock-phone-dark.webp){.shot .phone .dark-only}

## List and card

**List** shows every premise with its areas and rooms, a search by number and filters by house,
floor, type, residents and area (filled in or missing), 20 a page. On a phone the filters fold under
a **Filters** button. Once any house has entrances, the list gets an **Entrance** column, and an
**Entrance** filter when the chosen house has entrances. A premise's **card** shows its fields (with
the entrance, the total and living area and the rooms), how it was made (from a rule, by hand, from
the apartment range) and the people registered in it, with links to their cards. The entrance can
be changed on the card too.

With the [Property](property.md) module on, the list has an **Ownership** filter (verified, to
check, no verified owners), and the card has a **Property** section: the owners with their shares,
the powers of attorney and the documents, with the buttons **+ Owner**, **+ Power of attorney** and
**Upload**. See [Property](property.md#adding-records).

The house page of a house with entrances counts its apartments by entrance, with how many have
residents.

![The list of premises](/screenshots/en/admin-premises-light.webp){.shot .light-only}
![The list of premises](/screenshots/en/admin-premises-dark.webp){.shot .dark-only}

## Areas {#areas}

Each premise can have a **total area**, a **living area** and a number of **rooms**. Areas are in
square metres with up to two decimals: 45.5 or 45.55 (in Ukrainian with a decimal comma, 45,5). The
living area cannot be larger than the total. Leave a field empty when it is not known.

- On the grid, the premise's window has the total area.
- On the card, all three; the list shows them as columns.
- The house page has an **Area** card: total and living area, the average apartment, and how many
  premises have an area.
- **Areas** (next to **Floors** and **List**) is the same per house and for the whole community.
  The average apartment counts only apartments whose area is known.

Changing an area does not make a rule-made premise hand-made: only its number, type, floor or entrance do.

![Areas per house](/screenshots/en/admin-areas-light.webp){.shot .light-only}
![Areas per house](/screenshots/en/admin-areas-dark.webp){.shot .dark-only}
![A premise card on a phone](/screenshots/en/admin-premise-phone-light.webp){.shot .phone .light-only}
![A premise card on a phone](/screenshots/en/admin-premise-phone-dark.webp){.shot .phone .dark-only}

## Reports {#reports}

**Reports** (next to **Areas**) draws [who is in Homelander](/guide/reports#coverage) and, while
Property is on, the [register of ownership](/guide/reports#register): a PDF, a PNG card for a chat and
a CSV, at the open level (counts, fit for chats) or the closed one (the grid and the per-premises
table).

## Import from a spreadsheet {#import}

Typing hundreds of areas by hand is slow. **Import** fills them in from a CSV file, which Excel,
LibreOffice and Google Sheets all save.

1. **Download CSV**: the stock as a file to fill in, for all houses or one. Every premise is a line,
   so the file already has the right houses and numbers.
2. Fill in the areas, rooms and notes; add lines for premises that are missing.
3. Choose the file under **Filled-in file**. Nothing is saved yet: you see what every line would do.
4. Check the lines and press **Apply**.

The columns (their order does not matter, extra columns are ignored):

| Column | What goes in it |
|---|---|
| `house` | The house's name as in **Houses**. Empty for a premise of the whole community. |
| `entrance` | The entrance's number or name: `3`, `Section A`, `entrance 3`. Case and the kind of apostrophe do not matter. A premise of the whole community cannot have one. |
| `number` | The premise's number. **Required.** |
| `floor` | A whole number: negative below ground, 0 for a ground floor. |
| `type` | `apartment`, `nonresidential`, `technical`, `parking` or `storage` (Ukrainian names work too). Needed for a new premise. |
| `area_total`, `area_living` | Square metres: 45.5 or 45,5. |
| `rooms` | A whole number. |
| `notes` | Any text. |

Lines match existing premises by house and number; a line with no match creates a new premise (made
by hand). An entrance number the house does not have yet is created on Apply, and the preview lists
it ("Entrances to create: House 4 · entrance 5"); an entrance name the house does not have is an
error. **Download CSV** writes the entrance's number, in a column right after `house`.

**Lines with errors are skipped and the rest is imported, and an empty cell never changes
anything, so an import cannot clear a value (clear it on the premise's card).** Commas or semicolons, a decimal point or comma, UTF-8 or the Windows Cyrillic encoding are
all read; Ukrainian column names (`будинок`, `номер`, `загальна площа`…) too. A file has at most
5000 lines.

The preview counts the lines by result and lists them 10 a page, with a filter:

| Result | Meaning |
|---|---|
| **Create** | A new premise. |
| **Update** | A premise that changes; the line says what changes ("total area: — → 45.5 m²"). |
| **Unchanged** | The file says what is already stored. |
| **Errors** | The line is skipped, and says why: no house with that name, an unknown entrance name, an entrance for a premise of the whole community, the same number twice in the file, no type for a new premise, a living area larger than the total, a value that is not a number. |

**Apply** saves the created and updated lines at once, with one entry in the audit log ("Premises
imported from a file", with the counts). The skipped lines stay on the page with their reasons;
**Download the lines with errors** saves just those lines (with the header, as they were in your
file) to fix and upload again. Changing the floor, type or entrance of a premise
made by a rule makes it hand-made, as editing it does.

Sample files: [English](/samples/premises-sample-en.csv) (commas, decimal point) and
[Ukrainian](/samples/premises-sample-uk.csv) (semicolons, decimal comma, as Excel saves it in
Ukrainian).

![The import preview](/screenshots/en/admin-stock-import-light.webp){.shot .light-only}
![The import preview](/screenshots/en/admin-stock-import-dark.webp){.shot .dark-only}

## With an AI agent {#with-an-ai-agent}

An [AI agent](../mcp.md) can set up the stock for you: give it photos of the door plates and floor
plans, a developer's table or a spreadsheet, and it writes the houses, entrances and rules, checks
"numbers by entrance" against what the photos show, and fills in the areas with an import. Tick
**Set up houses, entrances and premises** when you connect it (agents do not get it unless you do).

The agent works as you do here, recorded in the audit log as you via MCP. An Apply that only creates
and updates premises happens at once; an Apply that **removes** premises, and deleting a premise or an
entrance, wait as [proposals](../mcp.md#proposals) for an admin to apply them under **Agents'
proposals**, where you see the same Create / Update / Remove lists and the numbers by entrance.

## Who sees what

| Who | Sees |
|---|---|
| Admins | Everything: grids with colours, lists, cards, who lives where, and with the [Property](property.md) module the owners and their documents. |
| Residents | Their own premises in the cabinet's **My home**: house, entrance, number, floor, type, areas, rooms. |
| The site, AI-built pages | The `premises.stats` data item: how many premises of each type per house and in total, and their total area in m². No numbers, no occupancy. |
| AI agents | `premises.stats`, and through the stock tools the houses, entrances, rules and premises with their numbers, floors, areas and rooms, so they can [set the stock up](#with-an-ai-agent). Never who lives where, who owns what or who voted. |

`premises.stats` is kept by the system and is public by default; on **Modules and integrations → Data** you can
change only its visibility.

## Registration

The registration form has one field for the apartment: the person types the number and picks it
with its house ("Section 3 · apt 512"). When two houses have the same number, both are shown. Only
apartments, non-residential premises, parking places and storage rooms are offered, not technical
rooms. The search shows at most 20 matches, never who lives there.

In a house with entrances, the premise reads "House 2 · entrance 2 · apt 17" here and everywhere
else it is shown with its house: the residency picker, the users list, the cabinet.

An admin adds or changes someone's premises on their user card (**Premises** section) the same way, and
may pick any type.

## After upgrading from apartment ranges

Before the housing stock, a house was a range of apartment numbers. The upgrade turns every number
of every range into an apartment **without a floor** (and keeps every number someone lives in or
voted for, even outside the range). Residents, votes and bot buttons keep working as before.


At leisure, open each house, add its rules and apply them: matching numbers get their floors, and
leftover numbers nobody uses are removed (a section stored as 470–1000 to fit apartment 1000 loses
the empty numbers in between). See [Upgrading](../upgrading.md#housing-stock).

A house with entrances gets its entrances and floors the same way, in one Apply: in the example
[above](#rules-with-entrances), the one rule and its exception sort all 39 flats into entrances
and floors. Numbers the rules do not make are listed under **Remove**, or under **Keep as is** when
someone lives there.
