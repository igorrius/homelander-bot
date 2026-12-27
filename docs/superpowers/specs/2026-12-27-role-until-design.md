# Roles until a time (temporary access, stage 1)

**Why.** Issue #412: access that ends by itself. The owner approved the plan on 2026-12-27 and asked for a general core
mechanism, tied to no device or community. Stage 1 is a role with an end; stage 2 will add guest passes, which residents
may issue and which do not make their holder staff.

**Decisions.**
- Any role but Administrator may have an end (`user_roles.expires_at`): a community must not lose its administrators by a date.
- The end is exact. Every reader uses the view `active_user_roles`, so a role past its end is held by nobody, whether or
  not the sweep has run. The sweep (every minute) removes the row, writes the audit entry, ends the sessions, syncs
  labels and menus and tells the person. Administrators get no message.
- One operation gives a role and changes its end: `RoleService.Assign(user, role, until)`. For a role already held it
  changes only the end. The rules for who may do it are those of giving the role.
- An invitation carries one end for all its roles (`access_until`) and can't be accepted after it. A role the person
  already holds lasts until the later of the two ends. Premises have no end.
- Agents propose an end with `role_assign`; a person applies it.
- Someone left with no role and no premise is marked (`users.access_ended_at`): they may apply as a resident on the same
  account, and their data is erased after 30 days unless they gained a role or a premise or are a registered owner.

**Approaches.** (A) an end on the holding of an ordinary role: chosen, every existing rule applies. (B) a separate kind of
temporary role: two ways to say the same thing. (C) only a scheduled removal, with no check on reading: access would
outlive its end whenever the job is late.
