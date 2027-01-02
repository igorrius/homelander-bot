# What's new

New and noticeably changed features, newest first: what each one is for and how to start using it. Fixes and small
changes are not here; the [Releases page](https://github.com/igorrius/homelander-bot/releases) lists everything. Before
you upgrade, see [Upgrading](upgrading.md).

Your version is at the bottom of the admin menu.

## 1.69: one pet for the whole household {#v1-69}

*January 2027*

**What it is for.** A dog belongs to the family, not to whoever typed it in. Now nobody at home adds it again, and everyone is called
when it is found.

**How to use it** (residents): open **My pets → Edit** and switch on **Shared with the people I live with**. The other residents of the
flat see the pet in their cabinet, can edit it and get the calls. For a new pet the switch is already on if someone else is registered
in the flat.

**Good to know:** an owner and a tenant of one flat don't see each other's pets. Only the person who added a pet can remove it.
Since 1.69.1 photos of pets are kept small and open quickly.

More: [One pet for the whole household](guide/pets.md#household).

## 1.68: found an animal, right in the bot {#v1-68}

*January 1, 2027*

**What it is for.** Whoever finds an animal in the yard has Telegram open, not the cabinet. The bot's menu now has `/pet`, **I found
an animal**.

**How to use it** (residents): choose `/pet` in the bot's menu and send the animal's photo, or type the code from its tag. Say who it
is and where: in words or as a location. The owner, or everyone with such a pet, gets the message at once.

**How to turn it on** (admins): nothing to do where the **Pets** module is on; the command is in residents' menus while it is.

**Good to know:** to scan a tag, press **📷 Scan the tag**; the scanner opens in the cabinet.

More: [Found an animal](guide/pets.md#found).

## 1.67: pets and found animals {#v1-67}

*January 1, 2027*

![My pets and a found dog waiting for an answer](/screenshots/en/cabinet-pets-light.webp){.shot .phone .light-only}
![My pets and a found dog waiting for an answer](/screenshots/en/cabinet-pets-dark.webp){.shot .phone .dark-only}

**What it is for.** A dog runs about the yard and nobody knows whose it is. Now a neighbour scans its tag or sends a photo, and the owner
gets a message in the bot at once.

**How to turn it on** (admins): open **Modules and integrations → Modules** and switch on **Pets**. To show the photo of an animal nobody has
claimed in a chat, choose a label in **Community affairs → Pets → Settings**.

**Add your pet** (residents): open **My pets** in the cabinet and press **Add**. One line is enough: "Lara, a red dachshund". Then
either press **QR code** and order a tag with that file at any engraving shop, or scan the tag the pet already wears.

**Found an animal?** Press **I found an animal** on the cabinet home. Scan the tag or type its code; without a tag, add a photo, and
residents who have such a pet get it with the button **It's mine**.

![A pet's QR code with files for a tag](/screenshots/en/cabinet-pet-qr-light.webp){.shot .phone .light-only}
![A pet's QR code with files for a tag](/screenshots/en/cabinet-pet-qr-dark.webp){.shot .phone .dark-only}

**Good to know:**

- Another service's tag, such as Animal ID, reaches the owner here only when it is scanned in Homelander. An ordinary phone camera
  opens that service's site, as before.
- The finder doesn't see the owner's name, flat or phone until the owner sends the number.
- A finder from outside needs Telegram and shares their phone first. For those without it an owner can show their own phone on the
  code's page.
- Homelander gives the file for a tag; the tag itself is made by a shop.

More: [Pets](guide/pets.md).

## 1.66: documents of the community {#v1-66}

*December 30, 2026*

**What it is for.** The charter, budgets, reports, contracts and forms in one place. For each paper you choose who sees it: everyone,
residents or admins. A document for everyone opens by its link with no sign-in.

**How to turn it on** (admins): open **Modules and integrations → Modules** and switch on **Documents**. Then in **Community affairs →
Documents** press **Add a document**, choose a PDF, a photo, a Word or Excel file up to 25 MB, or give a link to a paper on another site.

**Where people see them:** in **Documents** in the cabinet and at `/documents` on the site.

**Good to know:**

- The link of a document stays the same when you replace its file. Admins still see the earlier files.
- Look through a file before you open it to everyone: minutes often have surnames, flat numbers and signatures.
- An AI agent can add documents too, but opening one to everyone waits for an admin.

More: [Documents](guide/documents.md).

## 1.65: a doorbell and doors that open by QR code {#v1-65}

*December 28, 2026*

![A flat's sticker: designs to choose from, and the bare code](/screenshots/en/cabinet-door-sign-light.webp){.shot .phone .light-only}
![A flat's sticker: designs to choose from, and the bare code](/screenshots/en/cabinet-door-sign-dark.webp){.shot .phone .dark-only}

**What it is for.** A visitor scans a QR code and rings a flat through the bot, with no intercom or wires. The residents see who
is there and answer with one button.

**How to turn it on** (admins): open **Modules and integrations → Modules** and switch on **Doorbell**. Then in **Community affairs →
Doorbell** press **Add a place**, choose an entrance, a house or a gate, and print its sign. There the visitor types the flat's number,
as on an intercom.

**A sticker for your own door** (residents): open **Doorbell** in the cabinet, press **Make a door sticker** and choose a
design. It has your flat's number, so it can replace the one on the door. Whoever scans it rings you at once.

**Your own designs.** Four designs are ready. Your AI agent can draw more for your house through [MCP](mcp.md), or a designer can change a
ready template and add it in the panel. You can also download only the code.

![Designs of signs in the panel](/screenshots/en/admin-door-designs-light.webp){.shot .light-only}
![Designs of signs in the panel](/screenshots/en/admin-door-designs-dark.webp){.shot .dark-only}

**Good to know:**

- There are no anonymous rings: the bot asks the visitor for a phone number first.
- The visitor never learns who lives in the flat. Admins see only how many rings there were, not who visited whom.
- While a tenant gets the rings, the owner doesn't. Everyone can turn them on or off for themselves, or mute them for 8 hours.
- The bot sends a message, not a phone call: on a silenced phone a ring is easy to miss.

More: [Doorbell](guide/doorbell.md).

### Open a door or a barrier by the same code {#v1-65-open}

![What the code of a barrier does](/screenshots/en/admin-doorbell-use-light.webp){.shot .light-only}
![What the code of a barrier does](/screenshots/en/admin-doorbell-use-dark.webp){.shot .dark-only}

**What it is for.** A code at a door, a gate or a barrier can offer a module's action, such as "Open the barrier". A resident scans it
and opens. A guest someone expects does the same, only until their pass ends. And when a visitor rings, residents open right
from the ring.

**How to turn it on** (admins): you need a module for your lock or barrier; your AI agent can build one by
[this recipe](guide/module-playbook.md#gate). Then in **Doorbell → Places** press **What the code does** and tick its action.

**How to let a guest in** (residents, with the **Guest passes** module on): in **Guests** issue a pass and type the guest's phone. No link is needed: they scan the code
on the spot and share their number.

**Good to know:**

- The code gives no rights by itself. What opens is a resident's role or a guest's pass, so a photo of the code opens nothing.
- With a lock and a module of your own, choose what the code on your flat's door opens, right where you make the sticker.
- Homelander has no ready module for a particular lock: it depends on your controller.

More: [Open a door or a barrier by the code](guide/doorbell.md#actions).

### Guest passes can be turned off {#v1-65-guest-passes}

Guest passes are now a module of their own, **Guest passes** in **Modules and integrations → Modules**. A community that already uses
Homelander keeps them on; in a new one they start off. While the module is off, nobody issues passes and the accepted ones open
nothing.

More: [Guest passes](guide/people.md#guest-passes).

### The plate on the car's QR card {#v1-65-car-card}

**What it is for.** With several cars it was easy to mix up the printed codes. Now the card, the sticker and the sheet of
stickers show the car's plate in large letters, with a handset icon that tells what the code is for. Everything is black on
white, so an ordinary printer is enough.

**How to use it** (residents): open **My cars**, press **QR code** on a car and download the page again. The code is the
same, and what you have already printed keeps working.

More: [Calls by a QR code](guide/vehicles.md#qr).

## 1.64: a QR code on the car {#v1-64}

*December 28, 2026*

![A QR code for a resident's car: ready pages to print, or only the code](/screenshots/en/cabinet-vehicle-qr-light.webp){.shot .light-only}
![A QR code for a resident's car: ready pages to print, or only the code](/screenshots/en/cabinet-vehicle-qr-dark.webp){.shot .dark-only}

**What it is for.** Your car is in someone's way, and they are not from your community: they can't type your plate into the bot.
Now you can put a QR code under the windshield. Anyone who scans it can call you, and you answer with one button.

**How to turn it on** (admins): open **Community affairs → Vehicles → Settings** and switch on **Calls by a QR code**.

**How to get a code** (residents): open **My cars**, press **QR code** on a car, then **Make a QR code**. Print a
ready PDF: a card for the windshield, a small sticker or a sheet of 10 stickers. For a plate of your own design, download
only the code as PNG or SVG.

**What the other person sees:** a page of your site that leads to the bot. The bot asks for their phone number, then what
happened, and passes on your answer.

![The page that opens after scanning the code](/screenshots/en/car-qr-light.webp){.shot .light-only}
![The page that opens after scanning the code](/screenshots/en/car-qr-dark.webp){.shot .dark-only}

**Good to know:**

- There are no anonymous calls: you always see the caller's phone. They see yours only if you press **Send my phone
  number**.
- **Spam** stops that person from calling your car for good.
- The code leads to your community's site, so it shows which community the car is from.
- If you replace the code or turn it off, everything already printed stops working.
- One person can call 3 times a day, and one car can get 10 such calls a day. Admins can change both numbers.
- The caller's name and phone are erased 30 days after their last call.

More: [Calls by a QR code](guide/vehicles.md#qr).

## 1.63: modules that work together, and a map of their links {#v1-63}

*December 27, 2026*

![The map of links: which module depends on which](/screenshots/en/admin-module-map-light.webp){.shot .light-only}
![The map of links: which module depends on which](/screenshots/en/admin-module-map-dark.webp){.shot .dark-only}

**What it is for.** When several [modules built by an AI agent](guide/build-a-module.md) work together, you now see how they
are linked and what each event led to. One module can also ask another to do something and get an answer: the door
module asks the camera module for a photo.

**How to see the links:** open **Modules and integrations → Modules** and press **Map of links**. Choose a module to see
what it depends on, who depends on it and what stops working if you turn it off. Built-in modules it works with, such
as **Requests**, are there too. Broken links are listed at the top.

**How to find out what happened:** press **Event trace** in the same place and open a row. It shows what started the
chain, which modules got the event, what each did and where it failed. A module's own page has the same trace in its
**Event trace** tab.

![An event trace: one signal went through four modules](/screenshots/en/admin-module-trace-light.webp){.shot .light-only}
![An event trace: one signal went through four modules](/screenshots/en/admin-module-trace-dark.webp){.shot .dark-only}

**How to link modules:** ask your agent, for example "when the door opens, have the camera module take a photo". The
proposal to install or update a module lists what it does for others and whom it calls.

**Good to know:**

- The modules you have work as before. The map shows only the links they declare, so it may be nearly empty at first.
- The trace starts after the update and keeps 7 days.
- The proposal warns you when a call may pass on data about people, or when no module answers it yet.
- While a module is in shadow mode, its calls do nothing for real.
- An AI agent reads the same map and trace through MCP (`module_map`, `module_trace`).

More: [Event trace](guide/modules.md#trace) and [Map of links](guide/modules.md#map).

## 1.62: guest passes and roles that end by themselves {#v1-62}

*December 27, 2026*

![Types of guest passes: what a guest may do, who may issue them and for how long](/screenshots/en/admin-guest-types-light.webp){.shot .light-only}
![Types of guest passes: what a guest may do, who may issue them and for how long](/screenshots/en/admin-guest-types-dark.webp){.shot .dark-only}

**What it is for.** Some people need access only for a while. A visitor, a courier or a repair crew gets a **guest pass**: a
one-time link to the bot that opens only the functions you chose. A contractor or a stand-in who helps run the community
gets a **role until a date**. Both end by themselves.

**How to give a role until a date:**

1. Invite the person (**Users → Invite a person**) or open their card and choose **Add role**.
2. Fill in **Roles valid until** (on the card, **Valid until**). Leave it empty for a role without an end.

![Inviting a person whose role ends by itself](/screenshots/en/admin-invite-until-light.webp){.shot .light-only}
![Inviting a person whose role ends by itself](/screenshots/en/admin-invite-until-dark.webp){.shot .dark-only}

**How to start with guest passes:**

1. You need an installed module with a function a guest could use, such as opening a door. No built-in module has one.
2. In **Residents → Guest passes → Types** make a type: what the guest may do, who may issue it, how long and how many at once.
3. To let residents issue passes, give the **Residents** role the same permission: nobody gives a guest more than they may do.

**How to issue a pass:** in the cabinet under **Guests**, on the **Guest passes** page or with `/guest` in the bot. Send the guest
the link; they open it in Telegram and share their phone number.

![A resident's guest passes in the cabinet](/screenshots/en/cabinet-guests-light.webp){.shot .light-only}
![A resident's guest passes in the cabinet](/screenshots/en/cabinet-guests-dark.webp){.shot .dark-only}

**Good to know:**

- Until an admin makes a type, residents see nothing new.
- Give the guest's phone, and nobody else can use the link. Without it, the first person who opens the link gets the pass.
- A guest has no cabinet and sees no residents' data. Their name and phone are erased 30 days after their last pass ended.
- An AI agent connected through MCP can set up types and give a role until a date; what gives people more waits for your approval.

More: [Guest passes](guide/people.md#guest-passes) and [Roles with an end date](guide/people.md#temporary-roles).

## 1.61: minutes of a meeting and one signature run for all sheets {#v1-61}

*December 25, 2026*

![The Minutes tab of a general meeting](/screenshots/en/admin-meeting-protocol-light.webp){.shot .light-only}
![The Minutes tab of a general meeting](/screenshots/en/admin-meeting-protocol-dark.webp){.shot .dark-only}

**What it is for.** The last part of [General meetings](#v1-57): the system now covers the whole way from the agenda to the
signed minutes. Whoever runs the survey opens their key once and signs all the electronic sheets. The system writes the
minutes.

**How to start:**

1. On the **Votes** tab press **Sign**, choose your key file and wait while the system signs the sheets.
2. Close the voting.
3. On the **Minutes** tab enter the number, date, chair and secretary, open the PDF and print it or send it for electronic
   signature.

**Good to know:**

- The first time, an admin confirms your certificate once, so at first only one sheet gets signed.
- Paper sheets are still signed by hand.
- The minutes don't name co-owners. Who voted how is in a separate attachment, only for those with the permission to see
  the votes.
- You can look at the minutes while people vote: they are marked as a draft.

More: [The surveyor's signature](guide/meetings.md#countersign) and [The minutes](guide/meetings.md#protocol).

## 1.60: reports of general meetings, in chats too {#v1-60}

*December 25, 2026*

![The Sending tab: which reports go where and when](/screenshots/en/admin-meeting-sends-light.webp){.shot .light-only}
![The Sending tab: which reports go where and when](/screenshots/en/admin-meeting-sends-dark.webp){.shot .dark-only}

**What it is for.** The fourth part of [General meetings](#v1-57). While people vote, the bot itself shows the community how
it goes: the general report to the common chat in the morning, each section's report to its own chat in the evening. They show
the turnout by area, which decisions are accepted and how many m² the others are missing.

**How an admin starts:**

1. Open the meeting's **Report** tab: look at the general, section and public reports and download a PDF, a picture or a CSV.
2. On the **Sending** tab add a rule: which report, at what time and to which labels. Check it with **See the message**.
3. Tick **Send the final results**, and the bot sends them by itself once the voting is closed.

![The Report tab of a general meeting](/screenshots/en/admin-meeting-report-light.webp){.shot .light-only}
![The Report tab of a general meeting](/screenshots/en/admin-meeting-report-dark.webp){.shot .dark-only}

**Good to know:**

- The rules can change while people vote, also in a voting that is already running.
- Chats get totals only, never flat numbers. No report shows how anyone voted.
- In a trial voting the reports go only to those who try it out, so you can test sending too.
- Residents download the report as a PDF from the meeting's page in the cabinet, when they can see the turnout.

More: [Reports](guide/meetings.md#reports) and [Send reports to chats](guide/meetings.md#sends).

## 1.59: owners vote in the cabinet with a signature {#v1-59}

*December 24, 2026*

![The finished voting sheet and its signing in the cabinet](/screenshots/en/cabinet-meeting-sign-light.webp){.shot .light-only}
![The finished voting sheet and its signing in the cabinet](/screenshots/en/cabinet-meeting-sign-dark.webp){.shot .dark-only}

**What it is for.** The third part of [General meetings](#v1-57). An owner answers the questions on their phone or
computer, gets the finished voting sheet as a PDF and signs it with a key file in the browser or through Diia. The vote
counts by itself once the signature is checked, together with the paper ones.

**How an admin starts:**

1. Turn on the **Signatures** module and check that the owners' records are confirmed: only they give a vote.
2. In the voting's settings choose whether people may change their vote and whether residents see interim results and
   which premises voted. All of it is fixed when the voting starts.
3. Try it on yourselves: turn on **Trial voting** and choose a label, for example the administrators'. Only they see it, get
   the bot's messages and vote, each for an invented apartment. [More](guide/meetings.md#trial).
4. Start the real voting. The bot invites everyone who can vote and reminds them before the end; **Results → Remind** does it
   at once.

![A general meeting in the cabinet: the vote, the turnout and the count](/screenshots/en/cabinet-meeting-light.webp){.shot .light-only}
![A general meeting in the cabinet: the vote, the turnout and the count](/screenshots/en/cabinet-meeting-dark.webp){.shot .dark-only}

**Good to know:**

- **Whom the bot writes to** is a setting: everyone who can vote, only chosen labels, or nobody. It never changes who votes.
- The first signature of each person waits until someone confirms their certificate in **Signatures**.
- An owner can still download a sheet with their data, write the answers by hand and give it to the board.
- How a person voted is seen by that person and by those with **Votes of general meetings**, nobody else.
- A voting already running gets voting in the cabinet too, without an automatic invitation: use **Remind**.
- Reports in chats and the minutes come next.

More: [Voting in the cabinet](guide/meetings.md#cabinet).

## 1.58: general meetings count votes {#v1-58}

*December 24, 2026*

![The results of a voting: for, against and how much is missing](/screenshots/en/admin-meeting-results-light.webp){.shot .light-only}
![The results of a voting: for, against and how much is missing](/screenshots/en/admin-meeting-results-dark.webp){.shot .dark-only}

**What it is for.** The second part of [General meetings](#v1-57). Enter the signed paper sheets and the votes given at
the meeting itself; the system counts them by area and says for each question how much is missing to the majority.

**How an admin starts:**

1. Give the people who enter votes a role with the new **Votes of general meetings** permission: they see how each
   person voted. System administrators have it already.
2. Start the voting, then open **Votes → Enter a vote**: find the owner by the premise or the name, enter the date and
   the answers, add a scan.
3. Follow **Results** and **Turnout**. When all sheets are in, choose **Close the voting**.

![The votes entered so far](/screenshots/en/admin-meeting-votes-light.webp){.shot .light-only}
![The votes entered so far](/screenshots/en/admin-meeting-votes-dark.webp){.shot .dark-only}

**Good to know:**

- A sheet with a missing answer, other words or no signature is kept as invalid and not counted. The owner may give a
  new one.
- An owner who isn't in the system can vote on paper too: write down which document you checked.
- One share votes on a question once. A mistake is annulled with a reason; nothing is deleted.
- Residents don't see the results yet. Voting in the cabinet with a signature, reports in chats and the minutes come
  next.
- AI agents read the results and, with the `personal` scope, enter sheets from their scans. Closing a voting is a
  proposal.

More: [Enter votes](guide/meetings.md#votes).

## 1.57: general meetings, an update screen {#v1-57}

*December 24, 2026*

### General meetings: a vote by area, first part

![A draft of a general meeting: what is left to do and the questions](/screenshots/en/admin-meeting-light.webp){.shot .light-only}
![A draft of a general meeting: what is left to do and the questions](/screenshots/en/admin-meeting-dark.webp){.shot .dark-only}

**What it is for.** Co-owners vote with the weight of the area they own. You write the agenda once; the system makes the
voting sheet and knows who votes and with what weight.

::: warning Votes can't be entered yet
This version prepares a meeting and prints its sheets. Entering paper votes and counting them came in [1.58](#v1-58), so
update before a real vote.
:::

**How an admin turns it on:**

1. Turn on **General meetings** in **Modules and integrations → Modules**. It is off by default and needs **Property**:
   only confirmed ownership gives a vote.
2. Create a meeting: the dates, the questions with their draft decisions, the words of the answer (For / Against or your
   own), and which premises vote. The card at the top lists what is still missing.
3. On the **Sheet** tab print blank forms, or take a sheet filled in for one owner from the **Voters** tab.

![The voting sheet to print](/screenshots/en/admin-meeting-sheet-light.webp){.shot .light-only}
![The voting sheet to print](/screenshots/en/admin-meeting-sheet-dark.webp){.shot .dark-only}

**Good to know.** Everyone who votes needs an area on their premise. Starting the voting fixes the agenda, the settings
and the list of owners. Only people whose role has the new **General meetings** permission see the section. AI agents
prepare a meeting with the `meeting_*` tools; starting one is a proposal. More: [General meetings](guide/meetings.md).

### An update no longer shows errors

![An open page while the system is being updated](/screenshots/en/admin-update-screen-light.webp){.shot .light-only}
![An open page while the system is being updated](/screenshots/en/admin-update-screen-dark.webp){.shot .dark-only}

**What it is for.** While a new version is being installed, the system is away for some seconds. An open page used to say
"Something went wrong". Now it is covered by **The system is being updated** and continues by itself once the system is
back.

**How to turn it on.** Nothing to do. The page loads the new version by itself; if you were typing something, it stays
as it is and only fetches fresh data.

## 1.56: an estimate for projects, plan against fact {#v1-56}

*December 24, 2026*

![A project's estimate: plan and fact line by line](/screenshots/en/admin-project-estimate-light.webp){.shot .light-only}
![A project's estimate: plan and fact line by line](/screenshots/en/admin-project-estimate-dark.webp){.shot .dark-only}

**What it is for.** Before collecting money, write down what the project will buy and pay for, and what each thing should
cost. Then see next to it what was really spent: which line went over the plan, what is left and what nobody planned.

**How to turn it on.** The estimate is off until a project needs it. Open the project's management and switch on
**Keep an estimate** in the **Estimate** block. Add lines: what, how many, the price for one; the sum is counted for you.
A project with stages has a plan for each stage.

**Plan and fact.** When you record an expense, choose the line it pays for. You don't have to: the rest is shown as
**Outside the estimate**. The fact comes from the project's expenses, so switch those on too.

**The target counts itself.** Switch on **Target from the estimate** in a stage, and the amount to collect always equals
its estimate.

### What residents see

![The estimate in the cabinet on a phone](/screenshots/en/cabinet-project-estimate-light.webp){.shot .phone .light-only}
![The estimate in the cabinet on a phone](/screenshots/en/cabinet-project-estimate-dark.webp){.shot .phone .dark-only}

Nothing, until the team switches on **Show the estimate to residents**. Then neighbours see the lines with plan and fact in
the cabinet. Contractors' files, the history of changes and the Excel file stay with the team and the admins.

### A bill sorted by an AI agent

Give an agent connected over [MCP](mcp.md) a contractor's quote, and it makes the estimate. Give it a bill, and it
records each row as an expense on the right line, with the bill attached. Check the result in the project, as you would
after a person.

**Good to know.** The agent needs the **Settings** permission. Agents that already have it can now read and change
projects' estimates and expense lines too, but never see receipts or who recorded an expense. If one should not, take the
permission away.

More: [Estimate](guide/projects.md#estimate).

## 1.55: deadlines and automatic requests, signing with a key file {#v1-55}

*December 24, 2026*

### Deadlines for requests

![The requests board shows how much time is left](/screenshots/en/admin-requests-light.webp){.shot .light-only}
![The requests board shows how much time is left](/screenshots/en/admin-requests-dark.webp){.shot .dark-only}

**What it is for.** No request is forgotten: the bot reminds the people it waits for, tells the dispatchers or a label,
raises the urgency or moves the request on by itself.

**How an admin turns it on.** There are no deadlines until you add one in **Requests → Setup → Deadlines**, for a step or
for the whole way from filing to closing. Time can count day and night or only in your working hours. The board then
shows how much time is left, and **Overdue** keeps only the late requests. Residents don't see deadlines. More:
[Deadlines](guide/requests.md#deadlines).

### Requests that open by themselves

![Deadlines and a rule that opens a request when a lift stops](/screenshots/en/admin-requests-setup-light.webp){.shot .light-only}
![Deadlines and a rule that opens a request when a lift stops](/screenshots/en/admin-requests-setup-dark.webp){.shot .dark-only}

**What it is for.** The building's system already knows that a lift has stopped. Now the request opens without a
resident's call, once for each lift, and gets a comment when the lift runs again.

**How an admin turns it on:**

1. **The module must report changes.** Modules you already have do not start doing it by themselves. Whoever looks after
   the module adds the event: [what the module must publish](guide/requests.md#rules-event), with an example.
2. **Create a rule** in **Requests → Setup → Automatic requests**: which event, how long the trouble must last, which
   category gets the request. **Try on an example** shows the result without opening anything. More:
   [Automatic requests](guide/requests.md#rules).

A module can also open and move requests from its own code, in the categories an admin approved: see the
[lift example](guide/module-playbook.md#lift-request).

### Signing with a key file

![Signing a document with a key file on a phone](/screenshots/en/cabinet-sign-key-light.webp){.shot .phone .light-only}
![Signing a document with a key file on a phone](/screenshots/en/cabinet-sign-key-dark.webp){.shot .phone .dark-only}

**What it is for.** Someone whose e-signature key is a file from a bank or another provider signs a document right on its
page, without another service. The key and its password never leave the device.

**How people use it.** Open the document in **Signatures**, choose **Key file**, pick the file, enter the password, press
**Open the key**, then **Sign the document**. The **Signatures (КЕП)** module must be on. More:
[Signing with a key file](guide/signatures.md#key-file).

**Good to know.** So far this was tried with test `.p12` keys, not with every provider's files. If your key does not open,
sign with Diia or the provider's own service and upload the result, as before.

**QES or AdES.** Next to every signature you now see whether it is qualified (QES, КЕП) or advanced (AdES, УЕП); a key
file usually gives the second. [What the difference is](guide/signatures.md#kind).

**For AI agents.** An agent with the `settings` scope can set up deadlines and prepare rules; an admin turns a rule on by
applying the proposal. See [AI agents (MCP)](mcp.md).

## 1.54: how the community is doing, on the Overview {#v1-54}

*December 22, 2026*

**What it is for.** The first page of the admin panel now shows what is going on in the community and where to act: the
entrance to put up the registration QR code in, neighbours who write in the chats but never registered, requests nobody
took yet.

**What it shows.** **Community life** covers the last 30 days:

- **Registration**: apartments with residents by day, and the entrances where the fewest are registered.
- **Chats**: messages by day and by topic, how many people write, and who of them is not registered (**Who** opens the
  list).
- **Vehicles**: registered cars, their owners, and how calls to owners ended.
- **Requests**: open ones, those nobody took, new ones per week, and how long closing usually takes.

**How an admin turns it on.** There is nothing to turn on: a card appears when its module is on, it has something to show
and your role may open its page. How many people write in the chats is known only with the
[Penalties](guide/penalties.md) module on. The chat chart fills up day by day after the upgrade; only numbers of
messages are kept, never texts.

**Cards from your modules.** An installed module can draw its own card there, such as whether the power is on. Modules do
not change by themselves: ask your AI agent to add an Overview card to the module, then apply its proposal.

**For AI agents.** The same numbers are in the `community_life` tool. See [AI agents (MCP)](mcp.md).

## 1.53: hand a message to a module {#v1-53}

*December 22, 2026*

**What it is for.** Someone posts an invoice in a work chat, or a neighbour writes to you with a problem. Before, you
had to retype it into a module's form. Now you hand the module the message itself, with its photos and PDFs.

**How people use it.** Both ways are only for people whose role allows it:

| | Forward to the bot | Reply with a command |
|---|---|---|
| Where | in the private chat with the bot | in a group an admin chose for the module |
| What to do | forward one or several messages, then tap what to do with them | reply to the message with the module's command, such as `/vote` |
| Best for | an album, several messages, a message from any other chat | one message in the chat where it is being discussed |
| Where the answer comes | in the same private chat | in private; the module may also post in the group, such as voting buttons |

**How an admin turns it on:**

1. **Get a module that can do it.** Ready-made modules do not change by themselves. Ask your AI agent to add this to
   yours: the playbook has a [request you can copy and an example](guide/module-playbook.md#message-vote). Then apply
   the agent's proposal.
2. **Give the permission.** In **Residents → Roles**, add the module's permission to the role of the people who should
   use it. Forwarding works from this moment.
3. **For commands, choose the chats** in the module's settings. Until you choose one, the command works nowhere.
4. **For commands, check the bot in those chats.** **Bot writes here** must be on. If the bot is not an admin of the
   group, turn its privacy mode off in BotFather, then remove it from the group and add it again.

**What the module learns.** Only the message it was handed, never the name of who wrote it. Other messages in the group
stay anonymous to modules. More: [Handing a message to a module](guide/modules.md#messages).

**For AI agents.** An agent with the `settings` scope can now also read and change the settings of modules you
installed, for example choose those chats. Secret settings are filled only in the panel. See
[AI agents (MCP)](mcp.md).

## 1.51: files in modules, one file store {#v1-51}

*December 21, 2026*

**What it is for.** A module's form can take photos and PDFs, for example an invoice with a question to the board, and
the module can show them on its page and send them in messages. All private files (scans, receipts, attachments,
signatures) are now kept in one place with one backup.

**How to start:**

- Ask your AI agent to add a file field to the module's form.
- If you use S3 for backups, files now live there too. Read [what changes](upgrading.md#file-store) before upgrading
  from an older version, and make a backup.

## 1.50: merging duplicate accounts {#v1-50}

*December 21, 2026*

**What it is for.** Someone registered twice, with two phones or two Telegram accounts, and their premises and roles
are split between the two.

**How to start.** Open the duplicate's card, choose **Merge with…** and pick the account to keep. You see what will move
before anything changes. More: [Merging duplicate accounts](guide/people.md#merge).

## 1.46–1.47: signatures from Diia and Vchasno, requests in projects {#v1-46}

*December 18–20, 2026*

- **Documents for signature** accept the files Diia makes by default and PDFs with the signature inside, such as from
  Vchasno. An admin can download a copy with a stamp for each valid signature. More:
  [Copy with stamps](guide/signatures.md#copy).
- **Requests in a project.** When many residents write about one problem, a dispatcher moves their requests into a
  project, and everyone hears about its progress. More: [Requests done in a project](guide/requests.md#projects).

## 1.44: tax numbers of owners {#v1-44}

*December 17, 2026*

**What it is for.** An owner's card can hold their tax number (РНОКПП), stored encrypted. Only roles with the
**Owners' sensitive data** permission see it, and every look goes to the action log. More:
[Tax number](guide/property.md#tax-id).

## Earlier versions

See the [Releases page](https://github.com/igorrius/homelander-bot/releases).
