import { Box, Text } from '@mantine/core'
import { useElementSize } from '@mantine/hooks'
import { useState } from 'react'
import type { DayCount } from '../api/communityLife'
import { dayLabel, niceTop } from '../lib/dayChart'

const ink = 'var(--mantine-color-dimmed)'
const line = 'var(--mantine-color-default-border)'
const fill = 'var(--mantine-primary-color-filled)'

/**
 * Counts by day as a line that grows (total: how many there were by each day) or as columns (how many each day had).
 * Pointing at a day, or touching it, shows its number.
 */
export function DayChart({ days, kind, lang, label, height = 130, axis = true, tip }: {
  days: DayCount[]
  kind: 'line' | 'columns'
  lang: string
  /** What the chart shows, for screen readers. */
  label: string
  height?: number
  /** false: a small chart without the scale and the dates. */
  axis?: boolean
  /** The text of a pointed day. */
  tip: (d: DayCount) => string
}) {
  const { ref, width } = useElementSize()
  const [at, setAt] = useState<number | null>(null)
  const w = width || 440
  const top = niceTop(Math.max(...days.map((d) => d.n), 0))
  const left = axis ? 12 + String(top).length * 7 : 0
  const [right, up, down] = [axis ? 6 : 5, 8, axis ? 22 : 2]
  const base = height - down
  const step = (w - left - right) / Math.max(days.length, 1)
  const x = (i: number) => left + (i + 0.5) * step
  const y = (v: number) => up + (base - up) * (1 - v / top)
  const last = days.length - 1
  const shown = at !== null && at <= last ? at : null
  const col = Math.min(step - 2, 24)
  const pts = days.map((d, i) => `${x(i)},${y(d.n)}`).join(' ')
  return (
    <Box ref={ref} pos="relative" onPointerLeave={() => setAt(null)}>
      <svg width="100%" height={height} viewBox={`0 0 ${w} ${height}`} role="img" aria-label={label} style={{ display: 'block' }}>
        {(axis ? [0, top / 2, top] : [0]).map((v) => (
          <g key={v}>
            <line x1={left} x2={w - right} y1={y(v)} y2={y(v)} stroke={line} />
            {axis && <text x={left - 6} y={y(v) + 4} fontSize={11} textAnchor="end" fill={ink}>{v}</text>}
          </g>
        ))}
        {kind === 'line' ? (
          <>
            <polygon points={`${x(0)},${base} ${pts} ${x(last)},${base}`} fill={fill} opacity={0.1} />
            <polyline points={pts} fill="none" stroke={fill} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
            {days.length > 0 && <circle cx={x(shown ?? last)} cy={y(days[shown ?? last].n)} r={4.5} fill={fill} stroke="var(--mantine-color-body)" strokeWidth={2} />}
          </>
        ) : (
          days.map((d, i) => {
            const h = base - y(d.n)
            const r = Math.min(3, h, col / 2)
            return h > 0 && (
              <path key={d.day} fill={fill} opacity={shown === null || shown === i ? 1 : 0.5}
                d={`M${x(i) - col / 2},${base}v${r - h}q0,${-r} ${r},${-r}h${col - 2 * r}q${r},0 ${r},${r}v${h - r}z`} />
            )
          })
        )}
        {axis && days.length > 0 && <text x={left} y={height - 5} fontSize={11} fill={ink}>{dayLabel(days[0].day, lang)}</text>}
        {axis && days.length > 1 && <text x={w - right} y={height - 5} fontSize={11} textAnchor="end" fill={ink}>{dayLabel(days[last].day, lang)}</text>}
        {days.map((d, i) => (
          <rect key={d.day} x={left + i * step} width={step} y={0} height={base} fill="transparent" onPointerEnter={() => setAt(i)} onPointerDown={() => setAt(i)} />
        ))}
      </svg>
      {shown !== null && (
        <Text size="xs" px={6} py={2} pos="absolute" top={-6} role="status"
          style={{ pointerEvents: 'none', whiteSpace: 'nowrap', borderRadius: 'var(--mantine-radius-sm)', background: 'var(--mantine-color-body)',
            border: '1px solid var(--mantine-color-default-border)', ...(x(shown) > w / 2 ? { right: w - x(shown) + 8 } : { left: x(shown) + 8 }) }}>
          {tip(days[shown])}
        </Text>
      )}
    </Box>
  )
}
