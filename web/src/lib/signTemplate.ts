import oswaldCyrillic from '@fontsource/oswald/files/oswald-cyrillic-700-normal.woff2?url'
import oswaldLatin from '@fontsource/oswald/files/oswald-latin-700-normal.woff2?url'
import playfairCyrillic from '@fontsource/playfair-display/files/playfair-display-cyrillic-800-normal.woff2?url'
import playfairLatin from '@fontsource/playfair-display/files/playfair-display-latin-800-normal.woff2?url'
import rubikCyrillic from '@fontsource/rubik/files/rubik-cyrillic-700-normal.woff2?url'
import rubikLatin from '@fontsource/rubik/files/rubik-latin-700-normal.woff2?url'
import unboundedCyrillic from '@fontsource/unbounded/files/unbounded-cyrillic-800-normal.woff2?url'
import unboundedLatin from '@fontsource/unbounded/files/unbounded-latin-800-normal.woff2?url'

/**
 * Draws a printed sign from its template: an SVG in millimetres whose placeholders become words, whose data-qr square
 * becomes the code, and whose data-fit texts shrink to their width. The format is described in
 * internal/mcpserver/sign_guide.md. The result carries its fonts inside, so it looks the same wherever it is opened.
 */

const ns = 'http://www.w3.org/2000/svg'

/** What fills a template: the words by placeholder, and the code's modules row by row ("1": dark). */
export interface SignFill {
  values: Record<string, string>
  modules: readonly string[]
}

/** The width of a text in the template's units. */
export type Measure = (text: string, family: string, weight: string, size: number) => number

/** A template that is only the code, for a sign of one's own. */
export const bareSign = `<svg xmlns="${ns}" viewBox="0 0 80 80"><rect width="80" height="80" fill="#ffffff"/><rect data-qr="" width="80" height="80" fill="#000000"/></svg>`

const num = (el: Element, name: string) => Number(el.getAttribute(name)) || 0
const round = (n: number) => String(Math.round(n * 1000) / 1000)

function fillWords(root: Element, values: Record<string, string>) {
  const put = (s: string) => s.replace(/\{\{(\w+)\}\}/g, (_, k: string) => values[k] ?? '')
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT)
  while (walk.nextNode()) {
    const n = walk.currentNode
    if (!n.nodeValue?.includes('{{')) continue
    const upper = n.parentElement?.closest('[data-upper]')
    n.nodeValue = upper ? put(n.nodeValue).toLocaleUpperCase() : put(n.nodeValue)
  }
  for (const el of root.querySelectorAll('[data-glyphs]')) el.setAttribute('data-glyphs', put(el.getAttribute('data-glyphs') ?? ''))
}

/** The four empty modules around the code that scanners need are part of the square. */
function drawCode(rect: Element, modules: readonly string[]) {
  const m = num(rect, 'width') / (modules.length + 8)
  let d = ''
  modules.forEach((row, r) => {
    for (const run of row.matchAll(/1+/g)) {
      const w = round(run[0].length * m)
      d += `M${round(num(rect, 'x') + (run.index + 4) * m)} ${round(num(rect, 'y') + (r + 4) * m)}h${w}v${round(m)}h-${w}z`
    }
  })
  const path = document.createElementNS(ns, 'path')
  path.setAttribute('d', d)
  path.setAttribute('fill', rect.getAttribute('fill') ?? '#000000')
  path.setAttribute('shape-rendering', 'crispEdges')
  rect.replaceWith(path)
}

/** Draws a word from the template's own characters (symbols glyph-<character>); false when one is missing. */
function drawGlyphs(root: Element, g: Element) {
  const symbols = [...(g.getAttribute('data-glyphs') ?? '')].map((c) => [...root.querySelectorAll('symbol')].find((s) => s.id === `glyph-${c}`))
  if (symbols.length === 0) return
  const sizes: [number, number][] = []
  for (const s of symbols) {
    const [, , w, h] = (s?.getAttribute('viewBox') ?? '').split(/[\s,]+/).map(Number)
    if (!(w > 0 && h > 0)) return
    sizes.push([w, h])
  }
  const [bx, by, bw, bh] = (g.getAttribute('data-box') ?? '').split(/[\s,]+/).map(Number)
  if (!(bw > 0 && bh > 0)) return
  const gap = num(g, 'data-gap')
  const width = sizes.reduce((sum, [w]) => sum + w, gap * (sizes.length - 1))
  const height = Math.max(...sizes.map(([, h]) => h))
  const k = Math.min(bw / width, bh / height)
  let x = bx + (bw - width * k) / 2
  const y = by + (bh - height * k) / 2
  g.replaceChildren(...symbols.map((s, i) => {
    const use = document.createElementNS(ns, 'use')
    const [w, h] = sizes[i]
    use.setAttribute('href', `#${s!.id}`)
    for (const [name, v] of Object.entries({ x, y, width: w * k, height: h * k })) use.setAttribute(name, round(v))
    x += (w + gap) * k
    return use
  }))
}

const inherited = (el: Element, name: string) => el.closest(`[${name}]`)?.getAttribute(name) ?? ''

/** Makes a text narrower than its width by a smaller size, keeping its middle in place. */
function shrink(el: Element, width: number, limit: number) {
  if (width <= limit || width === 0) return
  const size = Number(inherited(el, 'font-size'))
  const next = (size * limit) / width
  el.setAttribute('font-size', round(next))
  el.setAttribute('y', round(num(el, 'y') - (size - next) * 0.36))
  if (el.hasAttribute('letter-spacing')) el.setAttribute('letter-spacing', round((num(el, 'letter-spacing') * limit) / width))
}

function fitText(el: Element, measure: Measure) {
  const family = inherited(el, 'font-family').replace(/["']/g, '').split(',')[0].trim()
  const text = (el.textContent ?? '').trim()
  const wide = (s: string) => measure(s, family, inherited(el, 'font-weight') || '400', Number(inherited(el, 'font-size')) || 16)
    + num(el, 'letter-spacing') * Math.max(0, [...s].length - 1)
  if (el.hasAttribute('data-fit')) {
    shrink(el, wide(text), num(el, 'data-fit'))
    return
  }
  const limit = num(el, 'data-wrap')
  const lines: string[] = []
  for (const word of text.split(/\s+/)) {
    const joined = lines.length ? `${lines[lines.length - 1]} ${word}` : word
    if (lines.length && wide(joined) <= limit) lines[lines.length - 1] = joined
    else lines.push(word)
  }
  shrink(el, Math.max(...lines.map(wide)), limit)
  el.replaceChildren(...lines.map((line, i) => {
    const span = document.createElementNS(ns, 'tspan')
    span.setAttribute('x', el.getAttribute('x') ?? '0')
    if (i > 0) span.setAttribute('dy', el.getAttribute('data-leading') ?? '1.2em')
    span.textContent = line
    return span
  }))
}

/** Fills a template. The result is a picture without fonts: see signSvg. */
export function fillSign(svg: string, { values, modules }: SignFill, measure: Measure): SVGSVGElement {
  const doc = new DOMParser().parseFromString(svg, 'image/svg+xml')
  const root = document.importNode(doc.documentElement, true)
  if (root.nodeName !== 'svg') throw new Error('not an SVG')
  for (const el of root.querySelectorAll('[data-if]')) {
    const cond = el.getAttribute('data-if') ?? ''
    const has = !!values[cond.replace('!', '')]
    if (has === cond.startsWith('!')) el.remove()
  }
  fillWords(root, values)
  for (const el of root.querySelectorAll('rect[data-qr]')) drawCode(el, modules)
  for (const el of root.querySelectorAll('[data-glyphs]')) drawGlyphs(root, el)
  for (const el of root.querySelectorAll('text[data-fit], text[data-wrap]')) fitText(el, measure)
  return root as unknown as SVGSVGElement
}

/** The size of a sign on paper, mm. */
export function signSize(svg: SVGSVGElement): { w: number; h: number } {
  const [, , w, h] = (svg.getAttribute('viewBox') ?? '').split(/[\s,]+/).map(Number)
  return { w, h }
}

const cyrillic = 'U+0301, U+0400-045F, U+0490-0491, U+04B0-04B1, U+2116'
const latin = 'U+0000-00FF, U+0131, U+0152-0153, U+02BC, U+2000-206F'

/** The fonts a template may name. Any other name falls back to what the device has. */
export const signFonts: Record<string, { weight: number; files: readonly [url: string, range: string][] }> = {
  Oswald: { weight: 700, files: [[oswaldCyrillic, cyrillic], [oswaldLatin, latin]] },
  Rubik: { weight: 700, files: [[rubikCyrillic, cyrillic], [rubikLatin, latin]] },
  Unbounded: { weight: 800, files: [[unboundedCyrillic, cyrillic], [unboundedLatin, latin]] },
  'Playfair Display': { weight: 800, files: [[playfairCyrillic, cyrillic], [playfairLatin, latin]] },
}

const loaded = new Map<string, Promise<string>>()

function toDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(r.result as string)
    r.onerror = () => reject(r.error ?? new Error('unreadable'))
    r.readAsDataURL(blob)
  })
}

/** Loads a font for measuring and returns the CSS that puts it inside a picture. */
function loadFont(name: string): Promise<string> {
  let p = loaded.get(name)
  if (!p) {
    const { weight, files } = signFonts[name]
    p = Promise.all(files.map(async ([url, range]) => {
      const res = await fetch(url)
      if (!res.ok) throw new Error(`font ${name}: ${res.status}`)
      const data = await res.blob()
      const face = new FontFace(name, await data.arrayBuffer(), { weight: String(weight), unicodeRange: range })
      document.fonts.add(await face.load())
      const inside = await toDataUrl(new Blob([data], { type: 'font/woff2' }))
      return `@font-face{font-family:"${name}";font-weight:${weight};src:url(${inside}) format("woff2");unicode-range:${range}}`
    })).then((css) => css.join(''))
    p.catch(() => loaded.delete(name))
    loaded.set(name, p)
  }
  return p
}

let pen: CanvasRenderingContext2D | null = null
const measureCanvas: Measure = (text, family, weight, size) => {
  pen ??= document.createElement('canvas').getContext('2d')
  if (!pen) return 0
  pen.font = `${weight} 100px "${family}", sans-serif`
  return (pen.measureText(text).width * size) / 100
}

/** A finished sign: the SVG file's text with its fonts inside, and its size on paper, mm. */
export interface DrawnSign {
  svg: string
  w: number
  h: number
}

/** Fills a template and puts the fonts it uses inside. */
export async function drawSign(template: string, fill: SignFill): Promise<DrawnSign> {
  const used = Object.keys(signFonts).filter((name) => template.includes(name))
  const css = (await Promise.all(used.map(loadFont))).join('')
  const root = fillSign(template, fill, measureCanvas)
  const style = document.createElementNS(ns, 'style')
  // Old-style figures would dance on a door.
  style.textContent = `${css}text{font-feature-settings:"lnum"}`
  root.prepend(style)
  const { w, h } = signSize(root)
  root.setAttribute('width', `${w}mm`)
  root.setAttribute('height', `${h}mm`)
  return { svg: new XMLSerializer().serializeToString(root), w, h }
}

export const svgBlob = (s: DrawnSign) => new Blob([s.svg], { type: 'image/svg+xml' })

/** The sign as an <img> source: the site's policy takes pictures only from itself and data links. */
export const signSrc = (s: DrawnSign) => `data:image/svg+xml;charset=utf-8,${encodeURIComponent(s.svg)}`

/** Phones refuse larger canvases (iOS: 16.7 million pixels). */
const maxPixels = 16_000_000

async function raster(s: DrawnSign, dpi: number, type: 'image/png' | 'image/jpeg'): Promise<{ blob: Blob; w: number; h: number }> {
  const k = Math.min(dpi / 25.4, Math.sqrt(maxPixels / (s.w * s.h)))
  const canvas = document.createElement('canvas')
  canvas.width = Math.floor(s.w * k)
  canvas.height = Math.floor(s.h * k)
  const ctx = canvas.getContext('2d')
  if (!ctx) throw new Error('no canvas')
  const img = new Image()
  img.src = signSrc(s)
  await img.decode()
  const draw = () => {
    if (type === 'image/jpeg') {
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
    } else ctx.clearRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(img, 0, 0, canvas.width, canvas.height)
  }
  draw()
  // Safari draws the first time without the fonts inside the picture.
  await new Promise((r) => setTimeout(r, 150))
  draw()
  const blob = await new Promise<Blob | null>((r) => canvas.toBlob(r, type, 0.95))
  if (!blob) throw new Error('no picture')
  return { blob, w: canvas.width, h: canvas.height }
}

/** The sign as a PNG at 300 dpi. */
export const signPng = async (s: DrawnSign) => (await raster(s, 300, 'image/png')).blob

/** The sign as a one-page PDF of its real size, at up to 400 dpi. */
export async function signPdf(s: DrawnSign): Promise<Blob> {
  const pic = await raster(s, 400, 'image/jpeg')
  return pdfOf(new Uint8Array(await pic.blob.arrayBuffer()), pic.w, pic.h, s.w, s.h)
}

/** One JPEG on one page of w × h mm. */
export function pdfOf(jpeg: Uint8Array<ArrayBuffer>, pxW: number, pxH: number, w: number, h: number): Blob {
  const pt = (mm: number) => round((mm * 72) / 25.4)
  const enc = new TextEncoder()
  const parts: Uint8Array<ArrayBuffer>[] = []
  const at: number[] = []
  let size = 0
  const add = (p: string | Uint8Array<ArrayBuffer>) => {
    const b = typeof p === 'string' ? enc.encode(p) : p
    parts.push(b)
    size += b.length
  }
  const object = (body: string, stream?: Uint8Array<ArrayBuffer>) => {
    at.push(size)
    add(`${at.length} 0 obj\n${body}\n`)
    if (stream) {
      add('stream\n')
      add(stream)
      add('\nendstream\n')
    }
    add('endobj\n')
  }
  const page = enc.encode(`q ${pt(w)} 0 0 ${pt(h)} 0 0 cm /I Do Q`)
  add('%PDF-1.4\n')
  object('<</Type/Catalog/Pages 2 0 R>>')
  object('<</Type/Pages/Kids[3 0 R]/Count 1>>')
  object(`<</Type/Page/Parent 2 0 R/MediaBox[0 0 ${pt(w)} ${pt(h)}]/Contents 4 0 R/Resources<</XObject<</I 5 0 R>>>>>>`)
  object(`<</Length ${page.length}>>`, page)
  object(`<</Type/XObject/Subtype/Image/Width ${pxW}/Height ${pxH}/ColorSpace/DeviceRGB/BitsPerComponent 8/Filter/DCTDecode/Length ${jpeg.length}>>`, jpeg)
  const start = size
  add(`xref\n0 ${at.length + 1}\n0000000000 65535 f \n${at.map((o) => `${String(o).padStart(10, '0')} 00000 n \n`).join('')}`)
  add(`trailer\n<</Size ${at.length + 1}/Root 1 0 R>>\nstartxref\n${start}\n%%EOF\n`)
  return new Blob(parts, { type: 'application/pdf' })
}
