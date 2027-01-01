# Pets: design

Approved by the owner on 2027-01-01 ("build it, without AI for now").

## Why

A dog ran around the house and nobody knew whose it was. The module has one job: to reach the owner fast, with everything
staying inside the community.

## Approaches

1. **Extend Vehicles** with a "kind" field. Rejected: a plate is public and unique per car, a pet has neither; the calls
   differ (a place instead of a reason, a photo instead of a plate).
2. **A module built by the community** (JavaScript). Rejected: it can't hand out codes, read a stranger's phone or show a camera.
3. **A core module on the same mechanism as the cars' QR codes** (picked): same `/c/<code>` address, same bot dialog with a
   mandatory phone, same register of outsiders, same answer buttons.

## What it does

- Module `pets`, **off by default**. A resident keeps up to 10 pets: kind (dog, cat, other), one description ("Lara, a red
  dachshund"; no separate name field) and a photo if they like. Neighbours never see the list; holders of `pets.manage` do.
- **Own code.** `/c/<code>`, saved as a round tag or a bare PNG/SVG. An outsider opens the bot, shares their phone, writes
  where the animal is or sends a location; the owner gets a call at once. Per pet, the owner may show their phone on the
  code's page, for a finder without Telegram (off by default).
- **A tag the pet already has** (Animal ID and the like). An ordinary camera always opens that service's site; we can't
  change that. Scanned, photographed or typed inside Homelander, the code finds the owner here. We keep the short code, not
  the whole link: for `animal-id.net/s/<code>/…` it is the code printed by the QR. Look-alikes (A and 4, O and 0, I and 1,
  Cyrillic letters) match. Several people of one family may register one tag; each gets the call.
- **No tag.** "Found an animal" takes a photo and a note. Only people who registered a pet of that kind get it, privately,
  with "It's mine". Who found it stays hidden until then. If nobody answered in `waitMinutes`, the photo may go to the chats
  of a label; from then on every resident sees it in the cabinet and may say "It's mine". The finder can close it.
- The finder never sees the owner's data until the owner sends their number.

## Rules

- Settings: `qrCalls` (default on), `personPerDay` 5, `waitMinutes` 15, `callHours` 24, `announceLabelId` 0. At most 10
  calls from outside a day reach one pet; 20 code lookups an hour per person; two spam marks a day stop a caller.
- Consent purpose `pets.registry`: withdrawing it deletes the pets and their photos. Calls are kept 90 days (with photos),
  an outsider's data 30 days after their last call. Personal export, merging and erasing accounts cover pets.
- MCP: `pets_stats` (numbers only), the settings through `module_settings_*`.

## Not in it

Vaccinations, vet passports, the state register, recognising animals by photo (may come later, with a model that runs
locally and only sorts the candidates).
