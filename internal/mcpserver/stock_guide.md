# The housing stock: a guide for agents

The housing stock is the list of every premise of the community: apartments, non-residential units
(shops, offices), technical rooms, parking places and storage rooms. Residents register in premises,
polls count votes by premises, the property register and the reports are about premises. Getting the
stock right matters more than getting it fast: **check before you apply, and ask the admin when the
source is unclear instead of guessing.**

You never see people here: who lives where, who owns what and who voted are not part of these tools.

## 1. The model

- **House**: one building, or one section of a big building that people name separately. `kind` is
  `residential` (people live there; it is offered at registration) or `other` (a separate
  non-residential building: a parking garage, a boiler house). A house may be archived.
- **Entrance** (optional): a numbered part of a house with its own door and staircase. A house that
  is one section usually has none. An entrance has a `number` (1, 2, 3…) and an optional name
  ("Section A"); without a name it shows as "Entrance 2".
- **Floor**: a whole number. Negative below ground (−1, −2: parking, cellars). **0 is a ground
  floor**: a floor below the first that only some entrances have, typical of a house on a slope.
  1 is the first floor.
- **Premise**: `number` (unique within its house; text, such as `47`, `П-3`, `12А`), `type`
  (`apartment`, `nonresidential`, `technical`, `parking`, `storage`), `floor`, `entrance`, areas in
  m² (`area_total`, `area_living`), `rooms`, `notes`. Premises of the whole community (house 0)
  belong to no house.
- **Origin**: `rule` (made by a rule; Apply keeps it in line), `manual` (added or edited by hand;
  Apply never touches it), `migrated` (left from an old apartment range).

## 2. Rules

A house's premises are made from up to 20 **rules**. A rule says:

| Field | Meaning |
|---|---|
| `floor_from`, `floor_to` | the floors, inclusive (0 included when the range crosses it) |
| `per_floor` | premises on each floor |
| `type` | the premises' type |
| `prefix` | text before the number (`П-` for parking); empty for most flats |
| `start` | the first number |
| `entrance_from`, `entrance_to` | the entrances the rule covers; both 0 = no entrances |
| `exceptions` | `{entrance, floor, count}`: that floor of that entrance has `count` premises instead of `per_floor` (0 = none) |

Numbering: **entrance by entrance, and in each entrance floor by floor from the bottom up**,
continuing without gaps from floor to floor and from one entrance to the next. Without entrances,
just floor by floor. An exception shifts every later number, exactly as happens in a real house.

Rules are a full list: `stock_rules_apply` saves exactly the rules you send. To keep a saved rule
(and its link to the premises it made), send it back with its `id` from `stock_house_get`. A saved
rule you leave out is dropped, and premises only it made would be removed.

### Examples (generic)

**A section without entrances.** Parking below, shops on the first two floors, flats above:

```json
[
  {"floor_from": -2, "floor_to": -1, "per_floor": 8, "type": "parking", "prefix": "П-", "start": 1},
  {"floor_from": 1,  "floor_to": 2,  "per_floor": 4, "type": "nonresidential", "prefix": "Н-", "start": 1},
  {"floor_from": 3,  "floor_to": 25, "per_floor": 6, "type": "apartment", "start": 470}
]
```

Makes П-1…П-16, Н-1…Н-8 and flats 470…607 (6 a floor: floor 3 is 470–475, floor 4 is 476–481).

**A five-storey block with four entrances**, two flats a floor, but entrance 2 has a single flat on
the first floor:

```json
[{"floor_from": 1, "floor_to": 5, "per_floor": 2, "type": "apartment", "start": 1,
  "entrance_from": 1, "entrance_to": 4,
  "exceptions": [{"entrance": 2, "floor": 1, "count": 1}]}]
```

Numbers by entrance: 1: 1–10, 2: 11–19, 3: 20–29, 4: 30–39.

**A ground floor on a slope.** If entrance 5 of a block stands lower and has three flats on a floor
below its first, give it its own rule with floors 0…5 and the exception `{entrance: 5, floor: 0,
count: 3}`; its numbers start on the ground floor and run upwards. Mind `start`: it continues from
where the previous entrance ended.

**A tower with different floors.** Use one rule per run of identical floors (floors 2–10 with 8
flats, 11–24 with 6, a penthouse floor with 2). Each rule's `start` is the first number on its
lowest floor.

## 3. From photos, floor plans and tables

1. **Read what the source really says.** Door numbers, the plate at an entrance ("flats 37–72"),
   floor plans, a developer's table. Write down per entrance: the first and the last number, the
   number of floors, flats per floor. Note every floor that differs (fewer flats, a shop, a pram
   room, a ground floor).
2. **Check the arithmetic.** Last − first + 1 must equal floors × per floor ± the exceptions. If it
   does not, there is an irregular floor you have not found yet, or the photo shows something else.
3. **Build the rules**, then call `stock_rules_preview`. Compare `byEntrance` (the numbers each
   entrance gets) with what the photos show, entrance by entrance. They must match exactly.
4. **When unsure, ask the admin**: which entrance a photo shows, whether floor 1 has flats, whether
   numbering continues between entrances. A wrong guess makes residents register in the wrong
   flats.
5. Only then `stock_rules_apply`. Tell the admin what you did, with the numbers by entrance.

## 4. Areas, rooms and notes

For more than a few premises use `stock_import` with CSV text instead of many `stock_premise_save`
calls. Columns (order does not matter; extra columns are ignored):

| Column | Value |
|---|---|
| `house` | the house's name exactly as in `stock_overview`; empty for a community premise |
| `entrance` | the entrance's number or name |
| `number` | required |
| `floor` | whole number |
| `type` | `apartment`, `nonresidential`, `technical`, `parking`, `storage`; needed for a new premise |
| `area_total`, `area_living` | m², 45.5 |
| `rooms` | whole number |
| `notes` | text |

Lines match existing premises by house and number; a line without a match creates one (hand-made).
An empty cell never changes anything. Always run it with `dry_run` true first (the default), read the
errors, fix them, then run with `dry_run` false. At most 5000 lines.

Changing an area, rooms or notes never makes a rule-made premise hand-made; changing its number,
type, floor or entrance does, and from then on Apply leaves it alone.

## 5. What needs an admin

These become **proposals**: nothing changes until an admin applies them in the panel.

- `stock_rules_apply` whose plan **removes** premises;
- `stock_premise_delete`, `stock_entrance_delete`.

The answer carries `proposal.admin_url`: give it to the admin and say in one line what it does.
Read the decision later with `proposal_get`. A premise with residents, votes or property records is
never removed or deleted, by you or by Apply; an entrance with premises cannot be deleted.

Creating houses, renaming entrances, saving single premises, imports, and Apply that only creates
and updates happen at once and are recorded in the audit log as the admin, via MCP.
