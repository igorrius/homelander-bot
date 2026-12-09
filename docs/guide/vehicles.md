# Vehicles

The **Vehicles** module keeps residents' cars, so that an admin can find a car's owner by its
plate. Residents add their own cars in the cabinet; admins don't check them, but they see every car
and can fix or remove one. It is off by default; turn it on in **Settings → Modules**.

"Call the owner" from the bot and the cabinet is being built on top of this register
([epic #341](https://github.com/igorrius/homelander-bot/issues/341)).

## Plates {#plates}

A plate is shown as the resident typed it, and it is also kept in one form that every search
matches. That form doesn't depend on a country's format. It only removes what differs when two
people type the same plate:

- upper case, with no spaces, dashes, dots or other separators;
- Cyrillic and Greek letters that look like Latin ones (А В Е І К М Н О Р С Т У Х and their Greek
  twins) count as Latin, so `АА 1234 ВВ`, `aa-1234-bb` and `AA1234BB` are one plate;
- every other letter stays as it is: `MÜ` and `MU`, or `Š` and `S`, are different plates, and so
  are `O` and `0`.

A plate has 2 to 16 letters and digits. Several residents may register the same plate (a family
car); one person can't add the same plate twice, and has at most 10 cars.

## In the cabinet {#in-the-cabinet}

**My cars** lists the resident's cars with **Add a car**, **Edit** and **Remove**. Other
residents never see anyone's list. Where the community's
[personal data rules](privacy.md) ask for consent to the register, the first car asks for it.
Withdrawing that consent removes the person's cars once the rule's retention passes. The person's
data download includes their cars.

## In the panel {#in-the-panel}

**Community → Vehicles** lists every car with its owner, newest first. Type any part of a plate,
in any of the ways above, or the owner's name to find it. **Edit** fixes a plate or a name and
**Remove** deletes a car. The person card has a **Cars** tab with that person's cars. Every add,
change and removal is in the audit log.
