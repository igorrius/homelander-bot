# For residents

This page is for the people of the community: what you can do in the cabinet and in the bot. The
**?** button in the cabinet opens the part of this page about the section you are in. What you see
depends on what your community's admins turned on, so some sections may be missing for you.

## Getting in {#getting-in}

- In the bot, send `/cabinet`: it answers with a one-time link, valid for 5 minutes. One tap and you
  are in.
- Or open `/login` on the site, type your phone and press **Send code**. The code comes in the bot,
  with a **🔑 Log in without the code** button, so in Telegram one tap is enough.

You can close the login page to read the code: for 5 minutes it remembers that the code was sent.

To join the community, open the registration link your admins shared (usually pinned in the chat)
and fill in your phone, name, apartment and who you are there (owner, tenant, …). Have a parking
place, a storage room or another apartment too? Press **Add another premise** and add each one with
its own status. An admin checks the application. Once it is approved, open the bot, press **Start** and share your phone: the bot
answers with a link that opens your cabinet.

You can also start in the bot: press **Start** and share your phone first. The bot then answers
with an **Apply** button that opens the same form right inside Telegram, with your number already
confirmed, and once approved you have nothing else to do.

No Telegram at all? Choose **I don't have Telegram** under the registration link. The site asks you to confirm it, because
without the bot nobody can check your number: contact the admins yourself so that they confirm your account.

## Cabinet {#my-home}

**Cabinet** is the first screen (on a phone, a button in the bottom bar; your community chooses which one sits in the middle). It is a column of cards, and each shows only when it has
something for you:

- **Latest news**: important announcements first, then the newest posts.
- **Waiting for your vote**: polls where your apartment has not voted yet.
- **Penalties**: only when you have one in force, an open appeal or one in the last 90 days.
- **Community pages**: the house rules, contacts and how-tos.
- **My home**: each of your premises with its house, number, floor (and how many floors its section
  has), areas and your residency
  status. Nobody else's.
- **Profile**: a row with your name; it opens your Profile page (also in the account menu) with your name, phone, Telegram and language (to change them, ask an admin), **My data and consents** and **API tokens**.

### Install the app {#install}

The cabinet works as an app on your phone's home screen. Press **Install** on the **Install the
app** card. On iPhone: tap **Share** at the bottom of the screen, then **Add to Home Screen**.

### Language {#language}

The switch in the header changes the language of the cabinet and the site. The bot writes to you in
the language set on your profile.

## News {#news}

**News** has the community's posts. Posts marked ⚠️ are important (a water or power shutoff, a
meeting): they stand first while they matter, and in Telegram they are pinned. Posts of projects
link to their project.

## Polls {#polls}

**Polls** has the open and finished polls of the community. A poll is either a single question you
vote on, or several questions you answer, maybe over a few pages; both are in the same list, and the
cabinet home shows the ones still waiting for you.

![Both kinds of poll in one list](/screenshots/en/cabinet-polls-light.webp){.shot .phone .light-only}
![Both kinds of poll in one list](/screenshots/en/cabinet-polls-dark.webp){.shot .phone .dark-only}

### Voting on one question {#voting}

- Open a poll, pick your answer and press **Vote**. You can vote in the bot as well: it sends you a
  ballot with a button for each answer, and `/polls` lists the open ones.
- Often an apartment has one vote. If someone of your apartment already voted, you see who and how,
  and **Yes, change it** replaces the apartment's vote. The last vote counts.
- **Change vote** works until the poll ends.
- When the poll ends you see the results and, when the poll shows them, how each apartment voted.
  If you could vote, **Report (PDF)** downloads the poll's report.

You see every poll of the community, also those you cannot vote in.

### Answering several questions {#questionnaires}

Some polls ask several questions, for example a survey of damage after an emergency.

- A poll for premises is answered once per premises: anyone living there can fill it in,
  and everyone of the premises sees the same answers. If you live in several premises, pick the one
  you answer for at the top. A poll for people is answered by each of you separately.
- Go through the pages with **Next**. **Save draft** keeps what you entered so you, or someone of
  your premises, can finish later; **Send** sends the answers.
- Photos and PDFs (JPEG, PNG or WebP, up to 10 MB each) are added with **Add photos or PDF**. Only
  you, the people of your premises and the community's admins can open them.
- After sending, **Change the answer** works until the poll closes, if the poll
  allows changes.
- When a finished poll shows its summary, it is above the form: counts, percentages and
  averages, never other people's texts, phones or photos.

## Projects {#projects}

**Projects** shows the community's common work: cameras, a new battery, radiators. A project page
says what is being done, for whom, how far it is and, when it collects money, how much is collected
of the target and how to pay (an IBAN has a copy button). **Active** and **Finished** list the
projects.

### I contributed {#i-contributed}

When a project collects money and your premise counts for it:

1. Pay the way the project page says.
2. Press **I contributed**, and fill in the amount, how you paid and the date (and the premise, if
   you have several).
3. The team checks the money and confirms it. Until then it says **Waiting for confirmation** and
   you can withdraw it. The bot tells you when it is confirmed, or why not.

The **suggested amount** for your premise is a hint, never a debt. You see your premise's total and
your own contributions, never what neighbours gave.

### In a project's team {#project-team}

If you are in a project's team, **My projects** lists your projects, drafts too, and a project page
has **Manage**. What you can do there depends on your ticks:

- **Project** leads it: the description, stages, ways to pay, the status message in the chats and
  updates.
- **Work** sets the stages' statuses and closes stages with a note and photos.
- **Money** sees who gave how much, confirms or rejects "I contributed" under **To confirm**, records
  money received and keeps expenses with receipts.

The same can be done in the bot: `/projects` opens the project cards. Details for the team are in
[Projects → The team](guide/projects.md#the-team).

## Ownership documents {#ownership-documents}

When the community keeps the register of owners, each premise under **My home** has **Ownership
documents**. Your own records show there: **Being checked**, **Verified** or **Rejected** with the
reason. Other owners' names and documents are never shown.

To send your documents:

1. Press **Submit** in the premise's block.
2. Choose **I am an owner** and fill in **Your share** (as in the document: `1/1` is the whole
   premise, `1/2` is half), **Owner since** and **Document**. Or choose **Power of attorney** when you
   act for an owner.
3. **Add files**: 1 to 5 scans or photos, PDF, JPEG, PNG or WebP, up to 10 MB each.
4. Press **Send for a check**.

An admin checks the papers and the bot tells you the result. A verified power of attorney gives you
owner rights in that premise while it acts (polls and sends for owners); your own status stays the
same. While it is being checked,
**Withdraw** takes it back. After a rejection you can submit again.

## My cars {#vehicles}

When the community uses the **Vehicles** module, **My cars** keeps the cars you drive: a plate and,
if you like, a name. Admins can then find you by the plate when your car blocks someone's way out
or something happens to it. Other residents don't see your list. Type the plate as it is on the
car; spaces, dashes and Cyrillic or Latin letters don't matter.

**Call the owner** (on the cabinet home, on **My cars**, or `/car` in the bot) reaches everyone who
registered a plate, when a car blocks your way out or something happened to it. The owner sees your
name and premises, not your phone. When someone calls you about your car, the bot and the cabinet home
show the call with **I'm coming**, **Send my phone number**, **Can't come soon** and **Spam**; your
phone goes to the caller only if you press **Send my phone number**. See
[Call the owner](guide/vehicles.md#call).

If your community allows it, **QR code** on a car gives you a code to print and put under the windshield. Anyone who scans
it can call you through the bot after sharing their own phone. See [Calls by a QR code](guide/vehicles.md#qr).

## My pets {#pets}

When the community uses the **Pets** module, **My pets** keeps your pets: what kind, one line with the name and the looks, and a
photo if you like. Other residents don't see your list, but a pet can be **shared with the people you live with**: they see it in their
cabinet, can edit it and are called too, so nobody at home adds the same dog twice. **QR code** by a pet gives you a file to order a tag with at any
engraving shop: whoever scans the tag calls you through the bot. If the pet already wears another service's tag, such as Animal
ID, scan it into the pet's card, and a neighbour who scans it in Homelander will reach you too.

**I found an animal** (on the cabinet home, in **My pets**, or `/pet` in the bot) reaches the owner by the code on the tag. If there is no tag, add a
photo: residents who have such a pet get it with the button **It's mine**. Your phone is not shown to them, and theirs comes to
you only if they press **Send my number**. See [Pets](guide/pets.md).

## Doorbell {#doorbell}

When the community uses the **Doorbell** module, someone at the entrance or at your door scans a QR code and rings you through
the bot. You see their name, phone and who they say they are, and answer with **I'm coming**, **Send my number**, **I can't**
or **Spam**. They never learn who lives in the flat; your phone goes to them only if you press **Send my number**.

**Doorbell** in the cabinet has the rings of the last 30 days and, for each of your flats:

- a switch for the rings, with the reason why they come to you or don't. While your tenant gets them, you, the owner,
  don't, unless you turn them on;
- **Do not disturb for 8 hours**;
- **Make a door sticker**: a sticker with your flat's number and a QR code, to print and put in place of the number. Choose a
  design, or download only the code. Whoever scans it rings your flat at once.

Where your community has a module for the lock, a ring also has a button to open, and scanning the code yourself shows what you may
open. For a lock of your own, choose the actions under **Open with this code** in the sticker's window.

See [Doorbell](guide/doorbell.md).

## Guests {#guests}

If your community lets you issue guest passes, **Guests** in the cabinet (or `/guest` in the bot) gives someone access for a while.
Choose what the pass is for and how long it lasts; in the cabinet you can also set a later start, a note for yourself and the
guest's phone, so that nobody else can use the link. Send the guest the link: they open it in Telegram and share their phone number.
If you typed their phone and the place has a QR code that opens it, they need no link: they scan the code there and share their
number. The form says where this works.
The bot tells you who accepted the pass. You can revoke it at any time; when the time is up, it ends by itself.

## Requests {#requests}

When the community uses the **Requests** module, **Requests** in the cabinet is where you report a problem: a
leak, a broken lift, a dark landing. **New request** asks what it is about, where (your premise, or the entrance or
house you live in), a short title, details and photos. The team that handles that kind of request reads it; a
request about a shared place is also seen by your neighbours, without your name, and they may **Follow** it.

The request's page shows its step (received, accepted, work done…) and its history; you may add a comment with
photos at any time. The bot tells you about every step and comment, and sends the outcome when the request is
closed. See [Requests](guide/requests.md).

## Signatures {#signatures}

When the community asks you to sign a document with your qualified electronic signature (Diia.Signature or
another КЕП), the bot sends a link and **Signatures** in the cabinet shows it. Sign it right on the page with your
[key file](guide/signatures.md#key-file), which never leaves your device. Or download the PDF, sign it, for example in Diia, and
upload the file you get. The system checks it and tells you the result in the bot. See
[Documents for signature](guide/signatures.md#signing).

## General meetings {#meetings}

When the community votes at a general meeting, **Meetings** in the cabinet has the questions, the draft decisions and the files. If
your ownership is confirmed, or you hold a power of attorney, you vote there: answer every question, look through the finished
voting sheet and sign it, as in **Signatures**. The vote counts once the signature is checked. The bot invites you and reminds you
before the end.

Prefer paper? Download **Sheet to print**, fill it in by hand and give it to the board. Who sees how you voted, and how to
change a vote, is in [Voting in the cabinet](guide/meetings.md#cabinet).

## Documents {#documents}

**Documents** in the cabinet has the community's papers: the charter, budgets, reports, forms. Tap one to open it; Word and Excel files are
downloaded. Papers for everyone are also at `/documents` on the site, with no sign-in. If a link to a document asks you to sign in, it opens
right after. See [Documents](guide/documents.md).

## A module's pages {#module-pages}

A module of your community may have pages of its own, for example the board's decisions for its members. You see such a
page in the cabinet menu, and as its own command in the bot's menu, only if one of your roles allows it. Its buttons and forms work
the same way everywhere; a form opened from the bot opens inside Telegram.

## My penalties {#penalties}

**My penalties** lists penalties from the house chats with their reason and end. If you think one is
unfair, write why under **Appeal** (up to 1000 characters): within 14 days, or at any time while it
is in force, once per penalty. The bot's notice has an **Appeal** button too. The admins answer, and
the bot sends you their decision.

## Profile {#profile}

**Profile** (the row with your name at the bottom of the cabinet, or the account menu) shows your name, phone,
Telegram and language. To change them, ask an admin. Below are **My data and consents** and **API tokens**.

## My data and consents {#my-data}

**My data and consents** (on your Profile page) shows what the community keeps about you, for what,
and the consents you gave, with their texts. There you can:

- give a consent the community asks for, or agree to a changed text;
- **Withdraw** an optional consent;
- **Download my data**: everything the community keeps about you, as a file.

`/privacy` in the bot shows the same.

## API tokens {#api-tokens}

**API tokens** (on your Profile page) let your own system, such as Home Assistant, read the house's
data that you see in the cabinet and follow the events modules open to residents (the power state,
say). A token cannot change anything.

- **New token**: give it a name ("Home Assistant") and, if you like, a date it stops working. The
  token is shown once: copy it into your system. If it is lost, revoke it and make another.
- Your system sends it as `Authorization: Bearer <token>` to:
  - `GET /api/v1/ext/data`: every item you may read;
  - `GET /api/v1/ext/data/<key>`: one item, with an `ETag` (send it back as `If-None-Match` and an
    unchanged item is answered `304`);
  - `GET /api/v1/ext/events?topics=<topic>,…`: a stream of module events (Server-Sent Events); without
    `topics`, every topic open to residents.
- At most 60 requests a minute per token and 3 open streams; past that the answer is `429` with
  `Retry-After`.
- Only residents get tokens, and at most five at a time. A token stops working when it is revoked,
  when its date passes, or when your account is turned off or you stop being a resident.
