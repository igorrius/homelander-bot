# Personal data and consents

Homelander keeps what a community needs about its people: names, phones, premises, money records,
property papers. **Settings → Personal data** sets the rules for it: on what basis each kind of data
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

## Where people are asked

- **Registration**: the consent to be a member of the community, with a link to the policy.
- **Projects**: before the first contribution, and before a name is shown in a team or an open
  collection. Without consent the person is counted but not named.
- **Property**: before the first paper is sent for checking. A power of attorney also asks the
  representative to confirm they may give the owner's data.
- **Open polls**: the cabinet warns that the flat's answer is shown; when the rules ask consent for
  it, the vote counts once it is given.
- **Chats**: `/rules` answers with a link to the policy, since moderation processes data.

Paper consents are recorded on the person's card, tab **Consents**.

## What people can do

**My data and consents** in the cabinet, and `/privacy` in the bot, show every purpose with its text
and state. A person can withdraw an optional consent and download everything the community keeps
about them as a file. A withdrawn or expired consent is handled after the rule's retention:
contributions are anonymized, property scans deleted (S3 copies too).

## Transfers

The rules page shows the S3 storage backups are copied to (host and region). If it is in another
country, check the **Backups** rule in the **Transfer** category. AI agents connected through
[MCP](../mcp.md) see no residents' names or phones.
