/**
 * A copy of a CSV file with only its header (line 1) and the given lines, byte for byte: the
 * file's own encoding (UTF-8 or Windows Cyrillic) and line ends stay as they were, so the lines an
 * import skipped can be fixed and uploaded again. A line without an ending gets the file's own.
 */
export async function pickLines(file: Blob, lines: number[]): Promise<Blob> {
  const data = new Uint8Array(await file.arrayBuffer())
  const want = new Set([1, ...lines])
  const crlf = data.indexOf(0x0a) > 0 && data[data.indexOf(0x0a) - 1] === 0x0d
  const parts: Uint8Array[] = []
  let start = 0
  let n = 1
  while (start < data.length) {
    const nl = data.indexOf(0x0a, start)
    const end = nl < 0 ? data.length : nl + 1
    if (want.has(n)) {
      parts.push(data.subarray(start, end))
      if (nl < 0) parts.push(new Uint8Array(crlf ? [0x0d, 0x0a] : [0x0a]))
    }
    start = end
    n++
  }
  return new Blob(parts as BlobPart[], { type: 'text/csv' })
}

/** Hands a file to the browser to save. */
export function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
