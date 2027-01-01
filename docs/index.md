---
layout: home

hero:
  name: Homelander
  text: A bot and a website for your house
  tagline: Knows who the residents are, keeps the community chats in order, and gives the house its own site and resident cabinet. Self-hosted, one container, one SQLite file.
  image:
    src: /favicon.svg
    alt: Homelander
  actions:
    - theme: brand
      text: Get started
      link: /getting-started
    - theme: alt
      text: Admin guide
      link: /guide/
    - theme: alt
      text: Presentation
      link: /presentation/
      target: _self
    - theme: alt
      text: GitHub
      link: https://github.com/igorrius/homelander-bot

features:
  - icon: 🪪
    title: Verified residents
    details: People register with their phone and apartment, right inside Telegram; an admin approves them, and the bot links their Telegram account. Logins are one-time codes in Telegram, no passwords. Personal data is used by consent, with a privacy policy made for you.
  - icon: 💬
    title: Chats and labels
    details: The bot keeps a list of the groups, forums and topics it is in. You hang labels on them and on people, and send to a label, not to a chat ID — its chats, topics and people all get the message. New chats start muted. Modules can let residents into a closed group and give them member tags.
  - icon: ⚖️
    title: Penalties and appeals
    details: Warn, mute, ban, kick or clean up with a reply command; cite the house rules by item number. Residents can appeal from the bot or the cabinet.
  - icon: 📰
    title: Feed, pages and the site
    details: Post news to chats by label, keep the house rules as numbered pages, and publish your own site — written by you or by an AI agent through MCP, under Homelander's header or in the whole window, fast and in light and dark.
  - icon: 🏠
    title: Resident cabinet
    details: An installable web app (PWA) where residents see their home, the feed, rules and their own penalties, in the languages your community uses.
  - icon: 🗳️
    title: Polls and projects
    details: Polls with one vote per flat, turnout and results in the chats. Advanced polls with several questions and conditions, one answer per flat or per person, in the same Polls section. Projects with stages, an optional collection and expenses, run by a team, with a live status message in the chats and the whole thing from the bot.
  - icon: 🛠
    title: Requests
    details: Residents report a leak or a broken lift with photos in the cabinet or the bot; a dispatcher files phone calls. Each category's team takes them on, the resident hears about every step, and admins draw the process in a visual editor, with approvals and deadlines. A stopped lift can open a request by itself.
  - icon: ✍️
    title: Documents and signatures
    details: Keep the charter, budgets and forms in one place, each for everyone, residents or admins. Or upload a PDF and choose who signs. People sign it with Diia.Signature or any qualified e-signature (КЕП), or right on the page with a key file, and the server checks every signature itself against Ukraine's trusted list.
  - icon: 🏛
    title: General meetings
    details: Co-owners vote with the weight of the area they own, on paper or in the cabinet with a qualified signature. The system prints the sheets, counts the votes, reminds those who haven't voted and prepares the minutes and reports.
  - icon: 🔔
    title: Doorbell and doors by QR code
    details: A visitor scans the sign at the entrance or the sticker on a flat's door and rings the flat through the bot. With a module for your lock or barrier, residents and the guests they expect open it by the same code.
  - icon: 🚗
    title: Cars, pets and "call the owner"
    details: Residents register their cars; when one blocks the way, anyone types its plate and every owner gets the call at once. A QR code under the windshield lets someone from outside call too. A found dog gets home the same way, by the code on its tag, or by a photo sent to those who have such a pet. A phone number is shared only when its owner taps.
  - icon: 🏢
    title: Premises register
    details: Houses, entrances and floors from a few rules, areas, owners with shares and documents an admin checks, owners imported from a spreadsheet, custom fields, and an export for an audit.
  - icon: 🎫
    title: Roles and guest passes
    details: Staff get only the rights their role gives, until a date if you like. A guest pass lets a visitor or a repair crew use chosen functions for a while, by a link or just by their phone number.
  - icon: 📊
    title: Reports
    details: A poll, a project, the register or who is in Homelander as a PDF, a card for the chats and the people on a label, and a CSV — entrances ranked, flats on a grid where the rules allow. Custom reports are made by your AI model through MCP.
  - icon: 🤖
    title: AI agents through MCP
    details: Connect Claude or ChatGPT to set up the housing stock from photos, run labels, chats, languages and settings, design the site and build reports. Risky changes become proposals an admin applies.
  - icon: 🧩
    title: Modules built by AI
    details: Describe what the building needs and the agent builds, tests and proposes a module. It runs in a sandbox with only what an admin approved, posts to the labels you choose and talks to devices through webhooks. A playbook collects recipes of modules communities have built.
  - icon: 🌐
    title: Your community's languages
    details: Ukrainian and English are built in. Turn off the one you don't need, or add any other language as a pack your AI agent translates.
  - icon: 🛟
    title: Easy to run and keep safe
    details: One Docker image for amd64 and arm64 (a Raspberry Pi will do), or Railway. Encrypted daily backups to disk, S3 or Telegram.
---

<div class="home-shots">

## See it

### The admin panel

![Admin panel: overview](/screenshots/en/admin-overview-light.webp){.shot .light-only}
![Admin panel: overview](/screenshots/en/admin-overview-dark.webp){.shot .dark-only}

### The resident cabinet

<div class="shots-row">

![The cabinet on a phone](/screenshots/en/cabinet-home-light.webp){.shot .phone .light-only}
![The cabinet on a phone](/screenshots/en/cabinet-home-dark.webp){.shot .phone .dark-only}

![My penalties with an appeal](/screenshots/en/cabinet-penalties-light.webp){.shot .phone .light-only}
![My penalties with an appeal](/screenshots/en/cabinet-penalties-dark.webp){.shot .phone .dark-only}

![The registration form](/screenshots/en/register-light.webp){.shot .phone .light-only}
![The registration form](/screenshots/en/register-dark.webp){.shot .phone .dark-only}

</div>

### A report card for the chats

![A poll report: turnout, the grid of flats by answer, the results](/screenshots/en/report-poll-card.webp){.shot .card}

</div>
