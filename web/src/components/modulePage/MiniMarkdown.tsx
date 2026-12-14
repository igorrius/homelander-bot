import { Anchor } from '@mantine/core'
import { Fragment, type ReactNode } from 'react'

// The Markdown subset a module page's text may use: **bold**, _italic_, [link](https://…) and line breaks. Anything
// else stays plain text; nothing is read as HTML.
const token = /\*\*([^*\n]+)\*\*|(^|[\s(])_([^_\n]+)_|\[([^\]\n]+)\]\(([^)\s]+)\)/g

function inline(line: string, key: string): ReactNode[] {
  const out: ReactNode[] = []
  let last = 0
  let i = 0
  for (const m of line.matchAll(token)) {
    const at = m.index ?? 0
    if (at > last) out.push(line.slice(last, at))
    const k = `${key}.${i++}`
    if (m[1] !== undefined) out.push(<b key={k}>{m[1]}</b>)
    else if (m[3] !== undefined) out.push(<Fragment key={k}>{m[2]}<i>{m[3]}</i></Fragment>)
    else if (m[5].startsWith('https://')) out.push(<Anchor key={k} href={m[5]} target="_blank" rel="noopener noreferrer">{m[4]}</Anchor>)
    else out.push(m[4])
    last = at + m[0].length
  }
  if (last < line.length) out.push(line.slice(last))
  return out
}

export function MiniMarkdown({ text }: { text: string }) {
  const lines = text.split('\n')
  return (
    <>
      {lines.map((l, i) => (
        <Fragment key={i}>
          {inline(l, String(i))}
          {i < lines.length - 1 && <br />}
        </Fragment>
      ))}
    </>
  )
}
