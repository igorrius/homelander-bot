import type { DrawnSign } from './signTemplate'

/** The tag's width in millimetres: the code is then 17 mm, which phones read at arm's length. */
const size = 32

/** A round tag to engrave or print: the cut line, a hole for the ring and the code, all in black. The QR is an <svg> as drawn on the page. */
export function petTag(qr: SVGSVGElement): DrawnSign {
  const code = qr.cloneNode(true) as SVGSVGElement
  for (const [k, v] of Object.entries({ x: 70, y: 76, width: 160, height: 160 })) code.setAttribute(k, String(v))
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${size}mm" height="${size}mm" viewBox="0 0 300 300">`
    + '<circle cx="150" cy="150" r="148" fill="#fff" stroke="#000" stroke-width="2"/>'
    + '<circle cx="150" cy="34" r="17" fill="#fff" stroke="#000" stroke-width="2"/>'
    + `${new XMLSerializer().serializeToString(code)}</svg>`
  return { svg, w: size, h: size }
}
