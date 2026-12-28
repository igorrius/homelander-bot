# How to design a printed sign

A sign is a sticker or a plate with a QR code: a large one at an entrance, a house or a gate (kind `entrance`), or a small one on a flat's own door in place of its number (kind `flat`). A visitor scans it, shares their phone with the bot and rings the flat.

A design is one SVG file with placeholders. Homelander puts the place's words and its code in, so **one design serves every entrance or every flat**: never draw a particular number or a code yourself. The shipped designs (`enamel`, `embroidery`, `graphic`, `artdeco`) are made the same way: read one with `sign_template_get` and start from it.

## Process

1. Ask the admin which house the sign is for, where it hangs, its size, and what the house looks like: colours, materials, the style of the building, a logo. A photo of the door helps.
2. Draw the SVG and look at it yourself if you can (put sample words and any QR code in).
3. Save it with `sign_template_save`. The answer says exactly what is wrong if a rule below is broken.
4. Give the admin the `admin_url`: they see the design there with a sample, and can turn it off. Residents see an enabled design of kind `flat` at once.

## Format

- The root is `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 W H">`. **One unit is one millimetre** on paper, 40 to 1000 each way. The shipped sizes are 240 × 170 (entrance) and 120 × 170 (flat). People may print it larger or smaller.
- Up to 512 KB. Elements: `g defs symbol use path rect circle ellipse line polyline polygon text tspan linearGradient radialGradient stop clipPath mask pattern image title desc`. No `<style>`, scripts, filters, foreign objects or links to other files; put styles in attributes (`fill="#1d3f8f"`). An `<image>` carries its picture inside as `data:image/png;base64,…` (jpeg and webp too).
- Give every `id` a name of its own; refer to it with `url(#id)` or `href="#id"`.

## The words

| Placeholder | What it becomes | Example |
| --- | --- | --- |
| `{{word}}` | the kind of place, or its whole name when it has no number | Entrance, Section, Apartment |
| `{{number}}` | its number; empty for a place without one | 4, 128, 12А |
| `{{house}}` | the house's name; empty at a gate of several houses | Main Street 7 |
| `{{call}}` | the call to action: to ring, or, at a code that only opens, the name of its action | Ring an apartment |
| `{{step1}}` `{{step2}}` `{{step3}}` | what to do, in order (the third only makes sense at an entrance) | Scan the code |

They come in the language the person prints in, so use them rather than your own words; words you type stay as they are in every language. A design of kind `flat` must show `{{number}}`.

Attributes on `<text>`:

- `data-fit="W"`: the text shrinks to be at most W mm wide. **Use it on every text with a placeholder**: a number may have 1 to 6 characters, a name up to 60.
- `data-wrap="W"`: the text breaks into lines of at most W mm; `data-leading="6.8"` is the step between lines, mm.
- `data-upper=""`: capital letters.

Fonts that are built in and print the same everywhere, Latin and Cyrillic: `Oswald` (700), `Rubik` (700), `Unbounded` (800), `Playfair Display` (800). Set `font-family` and that `font-weight`. Any other font depends on the device: turn such letters into paths.

On any element, `data-if="number"` keeps it only when the place has a number, `data-if="!number"` only when it has none. `data-if="opens"` keeps it only at a code that opens (a barrier) and rings no apartment, `data-if="!opens"` at every other: the shipped designs draw a key or a bell this way where there is no number.

## Digits of your own

To draw digits as pictures (embroidery, stencils), define each as `<symbol id="glyph-4" viewBox="0 0 w h">` and put `<g data-glyphs="{{number}}" data-box="x y w h" data-gap="2">` where they go: they are scaled to fit the box and centred. Keep a `<text>` inside that `<g>`: it is used when a character has no symbol (a letter in "12А").

## The code

Exactly one `<rect data-qr="" x="" y="" width="" height="" fill="#rrggbb">`: a square of at least 25 mm (45 mm or more at an entrance), whose `fill` is the colour of the code. The empty margin that scanners need is inside the square.

- The code's colour is dark, what lies under it is plain and light: draw a white or cream rect behind it. A light code on a dark background does not scan on many phones.
- Nothing may cover the square: no logo in the middle, no pattern under it.

## Example

```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 170">
  <rect width="120" height="170" rx="8" fill="#1d3f8f"/>
  <text x="60" y="22" text-anchor="middle" font-family="Oswald" font-weight="700" font-size="10" fill="#ffffff" data-upper="" data-fit="100">{{word}}</text>
  <text x="60" y="82" text-anchor="middle" font-family="Oswald" font-weight="700" font-size="62" fill="#ffffff" data-fit="100">{{number}}</text>
  <rect x="35" y="94" width="50" height="50" rx="3" fill="#ffffff"/>
  <rect data-qr="" x="36" y="95" width="48" height="48" fill="#111111"/>
  <text x="60" y="158" text-anchor="middle" font-family="Rubik" font-weight="700" font-size="7" fill="#ffffff" data-fit="100">{{call}}</text>
</svg>
```

## The bare code

An admin who prints with a design program needs only the code: `doorbell_point_list` returns each shared place's link and its code as SVG. The codes of flats' own doors belong to their residents: they download them in the cabinet.
