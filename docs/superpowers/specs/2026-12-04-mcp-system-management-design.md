# Managing the system through MCP: permissions, proposals, housing stock

- **Date:** 2026-12-04
- **Status:** Approved by the owner on 2026-12-04 (approach A, mixed)
- **Issues:** #150 (per-agent permissions), #149 (admin approval for risky changes), #174 (housing stock
  through MCP); epic #156. #175 (other settings) follows the same pattern and gets its own short design.
- **Builds on:** MCP server (OAuth, admin-only, audit "via MCP"), housing stock with entrances, rules
  and import (#110), data space visibility, reports through MCP (#166).

## 1. Intent

The owner (2026-12-04): an admin's AI agent should be able to **manage the system** through MCP, and
first of all **set up the housing stock**. An admin drops photos of floor plans and door numbers, a
spreadsheet, notes, "a heap of data", on a model, and the model sets up houses, entrances and floor
rules precisely. Talking to a model is easier than filling in forms.

Today the agent can only write the data space and draft pages. Giving it the system is safe only if:

1. the admin decides **what** a given agent may do (#150), and
2. what cannot be undone is **seen by a person first** (#149).

Both are general mechanisms; the housing stock (#174) is their first big user, the rest of the
settings (#175) the second.

## 2. Goals, non-goals, anti-goals

**Goals**

1. Per-agent permissions chosen on the consent screen and visible on the user card.
2. One proposals mechanism: an agent's risky change waits in the admin panel with a clear diff;
   any admin applies or rejects it, with an optional comment the agent can read.
3. The agent can set up the whole housing stock: houses, entrances, rules with exceptions, single
   premises, areas, CSV import, with a preview before anything changes.
4. A guide that teaches a model the rule model well enough to go from photos and tables to correct
   rules, and to check its own result against door numbers.

**Non-goals**

- Agents never publish site pages or simple pages (unchanged).
- No people through these tools: no residents, owners, phones, names, occupancy.
- No property records (owners, shares, documents) through MCP.
- No new agents beyond admins: MCP stays admin-only.

**Anti-goals** (a failure even if it works)

- A model removes premises people live in, or makes private data public, without a person seeing it.
- An admin cannot tell what an agent did or is allowed to do.
- A mechanism that only works for the stock and has to be redone for settings and modules.

## 3. Approaches

| | How risky changes are handled | Trade-off |
|---|---|---|
| **A. Mixed (recommended)** | Safe, reversible changes apply at once (audited); deletes, an Apply that removes premises, and widening visibility become proposals. | The model finishes most setup in one go; only the irreversible waits for a click. Needs the proposals mechanism. |
| B. Everything through proposals | Every change is a proposal. | Safest, but an admin clicks Apply for every house, rule and area: the opposite of "easier than forms". |
| C. Everything direct | Permissions and audit only. | Fastest, but one wrong call removes premises or publishes private data with no human in the loop. |

**Chosen: A** (owner, 2026-12-04). B would be A with the "direct" list emptied.

## 4. Permissions (#150)

### 4.1 Scopes

| Scope | Tools |
|---|---|
| `read` | every read tool: `data_catalog`, `data_get`, `page_*` reads, `simple_page_*` reads, `report_*`, `stock_*` reads, `proposal_*`, guides |
| `data` | data space writes and `asset_upload` |
| `pages` | site and simple page drafts |
| `stock` | housing stock writes (§6) |
| `settings` | reserved for #175 |

`read` is always granted (an agent that can read nothing is useless; the consent screen says so).

### 4.2 Flow

- The agent may send OAuth `scope` (space-separated). No `scope` = the **default set**
  `read data pages`, which is what agents can do today, so existing clients keep working.
- The consent screen lists the requested scopes as checkboxes, all ticked, with one line each in
  plain words ("Set up houses, entrances and premises"). The admin can untick any but `read`. The
  granted set is stored on the grant (`mcp_grants.scopes`) and returned in the token answer
  (`scope`, RFC 6749 §5.1).
- **Existing grants** migrate to `read data pages` (their current powers). `stock` is never granted
  without a new consent.
- The user card's **Connected agents** shows each agent's scopes; the admin can **narrow** them there
  (audited `mcp.scopes_changed`); widening needs a new consent.
- Metadata: `scopes_supported` in both `.well-known` documents.

### 4.3 Enforcement

- Each tool declares its scope. `tools/list` shows only the tools the grant may use: the handler
  builds one `mcp.Server` per distinct scope set (cached; at most 2^4 sets) and picks it per request
  from the token.
- A call to a tool outside the scope (an old tool list, a hand-made call) is a tool error
  `insufficient_scope: this agent may not <…>; an admin can allow it by connecting the agent again`.

## 5. Proposals (#149)

### 5.1 Model

`mcp_proposals`: id, kind, target (e.g. `data:house.address`, `house:3`, `premise:41`), payload (JSON:
what to do), preview (JSON: what it would do when proposed), summary (one line written by the server,
not the model), note (the agent's reason, ≤ 500 chars), status (`pending`, `applied`, `rejected`,
`superseded`, `expired`, `failed`), grant id, user id (the admin behind the agent), created at,
decided at, decided by, comment (the deciding admin's), result (JSON, after apply).

- A new proposal on the same target and kind **supersedes** the pending one.
- Pending proposals **expire** after 14 days.
- Proposals are kept like audit (never deleted); the panel shows the last 90 days.

### 5.2 Kinds (first set)

| Kind | Made when the agent… | Apply does |
|---|---|---|
| `data.visibility` | widens an item's visibility (`admins`→`residents`/`public`, `residents`→`public`), through `data_set_visibility` or `data_set_value` | sets it |
| `data.delete` | calls `data_delete` | deletes the item and rows |
| `stock.apply` | applies rules whose plan removes premises (§6.3) | the house's Apply with the proposed rules |
| `stock.premise_delete` | deletes a premise | deletes it (still refused if in use) |
| `stock.entrance_delete` | deletes an entrance | deletes it (still refused if it has premises) |

Narrowing visibility, creating items with any visibility, and editing values and rows stay direct.

### 5.3 Applying

- **Any admin** can apply or reject (not only the one who connected the agent): the panel is shared
  and proposals should not wait for one person. The admin applying is the actor in the audit log;
  details name the proposal and the agent.
- Apply **re-checks against the current state**. If the result differs from the stored preview
  (someone changed the house meanwhile), the panel shows the current result and asks again; it
  never applies a stale plan blindly. A plan that has become impossible is `failed` with the reason.
- **Panel:** Admin → **Agents' proposals** (a list with kind, summary, agent, age; a badge with the
  pending count in the navigation and a card on Overview). The detail page shows the diff: for
  visibility, from → to with who will see it; for a delete, what is lost (rows, pages that read the
  key); for `stock.apply`, the same Create / Update / Remove / Keep lists as the stock's own preview.
- **Telegram:** the admin behind the agent gets one bot message per new proposal with a link to it
  (through the outbox; one message per batch within a minute).

### 5.4 Tools

`proposal_list` (own grant's proposals, newest first, filter by status) and `proposal_get` (one, with
status, comment and result). A change that becomes a proposal answers with
`{"proposal": {id, status: "pending", admin_url, summary}}` so the model tells the admin where to look.

## 6. Housing stock through MCP (#174)

### 6.1 Reading (`read`)

- `stock_overview`: houses (id, name, address, kind, floors, archived), their entrances, counts by type,
  areas, number of saved rules; the community's common premises count.
- `stock_house_get(house_id)`: the house, entrances, **saved rules** with exceptions, and premises:
  number, type, floor, entrance, areas, rooms, notes, origin (`rule`, `manual`, `range`).
- No residents, owners, "has residents" or votes.

> **Changes an earlier call.** The premises register design said MCP sees counts only, no premise
> numbers. Setting up the stock needs numbers; occupancy stays out.

### 6.2 Writing directly (`stock`)

- `stock_house_save`: create or update a house (name, address, kind, floors, coordinates).
- `stock_entrance_rename`.
- `stock_premise_save`: create or update one premise (number, type, floor, entrance, areas, rooms,
  notes). Same rules as the panel: editing number, type, floor or entrance of a rule-made premise makes
  it hand-made.
- `stock_import`: CSV text in the panel's format, `dry_run` true by default; applying creates and
  updates only (an import never removes or clears).

### 6.3 Rules

- `stock_rules_preview(house_id, rules)`: runs the stock's Apply as a dry run and returns the plan:
  create / update / remove numbers (compressed into ranges such as `470–607`), counts by type, numbers
  by entrance, new entrances, and `kept` numbers without a reason. Changes nothing.
- `stock_rules_apply(house_id, rules, note)`: the same plan; if it **removes nothing**, it applies at
  once (one audit entry, as the panel's Apply); if it removes premises, it becomes a `stock.apply`
  proposal and nothing changes.
- `stock_premise_delete`, `stock_entrance_delete` → proposals (§5.2).

### 6.4 The stock guide

`stock_guide` (also resource `homelander://guide/stock`), written for a model that never saw
Homelander:

- the model: house vs. section vs. entrance; floors (negative, 0 = ground floor); rules (floors from/to,
  per floor, type, prefix, first number, entrances from/to); exceptions; numbers running entrance by
  entrance and floor by floor;
- worked examples (generic: a five-storey block with four entrances and one irregular floor; a tower
  with parking, shops and flats; a ground floor on a slope);
- **from photos and tables**: read door numbers and floor plans, write down per entrance the first and
  last number and flats per floor, find irregular floors, build rules, then **compare "numbers by
  entrance" from the preview with what the photos show** before applying; ask the admin when the
  source is unclear instead of guessing;
- areas: prefer an import (CSV) over many single calls;
- what needs an admin (proposals) and how to tell them.

### 6.5 Audit and limits

Every change is audited as today: the admin via MCP with the agent's name. The import keeps its
5000-line limit; a rules call its 20 rules and 200 exceptions.

## 7. Docs

Each PR updates `docs/mcp.md` and `docs/uk/mcp.md`. #150 adds "Permissions" there and to the consent
section; #149 adds "Agents' proposals" to the MCP page and the admin guide; #174 adds "With an AI agent"
to the Housing stock guide (EN + UK).

## 8. Order of work

One PR each, merged by the owner before the next:

1. #152 conflict check for page drafts (PR #176).
2. #150 permissions (migration, consent screen, user card, per-scope tool lists).
3. #149 proposals (migration, service, tools, panel, Telegram message) with the `data.*` kinds.
4. #174 housing stock tools and guide, with the `stock.*` kinds.
5. #175 settings: own short design, same patterns.

## 9. Left to the builder

- Exact wording of scope lines and panel texts (EN + UK).
- Range compression format in previews.
- Whether the Overview card and the nav badge share one query.
