# Bot commands

## In a private chat with the bot

| Command | Who | What it does |
|---|---|---|
| `/start` | Anyone | Asks to share the phone with the **📱 Share my phone number** button. |
| `/cabinet` | Active people | A one-time link to the cabinet, valid 5 minutes. |
| `/rules` | Anyone | The default rules page. In the menu of active people while one is set. |
| `/polls` | Active residents | Open [polls](polls.md) the person may vote in, each with a button to a fresh ballot. In the menu of residents and of people who may see poll results, while the module is on. |
| `/projects` | Active residents, team members, admins | The [projects](projects.md#in-the-bot) in progress the person can see, each opening the project's card: progress, money while it collects, **I contributed**, and the team's buttons by their ticks. In the menu of residents and of people with a role, while the module is on. |
| `/car` | Active residents, admins | [Call the owner](vehicles.md#call) of a car by its plate: asks the plate, then the reason. In the menu of residents and of people who manage vehicles, while the Vehicles module is on. |
| `/pet` | Active residents, people who manage pets | [I found an animal](pets.md#found): asks for its photo or the code on its tag, then where it is. In their menu while the Pets module is on. |
| `/request` | Active residents, staff who file for others | Sends a one-time link to the cabinet's [new request](requests.md#filing) form, where photos come from the phone. Messages about your request have **Reply**: your next message becomes a public comment. In the menu while the Requests module is on. |
| `/<page>` | People whose roles allow the page | A module's own page, such as `/board`: its command is in the bot's menu only of the people who may open it, and it answers with the page as a message with buttons. See [Module pages and forms](modules.md#module-pages). |
| `/<command>` in reply to a message, **in a group** | People whose roles allow it | Hands that message to a module, such as `/vote`; only in the chats an admin chose for it. The answer comes in private. See [Handing a message to a module](modules.md#messages). |
| `/services` | Residents an admin allowed | What modules offer residents: their pages, and a button per action the person may use now, under each module's current state. An action may ask "Are you sure?" first; the answer replaces the menu's text and the menu stays under it. Access is checked again on every press, so a menu left from before a role was taken away just says so. In the menu of the people who have an action to use; see [Modules](modules.md#installed). |
| `/guest` | Whoever may issue guest passes | Issues a [guest pass](people.md#guest-passes) from now for a chosen time and shows its one-time link; lists the live passes the person issued, each with a button to revoke it. |
| `/penalties` | Admins | Active penalties in every chat, up to 20, each with **Lift**. Not in the menu. |
| `/metrics` | Admins | Homelander's own [metrics](../configuration.md#metrics) over the last minutes as a picture, with a link to the live dashboard. In the menu of people who may see the audit log. |

### The menu

Someone the bot does not know sees only `/start` in the bot's menu. Each active person who shared
their phone gets their own menu, in the language set on their card: `/start`, `/cabinet`, `/rules`
while a default rules page is set, and the commands they may use now. It follows their rights: a role
given or taken, a premise added or removed, a module turned on or off. When the account is disabled,
moved out or erased, the menu goes back to `/start`. Menus are refreshed a few a second, so in a large
community a change may take a minute or two to reach everyone. The menu only shows the commands: each
command still checks the person when it is used.

### Messages the bot sends

Besides answers to commands, the bot writes to a person in private, in the language set on their
card: the decision on their application, poll ballots, penalties and appeals, and the result of the
check of [ownership documents](cabinet.md#ownership-documents) they submitted from the cabinet:
**✅ Your ownership documents were checked** or **❌ …were not accepted** with the reason, and an
**Open the cabinet** button.

[Projects](projects.md#notifications) add these kinds:

- To the team members with the **Money** tick (to the admins when a project has none): each new
  "I contributed" with **✅ Confirm** and **❌ Reject**. **Reject** asks for the reason: the bot takes
  the person's next message within 10 minutes as the reason (**Back** returns to the buttons). Once
  someone decides, in the bot or the cabinet, every team member's message shows the outcome and loses
  its buttons.
- To the resident who said "I contributed": **✅ …is confirmed** or **…was not confirmed** with the
  reason, and an **Open the project** button; also when a confirmed one is cancelled later, with the
  reason.
- To anyone who presses **I contributed** or **More** under a project's
  [status message](projects.md#status-message) in a chat (the deep link `/start project_<id>`): the
  project's [card](projects.md#the-card), or "This project is not available" when it does not exist,
  is a draft or the person may not see it. Someone the bot does not know gets the usual greeting.
- [Reports](reports.md#bot): **📊 Report** on a poll's ballot or card and on a project's card sends the
  report as a PDF at the person's level; **📣 Post report to chats** (admins, a project's **Project**
  team) asks first with **📣 Post**, **📌 Post and pin** and **Cancel**. Someone who opens a finished
  poll's link (`/start poll_<id>`), or a poll they cannot vote in, gets the poll's card with the turnout
  and **📊 Report** when the report is theirs to see.
- To anyone who presses **My home in the cabinet** under a register or coverage
  [report card](reports.md#cards) (the deep link `/start home`): a one-time login link to **My home**.
- The [projects' dialogs](projects.md#in-the-bot): "I contributed", recording a contribution, adding an
  expense, closing a stage, posting the status, opening or closing the collection. One question at a
  time, **✖️ Cancel** at every step, 15 minutes per step.

[Vehicles](vehicles.md#call) adds: to every owner of a called plate, the call with **🏃 I'm coming**,
**📞 Send my phone number**, **🙅 Can't come soon** and **🚫 Spam**, updated once someone answers or the
call ends; to the caller, each answer (with the owner's phone only after **Send my phone number**); to
the admins or a label's people, privately, a call nobody answered in time, one an owner can't come to,
or spam. `/car` asks one question at a time with **Cancel**, 10 minutes per step.
Someone from outside who scanned a [car's QR code](vehicles.md#qr) is asked for their phone, then the reason, and gets
the owner's answer.

[Pets](pets.md) adds: to the owner of a found pet, or to those who have such an animal, the message with the place and the photo and the
buttons **🏃 I'm coming** or **🐾 It's mine**, **📞 Send my number**, **🙅 Can't come** or **Not mine** and, for a call by a code, **🚫 Spam**;
to the finder, each answer and a word when nobody has answered yet. Whoever scanned a pet's QR code is asked for their phone
(someone from outside), then for the place in words or as a location. `/pet` asks for a photo or a
code, for a photo also the kind, then the place, with **Cancel** and 10 minutes per step.

[Doorbell](doorbell.md) adds: to the people of a flat, a ring with **🏃 I'm coming**, **📞 Send my number**, **🙅 I can't** and
**🚫 Spam**, updated once someone answers or 3 minutes pass; to whoever scanned the QR code, the steps (phone, flat, who they
are) with **Cancel**, and then the answer. Where a [module's action](doorbell.md#actions) hangs at the code, a ring also has a button
to open, and a resident or an expected guest who scans the code gets the buttons of what they may do.

### Sharing the phone

The bot accepts only the person's own contact, not a forwarded one, and at most 5 tries an hour.
What it answers depends on who the number belongs to:

| The number is… | The bot |
|---|---|
| `BOOTSTRAP_ADMIN_PHONE`, and there is no admin yet | Makes the person the first admin. |
| Approved or added by an admin | Links Telegram: the account is active. Sends a one-time link to the cabinet. |
| Already linked | Suggests `/cabinet`. |
| Opened a personal invitation link (`/start inv_…`) | Asks for the phone, then follows the [invitation rules](people.md#invitations): an account with the invitation's roles and premises, or one neutral answer when the invitation is refused. Never the registration form. |
| In an application that is waiting | Links Telegram and says it will write once the application is decided. |
| Unknown or rejected | Sends a one-hour link to the application form with the number filled in. |

Any other message gets a short help text, unless the bot is waiting for an
[appeal](penalties.md#appeals), for the reason to reject a [contribution](projects.md#confirming), or
for an answer or a file in a [project dialog](projects.md#in-the-bot). Photos and files are taken only
by a project dialog that asks for them.

## In groups and forums

| Command | Who | What it does |
|---|---|---|
| `/rules` | Anyone | Posts a button to the rules of this chat or topic (or the default rules). At most once a minute per chat or topic; nothing in a muted chat. |
| `/mute`, `/media`, `/warn`, `/del`, `/purge`, `/kick`, `/ban`, `/lift` | Admins of the system, as a reply | Moderation. See [Penalties](penalties.md#commands-in-the-chat). |

Apart from moderation replies to admins in private and `/rules`, the bot never writes in groups on
its own: everything else (feed posts, poll announcements and results, [report cards](reports.md#cards), notices, test messages) goes to the chats by
[label](chats.md#labels), and only to chats where **Bot writes here** is on.
