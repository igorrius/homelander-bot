import { ActionIcon, Card, Chip, Drawer, Group, Popover, SegmentedControl, Stack, Text, Title } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconChevronLeft, IconChevronRight } from '@tabler/icons-react'
import { useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { premiseTypes, type Entrance, type House, type Premise, type PremiseType } from '../../../api/types'
import { entranceLabel, floorText, nextFreeNumber, premiseLabel } from '../../../lib/premises'
import { useModuleEnabled } from '../../../api/modules'
import { usePropertyStates } from '../../../api/property'
import { light, ownershipColor, registrationColor, strong, typeColor } from './colors'
import { EntranceHeader } from './EntranceHeader'
import classes from './FloorGrid.module.css'
import { PremiseEditor } from './PremiseEditor'
import { useCan } from '../../../lib/permissions'

type ColorBy = 'type' | 'registration' | 'ownership'

/** What the editor is open for: a premise, or a new one on a floor (key "+<floor>") of an entrance. */
interface Open {
  key: string
  premise?: Premise
  floor: number | null
  /** The entrance a new premise goes to (null: none). */
  entranceId: number | null
}

/** A column group of the grid: an entrance, or (entrance null) the premises without one. */
interface Column {
  key: string
  entrance: Entrance | null
}

/** Floors to draw, top first: every floor between the lowest and the highest of the premises
 * shown (one entrance shown alone ends at its own top floor) and one above, so "+" can start a
 * new floor. The ground floor 0 only when something is on it, so
 * a house with parking below has no empty "Цоколь" row. */
function floorsOf(house: House | null, premises: Premise[]): number[] {
  const known = premises.flatMap((p) => (p.floor === null ? [] : [p.floor]))
  if (!house) return [...new Set(known)].sort((a, b) => b - a)
  const low = Math.min(1, ...known)
  const high = Math.max(...known, 0) + 1
  const out: number[] = []
  for (let f = high; f >= low; f--) if (f !== 0 || known.includes(0)) out.push(f)
  return out
}

/** The width a cell takes in a floor row (see .cell in the CSS: 56px and a 4px gap), the padding
 * and line of a column group around its cells (.group), and the narrowest group, for its header. */
const cellStep = 60
const groupPad = 13
const groupMin = 112

function mostCommonType(ps: Premise[]): PremiseType {
  const n = new Map<PremiseType, number>()
  for (const p of ps) n.set(p.type, (n.get(p.type) ?? 0) + 1)
  return [...n.entries()].sort((a, b) => b[1] - a[1])[0]?.[0] ?? 'apartment'
}

/**
 * The floor grid ("шахматка") of one house, or of the community premises (house null).
 * Clicking a premise or "+" opens the editor anchored to that cell; on a phone it is a bottom sheet.
 * Colours are for admins only.
 */
export function FloorGrid({ house, premises, entrances = [], hasRules = false }: {
  house: House | null
  premises: Premise[]
  entrances?: Entrance[]
  /** The hand-made mark only means something next to rules ("Apply leaves it alone"). */
  hasRules?: boolean
}) {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const mayAdd = useCan('stock.manage') // a new premise
  const [colorBy, setColorBy] = useState<ColorBy>('type')
  const propertyOn = useModuleEnabled('property') === true
  const states = usePropertyStates(house ? house.id : 'common', propertyOn && colorBy === 'ownership')
  const [open, setOpen] = useState<Open | null>(null)
  const byFloor = useMemo(() => {
    const m = new Map<number | null, Premise[]>()
    for (const p of premises) m.set(p.floor, [...(m.get(p.floor) ?? []), p])
    return m
  }, [premises])

  // In a house with entrances, each floor row is split into the entrances' column groups, and one
  // more for the premises (with a floor) that are in none.
  const columns: Column[] | null = useMemo(() => {
    if (!house || entrances.length === 0) return null
    const out: Column[] = entrances.map((e) => ({ key: `e${e.id}`, entrance: e }))
    if (premises.some((p) => p.floor !== null && p.entranceId === null)) out.push({ key: 'none', entrance: null })
    return out
  }, [house, entrances, premises])
  // With two or more column groups, one can be shown alone: ?section=<entrance number> (or "none").
  const [params, setParams] = useSearchParams()
  const sectionParam = params.get('section')
  const sectionKey = (c: Column) => (c.entrance ? String(c.entrance.number) : 'none')
  const switchable = columns !== null && columns.length > 1
  const selected = switchable ? columns.find((c) => sectionKey(c) === sectionParam) ?? null : null
  const shown = useMemo(() => (selected ? [selected] : columns), [selected, columns])
  const floors = useMemo(() => selected
    ? floorsOf(house, premises.filter((p) => p.entranceId === (selected.entrance?.id ?? null)))
    : floorsOf(house, premises), [house, premises, selected])
  // The grid scrolls with the page: one vertical scroll, so the wheel never gets stuck inside it.
  // Only sideways it scrolls in a box of its own (bodyRef), and the bar on top (the section switcher
  // and the entrances' headers, with the sideways scrollbar under them) sticks under the app's
  // header while the floors pass under it. The headers' row (headRef) follows the floors sideways.
  const barRef = useRef<HTMLDivElement>(null)
  const headRef = useRef<HTMLDivElement>(null)
  const bodyRef = useRef<HTMLDivElement>(null)
  const chipsRef = useRef<HTMLDivElement>(null)
  const follow = (from: HTMLDivElement | null, to: HTMLDivElement | null) => {
    if (from && to && to.scrollLeft !== from.scrollLeft) to.scrollLeft = from.scrollLeft
  }
  /** The floor rows and where each is on the screen. */
  const rowsOf = (body: HTMLElement) => [...body.querySelectorAll<HTMLElement>('[data-floor]')].map((r) => {
    const rect = r.getBoundingClientRect()
    return { floor: Number(r.dataset.floor), top: rect.top, bottom: rect.bottom }
  })
  /** The screen line the floors pass under: the bottom of the sticky bar. */
  const barBottom = () => barRef.current?.getBoundingClientRect().bottom ?? 0
  // The floor at the top of the view when the section changes, to keep it there after the switch
  // (only when the floors are scrolled under the bar: above that, the page stays where it is).
  const keepFloor = useRef<number | null>(null)
  const pick = (c: Column | null) => {
    const body = bodyRef.current
    if (body) {
      const line = barBottom()
      const rows = rowsOf(body)
      keepFloor.current = rows.length > 0 && rows[0].top < line ? rows.find((r) => r.bottom > line + 1)?.floor ?? null : null
    }
    setParams((p) => {
      const next = new URLSearchParams(p)
      if (c) next.set('section', sectionKey(c))
      else next.delete('section')
      return next
    }, { replace: true })
  }
  useLayoutEffect(() => {
    // The chosen chip in view in the row of chips (it scrolls sideways on a phone).
    const chip = chipsRef.current?.querySelector<HTMLElement>('input:checked')?.closest<HTMLElement>('label')
    const chips = chipsRef.current
    if (chip && chips) {
      const c = chip.getBoundingClientRect()
      const r = chips.getBoundingClientRect()
      if (c.left < r.left || c.right > r.right) chips.scrollLeft += c.left - r.left - (r.width - c.width) / 2
    }
    const body = bodyRef.current
    const floor = keepFloor.current
    keepFloor.current = null
    if (!body) return
    body.scrollLeft = 0
    if (headRef.current) headRef.current.scrollLeft = 0
    if (floor === null) return
    const rows = rowsOf(body)
    // The same floor, or the nearest one below it when this section does not reach that high.
    const row = rows.find((r) => r.floor <= floor) ?? rows[rows.length - 1]
    if (row) window.scrollBy({ top: row.top - barBottom(), behavior: 'instant' })
  }, [sectionParam])
  // Each section's own top floor: in the whole-house view a lower section offers "+" only up to one
  // floor above its top, not on every floor of the tallest one.
  const tops = useMemo(() => {
    const out = new Map<number | null, number>()
    for (const p of premises) {
      if (p.floor === null) continue
      const id = p.entranceId ?? null
      out.set(id, Math.max(out.get(id) ?? p.floor, p.floor))
    }
    return out
  }, [premises])
  const addsAt = (f: number, c: Column) => {
    const top = tops.get(c.entrance?.id ?? null)
    return top === undefined || f <= top + 1
  }
  // Every column group is as wide as its fullest floor (and "+"), the same in the headers' row and
  // in each floor, so the headers line up with the floors although they scroll in a box of their own.
  const widths = useMemo(() => {
    const out = new Map<string, number>()
    if (!shown) return out
    for (const c of shown) {
      const id = c.entrance?.id ?? null
      let most = 0
      for (const f of floors) most = Math.max(most, (byFloor.get(f) ?? []).filter((p) => p.entranceId === id).length)
      out.set(c.key, Math.max(groupMin, groupPad + (most + 1) * cellStep))
    }
    return out
  }, [shown, floors, byFloor])
  const step = (d: 1 | -1) => {
    if (!columns) return
    const i = selected ? columns.indexOf(selected) : -1
    const next = columns[i + d]
    if (next) pick(next)
    else if (i + d < 0) pick(null)
  }
  const noFloor = byFloor.get(null) ?? []
  const close = () => setOpen(null)
  const editorEntranceId = open ? (open.premise ? open.premise.entranceId : open.entranceId) : null
  const sameEntrance = premises.filter((p) => p.entranceId === editorEntranceId)

  const editor = open && (
    <PremiseEditor key={open.key} premise={open.premise} siblings={premises} onDone={close} entrances={entrances}
      defaults={{ houseId: house?.id ?? null, floor: open.floor, entranceId: open.entranceId,
        number: columns ? nextFreeNumber(premises, open.floor, open.entranceId) : nextFreeNumber(premises, open.floor),
        type: mostCommonType((byFloor.get(open.floor) ?? []).length > 0 ? (byFloor.get(open.floor) ?? []) : columns ? sameEntrance : premises) }} />
  )

  /** Wraps the active cell in the popover; other cells stay plain buttons. */
  const anchored = (key: string, cell: ReactNode) =>
    open?.key === key && !phone ? (
      <Popover key={key} opened onChange={(o) => !o && close()} onClose={close} position="bottom" withArrow trapFocus shadow="md"
        width={300} middlewares={{ flip: true, shift: { padding: 8 } }} returnFocus>
        <Popover.Target>{cell}</Popover.Target>
        <Popover.Dropdown data-testid="premise-popover">{editor}</Popover.Dropdown>
      </Popover>
    ) : (
      cell
    )

  const cellStyle = (p: Premise) => {
    const color = colorBy === 'type' ? typeColor[p.type]
      : colorBy === 'ownership' ? ownershipColor[states.data?.[String(p.id)] ?? 'none']
        : p.residents > 0 ? registrationColor.registered : registrationColor.empty
    return { background: light(color), color: strong(color) }
  }

  const cell = (p: Premise) => {
    const key = `p${p.id}`
    const label = premiseLabel(t, p)
    return anchored(key,
      <button key={key} type="button" className={`${classes.cell} ${hasRules && p.origin === 'manual' ? classes.manual : ''} ${open?.key === key ? classes.active : ''}`}
        style={cellStyle(p)} title={label} aria-label={t('admin.stock.cell', { label, count: p.residents })}
        onClick={() => setOpen({ key, premise: p, floor: p.floor, entranceId: p.entranceId })}>
        <span>{p.number}</span>
        {colorBy === 'registration' && p.residents > 0 && <span className={classes.count}>{p.residents}</span>}
      </button>,
    )
  }

  const add = (floor: number | null, column?: Column) => {
    if (!mayAdd) return null
    const entrance = column?.entrance ?? null
    const key = `+${floor ?? 'none'}${column ? `|${column.key}` : ''}`
    const where = column ? (entrance ? entranceLabel(t, entrance) : t('premise.noEntrance')) : null
    return anchored(key,
      <button key={key} type="button" className={`${classes.cell} ${classes.add} ${open?.key === key ? classes.active : ''}`}
        aria-label={floor === null ? t('admin.stock.addNoFloor')
          : where ? t('admin.stock.addHereEntrance', { entrance: where, floor }) : t('admin.stock.addHere', { floor })}
        onClick={() => setOpen({ key, floor, entranceId: entrance?.id ?? null })}>
        +
      </button>,
    )
  }

  const legend = colorBy === 'type'
    ? premiseTypes.filter((x) => premises.some((p) => p.type === x)).map((x) => ({ key: x, color: typeColor[x], label: t(`premise.type.${x}`) }))
    : colorBy === 'ownership'
      ? (['verified', 'pending', 'none'] as const).map((x) => ({ key: x, color: ownershipColor[x], label: t(`admin.property.grid.${x}`) }))
      : [
        { key: 'registered', color: registrationColor.registered, label: t('admin.stock.registered') },
        { key: 'empty', color: registrationColor.empty, label: t('admin.stock.emptyPremise') },
      ]

  return (
    <Card withBorder className={classes.card}>
      <Stack gap="sm">
        <Group justify="space-between" gap="xs">
          <Title order={3} size="h4">{house ? house.name : t('premise.common')}</Title>
          <Group gap="xs">
            <Text size="sm" c="dimmed">{t('admin.stock.colorBy')}</Text>
            <SegmentedControl size="xs" value={colorBy} onChange={(v) => setColorBy(v as ColorBy)}
              data={[{ value: 'type', label: t('admin.stock.byType') }, { value: 'registration', label: t('admin.stock.byRegistration') },
                ...(propertyOn ? [{ value: 'ownership', label: t('admin.stock.byOwnership') }] : [])]} />
          </Group>
        </Group>
        <Group gap="md" aria-label={t('admin.stock.legend')} data-testid="grid-legend">
          {legend.map((l) => (
            <Group key={l.key} gap={6} wrap="nowrap">
              <span className={classes.swatch} style={{ background: light(l.color) }} />
              <Text size="xs">{l.label}</Text>
            </Group>
          ))}
          {hasRules && (
            <Group gap={6} wrap="nowrap">
              <span className={classes.swatchManual} />
              <Text size="xs">{t('admin.stock.manualMark')}</Text>
            </Group>
          )}
          <Text size="xs" c="dimmed">{t('admin.stock.adminOnly')}</Text>
        </Group>
        {premises.length === 0 && (
          <Text size="sm" c="dimmed">{house ? t('admin.stock.empty') : t('admin.stock.emptyCommon')}</Text>
        )}
        <div role="grid" aria-label={t('admin.stock.grid')}>
          {(switchable || shown) && (
            <div className={classes.bar} ref={barRef} data-testid="floor-grid-bar">
              {switchable && columns && (
                <Group gap="xs" wrap="nowrap" align="center" pb={shown ? 6 : 0}>
                  <ActionIcon variant="default" size="md" aria-label={t('admin.stock.prevSection')} disabled={!selected}
                    onClick={() => step(-1)}>
                    <IconChevronLeft size={16} />
                  </ActionIcon>
                  <Chip.Group multiple={false} value={selected ? sectionKey(selected) : 'all'}
                    onChange={(v) => pick(columns.find((c) => sectionKey(c) === v) ?? null)}>
                    <Group ref={chipsRef} gap={6} wrap="nowrap" role="group" aria-label={t('admin.stock.sections')} className={classes.chips}>
                      <Chip value="all" size="sm">{t('admin.stock.allSections')}</Chip>
                      {columns.map((c) => (
                        <Chip key={c.key} value={sectionKey(c)} size="sm">
                          {t('admin.stock.sectionChip', {
                            label: c.entrance ? entranceLabel(t, c.entrance) : t('premise.noEntrance'),
                            count: c.entrance ? c.entrance.premises : premises.filter((p) => p.entranceId === null && p.floor !== null).length,
                          })}
                        </Chip>
                      ))}
                    </Group>
                  </Chip.Group>
                  <ActionIcon variant="default" size="md" aria-label={t('admin.stock.nextSection')}
                    disabled={selected === columns[columns.length - 1]} onClick={() => step(1)}>
                    <IconChevronRight size={16} />
                  </ActionIcon>
                </Group>
              )}
              {shown && (
                <div className={classes.headScroll} ref={headRef} onScroll={() => follow(headRef.current, bodyRef.current)}
                  data-testid="floor-grid-head">
                  <div className={classes.grid} role="rowgroup">
                    <div className={classes.row} role="row" data-head>
                      <div className={`${classes.label} ${classes.corner}`} />
                      {shown.map((c) => (
                        <div key={c.key} className={`${classes.head} ${classes.group}`} role="columnheader" style={{ width: widths.get(c.key) }}>
                          {c.entrance ? <EntranceHeader entrance={c.entrance} /> : <span className={classes.headPlain}>{t('premise.noEntrance')}</span>}
                        </div>
                      ))}
                    </div>
                  </div>
                </div>
              )}
            </div>
          )}
          <div className={`${classes.body} ${shown ? classes.bodyFollows : ''}`} data-testid="floor-grid-scroll" ref={bodyRef}
            onScroll={() => follow(bodyRef.current, headRef.current)}>
            <div className={classes.grid} role="rowgroup">
              {floors.map((f) => (
                <div key={f} className={classes.row} role="row" data-floor={f}>
                  <div className={classes.label} role="rowheader">{floorText(t, f)}</div>
                  {shown ? (
                    shown.map((c) => (
                      <div key={c.key} className={`${classes.cells} ${classes.group}`} role="gridcell" style={{ width: widths.get(c.key) }}>
                        {(byFloor.get(f) ?? []).filter((p) => p.entranceId === (c.entrance?.id ?? null)).map(cell)}
                        {addsAt(f, c) && add(f, c)}
                      </div>
                    ))
                  ) : (
                    <div className={classes.cells} role="gridcell">
                      {(byFloor.get(f) ?? []).map(cell)}
                      {add(f)}
                    </div>
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
        {(noFloor.length > 0 || !house) && (
          <Stack gap={4}>
            <Text size="sm" c="dimmed">{t('admin.stock.noFloor')}</Text>
            <div className={classes.wrap} role="group" aria-label={t('admin.stock.noFloor')}>
              {noFloor.map(cell)}
              {add(null)}
            </div>
          </Stack>
        )}
      </Stack>
      <Drawer opened={phone === true && open !== null} onClose={close} position="bottom" size={420} padding="md" radius="md"
        title={open?.premise ? premiseLabel(t, open.premise) : t('admin.stock.newPremise')}>
        <div data-testid="premise-sheet">{editor}</div>
      </Drawer>
    </Card>
  )
}
