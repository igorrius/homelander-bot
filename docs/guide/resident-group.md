# From registration to the group

This page puts together the whole path a new resident takes into the community's Telegram group:
they register in the bot, an admin approves them, the bot lets them into the group, and the group
shows who they are with a member tag such as "2 / 45 / O" (entrance / premise / owner).

## The path

1. **The person opens the bot** and shares their phone. The registration form opens inside Telegram
   with the number already filled in ([People and registration](people.md)).
2. **They pick their premises** from the list (typing "45" offers "Entrance 2 · apt 45"), say who
   they are in each one (owner, tenant, …) and agree to the terms.
3. **The registrars hear about it.** The label chosen in **Community → Notifications** gets a short
   notice (never the phone number): its chats and topics, and the people who carry it, privately.
   The application is also in **Applications** and on **Overview**.
4. **An admin approves.** The bot tells the person they were approved.
5. **The bot lets them into the group.** A module sends the person a personal invite link (one
   person, 7 days) and approves their request to join, because they are an active resident. Someone
   who is in the group already gets no link.
   Telegram does not let a bot add a person to a group: a link or an approved request is as close
   to "add at once" as it gets.
6. **The group shows who they are.** When they join or write, the module gives them a member tag
   from their residency. A tag someone already has is never changed.

Steps 1–4 are built in. Steps 5 and 6 are one module, built with your AI agent from the recipe
below.

## Set up the bot and the group

1. In BotFather nothing is needed beyond [privacy mode off](../telegram-bot-setup.md#1-privacy-mode-off).
   Leave **Guard Mode** off ([why](../telegram-bot-setup.md#guard-mode)).
2. Add the bot to the group and accept it in **Chats**.
3. Make the bot an admin of the group with the rights **Invite users via link** and **Manage tags**
   (and **Delete messages** if a module cleans up join notices).
4. If only residents may join, turn on **Approve new members** in the group's invite settings:
   joining by the group's link then becomes a request, which the module approves for active
   residents and leaves to the group's admins for everyone else.
5. Create a label for the people who approve applications (say, "Registrars"), give it to them, and
   pick it in **Community → Notifications** for new applications.

## The module

**Ask your agent:**

```text
Build a Homelander module that lets our residents into
our group and tags them.
- When a person becomes an active resident, send them a
  personal invite link to the group I choose, once.
- When an active resident asks to join that group,
  approve the request. Decline nobody.
- When someone joins that group or writes there, give
  them a member tag from a template per residency
  status, such as "{{entrance}} / {{premise}} / O" for
  owners. Never change a tag someone already has.
Read module_guide first and show me the plan.
```

**The plan should say:**

- events: `bus:user.activated`, `bus:user.premises_changed`, `chat.join_request` and `group.message`;
- permissions: `members.admit` and `messages.tag`, nothing else;
- settings: `group` (`destination`), switches for each step, a template per residency status, and
  which premise gives the tag of a person with several (the first one added, or by status).

**The core of the module:**

```js
export function on_event(e) {
  const s = homelander.settings.get();
  const chat = s.group ? Number(s.group.split(":")[1]) : null; // "chat:<id>"
  if (chat === null) return; // not set up yet
  const tpl = {owner: s.tpl_owner, tenant: s.tpl_tenant, registered: s.tpl_registered};
  if (e.type === "bus:user.activated" && e.data.payload.resident) {
    const key = "invited." + e.data.payload.user;
    if (homelander.kv.get(key)) return; // an event can come twice
    if (homelander.chat.invite(chat, e.data.payload.user).sent) homelander.kv.set(key, true, 7 * 24 * 3600);
  } else if (e.type === "chat.join_request") {
    if (e.data.chat === chat && e.data.user !== null && e.data.active && e.data.resident) {
      homelander.chat.approve(chat, e.data.user);
    }
  } else if (e.type === "group.message" && e.data.chat === chat && !e.data.bot && e.data.kind !== "member_left") {
    homelander.msg.tag_members(chat, e.data.message, tpl, {update: true, pick: s.pick});
  } else if (e.type === "bus:user.premises_changed") {
    homelander.msg.tag_user(chat, e.data.payload.user, tpl, {update: true, pick: s.pick});
  }
}
```

**Check it in shadow mode.** A new module starts in shadow mode: it invites, approves and tags
nobody, and the shadow recipients are told whom it would have invited and who would get which tag.
Approve a test application, join the group from a test account, write a message, read what the
module would have done, then turn shadow mode off.

## Watch out

- A tag is at most 16 characters, without emoji. Admins of the group get no tag (Telegram shows
  their title instead).
- When an admin changes a person's premise, the module replaces the tag it set itself. A tag someone
  set by hand is never changed. A second premise does not change the tag unless the premise that
  gives it changed.
- People who are not registered, or whose registration is not approved yet, get no invite and no
  tag, and their join requests wait for the group's admins. Once an admin approves the registration,
  the module hears the request again and lets the person in itself (when the request is no older than
  30 days and nobody has decided it yet).
- The module never learns who anyone is: it gets a user number and whether that person is an active
  resident, and Homelander itself finds the person's premise and writes the invite.
- See the separate recipes in the [module playbook](module-playbook.md#closed-group) if you want
  only one of the two parts.
