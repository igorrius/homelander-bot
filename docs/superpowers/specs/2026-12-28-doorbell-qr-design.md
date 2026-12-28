# Doorbell by a QR code

**Why.** Car QR codes (1.64) let someone from outside reach a resident through the bot. The owner wants the same at a
door: a sign at an entrance that works like an intercom, and a sticker a resident puts on their own door instead of the
number. Approved on 2026-12-28, in one pull request, custom sign designs included.

**Decisions.**
- A built-in module, `doorbell`, off by default. What a code belongs to is a general record, a *QR point*: an entrance, a
  house, the whole community or one flat. Module actions and passes by phone hang on points too
  (see below).
- Entrances, houses and flats come from the housing stock; a point keeps no copy of them.
- One public address for every code, `/c/<code>`; the bot tells cars from doors by the start prefix (`car_`, `door_`).
- A visitor shares their phone first, once; a resident does not. Then: the flat's number (a flat's sticker knows it) and who
  they are. A flat nobody of which is in the system sounds the same as one where nobody answered.
- Who is rung is decided per person and flat: a tenant who receives rings silences the owner by default; when they leave or
  switch off, the owner is rung again. A person's own switch always wins. The cabinet says why rings come or don't.
- The first "I'm coming" or "send my number" closes the ring for the others. Spam bars that visitor from that resident for
  good, as a keyed hash.
- Admins see counts only. Neither the panel, the action log nor MCP says who visited whom.
- People from outside are one register, shared with the cars (`vehicle_outsiders`; the table keeps its name so that the
  previous version still runs on the database). Rings are kept 30 days.
- Signs are SVG templates, millimetres in the viewBox, filled in the browser: placeholders for words, `data-fit` for the
  number, `data-qr` for the code. The four shipped designs are such templates too, so a community's own design is
  equal to them. PDF and PNG are made from the same picture in the browser.
- A community's own templates are made through MCP or uploaded in the panel by whoever has `signs.manage`; they may be
  tied to one house. The server checks every template: no scripts, no outside links, a dark enough code of a size that scans.

**Approaches.** Signs: (A) SVG templates drawn by the browser: chosen, any design a model can draw works and one format
serves shipped and own designs. (B) layouts in Go, as for cars: a vector PDF, but own designs would need a second
mechanism. (C) SVG drawn on the server: the library at hand lacks gradients and masks. Points: (A) a general record:
chosen. (B) a `qr_code` column on entrances and premises: nowhere to hang the gate or later actions.

**What a code opens** (same day, before the release: the owner asked for module actions at a code).
- A point says whether it rings and lists module actions (`rings`, `actions`). It binds them; it gives no rights. A
  resident acts by their role's permission, a guest by a pass, checked on every press.
- A guest whose phone the pass names needs no link: scan, share the phone, and the pass is accepted.
- An action marked "lets a visitor in" is a button on a ring. It runs with the rights of the resident who presses, and only
  a module's `ok` closes the ring.
- A flat's own code offers its actions only to its residents and to guests with a pass from one of them.
- The action's event carries `point`, so one module serves many doors. No lock is built in: a module knows its controller.
- Rejected: rights attached to the code itself (a photo would open), and a second list of expected phones beside passes.

**Not here.** A panel with a screen, a ready module for a particular controller. MCP stays for Administrators, so a designer
who is not one uploads the SVG in the panel.
