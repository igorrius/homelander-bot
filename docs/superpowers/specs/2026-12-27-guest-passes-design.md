# Guest passes (temporary access, stage 2)

**Why.** Issue #412: a resident lets someone in for a while without an administrator. The owner approved the plan on
2026-12-27 and asked for a general core mechanism, tied to no device or community. Stage 1 was roles until a time.

**Decisions.**
- An administrator defines pass types: name, the modules' ordinary (never risky) permissions it gives, who may issue it,
  how many live passes one person may have (3) and how long one lasts (24 hours). No type exists by default, so nothing
  changes for a community that does not need passes.
- Holders of `people.manage` may issue every type; a type adds all residents, residency statuses or roles. The limit on
  live passes is for the others; the limit on length is for everyone.
- Nobody passes on what they may not do themselves: a type is offered to someone who holds all it gives, and on every use
  a permission counts only while the issuer still holds it and may still issue the type.
- A pass is not a role. A guest's rights are added by the module runtime for the bot's actions only
  (`User.GuestPerms`), so no other check in the core can see them: a guest is not staff, not a resident, and cannot sign
  in to the site.
- A one-time link (`/start pass_<code>`, stored hashed) is accepted from the account's own shared phone; an account the
  bot knows accepts at once. If the issuer typed a phone, only it works. One link is for one person.
- Start (up to 30 days ahead) and length are chosen when issuing; the end may move while the pass lives, never beyond the
  type's length counted from the start.
- The issuer hears once, on acceptance; the guest hears when it ends; administrators hear nothing and have a list.
- 30 days after the end the typed phone and note are erased, and so is a guest who has nothing else (stage 1's rule).
- Agents manage types (widening is a proposal) and see how many passes live; never people, never issuing.
- Limits on the number of uses belong to the module, not here.

**Approaches.** (A) rights resolved at the module runtime from live passes: chosen, the end is exact and nothing else in
the core can confuse a guest with staff. (B) a role of a special kind: every check of "holds any role" would need an
exception. (C) a signed link without an account: no verified phone, so nobody could say who used it.
