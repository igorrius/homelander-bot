# Overview: "Community life" cards

**Why.** The owner wants the Overview to show at a glance how the community is doing. Approved on 2026-12-22: large
cards with charts, one fixed order for everyone, empty cards hidden.

**Cards.** Each answers "what should an admin do next", not just "how much".

| Card | Numbers | Source |
|---|---|---|
| Registration | premises with residents by day, added this week, entrances with the smallest share | residencies (first counted resident of a premise) |
| Chats | messages by day and topic, writers, writers who are not registered | new `chat_activity`; `chat_members_seen` of Penalties |
| Vehicles | cars by day, owners, how calls ended | vehicles, vehicle_calls |
| Requests | open, unassigned, filed per week, median time to close | requests |

**Approaches.** (A) large cards with charts: chosen. (B) four compact tiles: shorter, but no "where" and "who".
(C) A plus dragging and hiding cards per person: more to build, awkward on a phone, can be added later.

**Decisions.**
- `chat_activity` holds a number per day, chat and topic: no texts, message ids or people. It fills whether or not
  Penalties is on; the two people counts need Penalties, which owns the list of who writes.
- Growth is drawn from what is registered today, so the line ends at the number shown above it.
- One endpoint, `GET /admin/community/life`; each card needs the permission of the page it links to. The list of
  unregistered writers needs `people.view`, usernames `people.contacts`.
- The same numbers go to agents as `community_life`.
- There are no request deadlines yet, so the card says how many nobody took instead of how many are overdue.

**Cards of installed modules.** A module page may list the surface `overview`: it is drawn as a card there for staff who
hold the page's permission, like a section on a record's card but without a record. It is a surface of its own rather
than the cabinet's `card`, so a resident's card never appears on the Overview by itself, and an update that adds it
shows in the diff an admin approves.
