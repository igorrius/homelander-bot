# ADR-0004: Rights come from roles; residency alone makes a resident

- **Status:** Proposed
- **Date:** 2026-12-13
- **Deciders:** Igor Artasevych
- **Spec:** [Roles and access](https://github.com/igorrius/homelander-bot/blob/main/docs/superpowers/specs/2026-12-13-roles-and-access-design.md)

## Context

A person's rights come from three flags on `users`: `is_resident`, `is_admin` and `is_operator` (#369). The admin
panel has two settings: admin, or operator through an allowlist of routes (`internal/httpapi/roles.go`). The system
has no notion of staff who serve residents: a manager or an engineer needs part of the panel, not all of it.
`is_resident` also disagrees with the data it should describe. Voting needs both the flag and a residency with an
allowed status, so the two can say different things about the same person.

## Options

1. **Roles as sets of permissions from a core catalog, composed by the community's administrators; residency
   alone makes a resident.** One system role, Administrator, holds every permission.
2. **Roles for everyone, including a "Resident" role.** Simple to explain, but a residency status belongs to one
   premise (owner of flat 5, tenant of flat 12) and a role to the whole person. The role would duplicate residencies
   and could disagree with them.
3. **More fixed roles in code** (admin, operator, manager, …). Job titles differ between communities and countries.
   Every new need would be a release.
4. **Labels that grant rights.** Labels route messages and are handed out freely. Rights would leak through a
   mechanism nobody treats as a security boundary.

## Decision

**Option 1.** Rights have two sources. A person is a **resident** when they are active and have at least one
residency. This is computed and never stored, so `is_resident` is removed. A person is **staff** when they hold at
least one **role**. A role is a set of permissions from a catalog the core owns, which modules extend with their own
permissions. `is_admin` becomes the system role Administrator. `is_operator` and the route allowlist are removed.
Every admin route and every staff action names the permission it needs, and access is denied by default. A label
can follow a role (role → label), never the reverse.

## Consequences

- One source of truth for "who is a resident" (residencies) and for "who may do what" (role permissions). Menus in
  the panel, cabinet and bot are built from the same permission set as the checks.
- No escalation by construction: nobody gives or composes more than they hold. Administrator is given only by an
  Administrator. The first administrator keeps today's protection: it can't lose the role or be disabled.
- A one-time migration: admins become Administrator holders. Inconsistent resident flags are logged and resolved in
  favour of the residencies. The three columns are dropped.
- New admin routes can't ship without a permission (the route table test fails).
- Not covered: rights limited to one house or section, temporary users (#412) and agents for people who are not
  administrators. Each would build on this model when needed.

## Amendment (2026-12-14): the automatic Residents role

The owner added one more system role, **Residents** (key `resident`, migration `0074_resident_role.sql`), so that an
administrator can let every resident use a module's function (open the barrier) without giving everyone a role by
hand. It keeps the decision above intact:

- Membership is computed from residencies, never stored. It is not among a person's roles, so it never makes anyone
  staff, never opens the panel and never counts for the no-escalation rules (`User.ResidentPerms`, apart from
  `User.Perms`). Nobody gives or takes it.
- It holds only installed modules' ordinary permissions: no core permission and no risky one, so residency still
  gives no panel rights. A module update that drops a permission, or makes it risky, takes it from the role.
- Its name and description are fixed and it can't be deleted; only its permissions change, under the usual rules
  (an agent's widening is always a proposal: anyone may become a resident at any moment).
