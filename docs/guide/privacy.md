# Personal data and consents

Homelander keeps what a community needs about its people: names, phones, premises, money records,
property papers. **Security and maintenance → Personal data** sets the rules for it: on what basis each kind of data
is processed, when people are asked to agree, how long data is kept after they withdraw, and the
texts they agree to. Nothing here is legal advice: check the rules with a lawyer of your country.

## Rules, not code

Every module says what it processes and why (a *purpose*, such as "money records of a project" or
"showing a flat's answer in an open vote"). Purposes fall into categories: membership, proving rights,
finance, shown to other residents, chat moderation, security, transfer. A rule is set per category and, where one
purpose needs something else, per purpose:

| Setting | What it does |
|---|---|
| **Basis** | Consent, or another basis your law allows (contract, legal obligation, legitimate interest). Only consent asks the person. |
| **When to ask** | At registration, or at the first use (the first contribution, the first property paper). |
| **Minimum age**, **renewal**, **expiry** | Who may agree on their own, whether a changed text asks again, and after how long a consent ends. |
| **On withdrawal** and **retention** | Delete, anonymize, or keep for an obligation, and after how many days. |

The country is only a template. **Fill: …** puts a country pack's rules and texts into a draft;
you change what your community needs and **Publish**. Until an admin publishes their own rules, the
built-in pack applies. Every rule set and text has a version, and every consent keeps the text it was
given to and a copy of the rule in force.

## Who the controller is

The texts name the **data controller**: whoever decides which data is processed and why, and answers
for it. Only a legal or a natural person can be one, so choose:

- **Legal person**: an HOA, a cooperative or a managing company. Give its registered name and, if it
  has one, its registration number.
- **Natural person (or several)**: the site's admins, when the community is an informal group of
  neighbours that is not registered. Give their names; several people are separated with commas.

People whose data is processed are *data subjects*: they keep their rights, but they are not the
controller. List under **Who processes the data on the controller's behalf** the *processors*:
hosting, backup storage, AI services. The policy names them. Telegram is a separate controller of
your chats with the bot, and the policy already says so.

Until you name a controller, the texts say "the administrators of this site", and the rules cannot
be published. Changing the controller is a material change: tick it when you publish, so people
agree again.

## Where people are asked

- **Registration**: the consent to be a member of the community, with a link to the policy.
- **Projects**: before the first contribution, and before a name is shown in a team or an open
  collection. Without consent the person is counted but not named.
- **Property**: before the first paper is sent for checking. A power of attorney also asks the
  representative to confirm they may give the owner's data.
- **Property papers an admin uploads for someone else**: the admin ticks the same confirmation (see
  [Property → Adding records](./property.md#adding-records)). It is not the person's consent: the
  person sees it under **My data and consents** and can still withdraw their own.
- **Open polls**: the cabinet warns that the flat's answer is shown; when the rules ask consent for
  it, the vote counts once it is given.
- **Chats**: `/rules` answers with a link to the policy, since moderation processes data.

**People from outside** (someone who calls a car's or a pet's owner or rings a flat by a QR code, a guest with a pass) are not members and are
asked for no consent text. Before they share their phone the bot says who will see it and when it is erased: 30 days after
their last [call](vehicles.md#qr), also [about a pet](pets.md#qr), or [ring](doorbell.md#limits), or after their last [pass](people.md#guest-passes) ends. Admins
see how many rings and calls there were, not who visited whom.

Paper consents are recorded on the person's card, section **Consents**.

## When a text changes

When you publish a new edition, each rule's **renewal** setting decides who must agree again: only
for an edition you mark as a **material change** (the default), or for every new version of the text.
People who agreed to the old text then:

- get the new text from the bot right away, with an **I agree** button (one message per purpose);
- see a reminder on the cabinet home page and "Text changed" on **My data and consents**;
- are asked again the next time they do something that needs that consent.

Nothing is blocked meanwhile, but data that needs the consent (a name in a team or an open
collection, say) is not shown until they agree. The admin **Overview** shows how many people still
have to agree and how many of them the bot can reach. **Remind again** sends the new texts once more,
at most once in 12 hours; ask the people the bot can't reach in person or on paper.

## What people can do

**My data and consents** in the cabinet, and `/privacy` in the bot, show every purpose with its text
and state. A person can withdraw an optional consent and download everything the community keeps
about them as a file. A withdrawn or expired consent is handled after the rule's retention:
contributions are anonymized, property scans deleted (S3 copies too).

When someone withdraws a consent the community can't serve them without (membership and the other
non-optional purposes), or it expires, the admins hear about it at once in the bot (who gets it is
set in [Settings → Notifications](chats.md#notifications)): the person, the consent and what
happens to the data. Until the account is disabled or the person agrees again, the admin
**Overview** lists them with a link to their **Consents** tab. The system deactivates nobody by
itself: the admins decide, and the retention rule still applies.

A person who moved out can ask to have their data deleted (**My data and consents → Delete my data**); an admin
erases it or declines on the person's card. See [When someone moves out](people.md#moved-out).

## Transfers

The rules page shows the S3 storage backups are copied to (host and region). If it is in another
country, check the **Backups** rule in the **Transfer** category. AI agents connected through
[MCP](../mcp.md) see no residents' names or phones.
