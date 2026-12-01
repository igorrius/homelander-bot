import { describe, expect, it } from 'vitest'
import { pickLines } from './csvLines'

const bytes = async (b: Blob) => new Uint8Array(await b.arrayBuffer())

describe('pickLines', () => {
  it('keeps the header and the chosen lines, byte for byte', async () => {
    // "Будинок" in windows-1251, CRLF line ends: the bytes must not be decoded.
    const header = [0xc1, 0xf3, 0xe4, 0xe8, 0xed, 0xee, 0xea, 0x3b, 0x4e, 0x0d, 0x0a]
    const line2 = [0x41, 0x3b, 0x31, 0x0d, 0x0a]
    const line3 = [0x41, 0x3b, 0x32, 0x0d, 0x0a]
    const line4 = [0x41, 0x3b, 0x33]
    const file = new Blob([new Uint8Array([...header, ...line2, ...line3, ...line4])])
    expect(await bytes(await pickLines(file, [3, 4]))).toEqual(new Uint8Array([...header, ...line3, ...line4, 0x0d, 0x0a]))
  })

  it('works with plain LF and a BOM', async () => {
    const enc = (t: string) => new TextEncoder().encode(t)
    const file = new Blob([new Uint8Array([0xef, 0xbb, 0xbf]), enc('house,number\nA,1\nA,2\n')])
    expect(await bytes(await pickLines(file, [2]))).toEqual(new Uint8Array([0xef, 0xbb, 0xbf, ...enc('house,number\nA,1\n')]))
  })
})
