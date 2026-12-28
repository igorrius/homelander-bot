import { describe, expect, it } from 'vitest'
import { fillSign, pdfOf, signSize, type Measure } from './signTemplate'

// Every character is half its size wide.
const measure: Measure = (text, _f, _w, size) => [...text].length * size * 0.5
const fill = { values: { word: 'Секція', number: '1207', house: '', call: 'Подзвонити у квартиру' }, modules: ['101', '010', '111'] }
const doc = (inner: string) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 170">${inner}</svg>`

describe('fillSign', () => {
  it('puts the words in, in capitals where asked, and escapes them', () => {
    const s = fillSign(doc('<text data-upper="">{{word}} {{number}}</text><text>{{call}}</text>'), { ...fill, values: { ...fill.values, call: '<b>&' } }, measure)
    expect([...s.querySelectorAll('text')].map((x) => x.textContent)).toEqual(['СЕКЦІЯ 1207', '<b>&'])
    expect(s.querySelector('b')).toBeNull()
    expect(signSize(s)).toEqual({ w: 120, h: 170 })
  })

  it('keeps parts by whether a word is there', () => {
    const s = fillSign(doc('<g id="a" data-if="number"/><g id="b" data-if="!number"/><g id="c" data-if="house"/><g id="d" data-if="!house"/>'), fill, measure)
    expect([...s.querySelectorAll('g')].map((x) => x.id)).toEqual(['a', 'd'])
  })

  it('shrinks a text to its width and leaves a short one alone', () => {
    const s = fillSign(doc('<text y="50" font-size="40" data-fit="40">{{number}}</text><text y="50" font-size="10" data-fit="40">{{number}}</text>'), fill, measure)
    const [long, short] = s.querySelectorAll('text')
    expect(Number(long.getAttribute('font-size'))).toBe(20)
    expect(Number(long.getAttribute('y'))).toBeLessThan(50)
    expect(short.getAttribute('font-size')).toBe('10')
  })

  it('wraps a text into lines', () => {
    const s = fillSign(doc('<text x="5" font-size="2" data-wrap="12" data-leading="3">{{call}}</text>'), fill, measure)
    expect([...s.querySelectorAll('tspan')].map((x) => [x.textContent, x.getAttribute('dy')])).toEqual([['Подзвонити у', null], ['квартиру', '3']])
  })

  it('draws the code inside its square with the empty edge scanners need', () => {
    const s = fillSign(doc('<rect data-qr="" x="10" y="20" width="22" height="22" fill="#112233"/>'), fill, measure)
    const p = s.querySelector('path')
    expect(p?.getAttribute('fill')).toBe('#112233')
    // 3 modules and 4 empty ones on each side: 2 mm each; the first dark one is at 10 + 4 × 2.
    expect(p?.getAttribute('d')).toMatch(/^M18 28h2v2h-2z/)
    expect(s.querySelector('rect')).toBeNull()
  })

  it('draws a number with the design\'s own digits, or as text when one is missing', () => {
    const digits = ['1', '2', '0'].map((c) => `<symbol id="glyph-${c}" viewBox="0 0 10 20"/>`).join('')
    const group = '<g data-glyphs="{{number}}" data-box="0 0 100 20"><text>{{number}}</text></g>'
    expect(fillSign(doc(`<defs>${digits}</defs>${group}`), fill, measure).querySelector('g text')?.textContent).toBe('1207')
    const s = fillSign(doc(`<defs>${digits}<symbol id="glyph-7" viewBox="0 0 10 20"/></defs>${group}`), fill, measure)
    expect([...s.querySelectorAll('g use')].map((u) => [u.getAttribute('href'), u.getAttribute('x')]))
      .toEqual([['#glyph-1', '30'], ['#glyph-2', '40'], ['#glyph-0', '50'], ['#glyph-7', '60']])
  })
})

describe('pdfOf', () => {
  it('makes one page of the real size whose table points at its objects', async () => {
    const text = await pdfOf(new TextEncoder().encode('JPEG'), 10, 20, 254, 127).text()
    expect(text).toContain('/MediaBox[0 0 720 360]')
    const offsets = [...text.matchAll(/^(\d{10}) 00000 n/gm)].map((m) => Number(m[1]))
    expect(offsets).toHaveLength(5)
    offsets.forEach((o, i) => expect(text.slice(o, o + 7)).toBe(`${i + 1} 0 obj`))
    expect(text.slice(Number(/startxref\n(\d+)/.exec(text)?.[1])).startsWith('xref')).toBe(true)
  })
})
