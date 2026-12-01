import { Card, Drawer, Group, Popover, SegmentedControl, Stack, Text, Title } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { premiseTypes, type Entrance, type House, type Premise, type PremiseType } from '../../../api/types'
import { entranceLabel, floorText, nextFreeNumber, premiseLabel } from '../../../lib/premises'
import { useModuleEnabled } from '../../../api/modules'
import { usePropertyStates } from '../../../api/property'
import { light, ownershipColor, registrationColor, strong, typeColor } from './colors'
import { EntranceHeader } from './EntranceHeader'
import classes from './FloorGrid.module.css'
import { PremiseEditor } from './PremiseEditor'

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

/** Floors to draw, top first: every floor between the lowest and the highest (the house's own
 * floor count counts too) and one above, so "+" can start a new floor. The ground floor 0 only
 * when something is on it, so a house with parking below has no empty "Цоколь" row. */
function floorsOf(house: House | null, premises: Premise[]): number[] {
  const known = premises.flatMap((p) => (p.floor === null ? [] : [p.floor]))
  if (!house) return [...new Set(known)].sort((a, b) => b - a)
  const low = Math.min(1, ...known)
  const high = Math.max(house.floors ?? 0, ...known, 0) + 1
  const out: number[] = []
  for (let f = high; f >= low; f--) if (f !== 0 || known.includes(0)) out.push(f)
  return out
}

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
export function FloorGrid({ house, premises, entrances = [] }: { house: House | null; premises: Premise[]; entrances?: Entrance[] }) {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const [colorBy, setColorBy] = useState<ColorBy>('type')
  const propertyOn = useModuleEnabled('property') === true
  const states = usePropertyStates(house ? house.id : 'common', propertyOn && colorBy === 'ownership')
  const [open, setOpen] = useState<Open | null>(null)
  const byFloor = useMemo(() => {
    const m = new Map<number | null, Premise[]>()
    for (const p of premises) m.set(p.floor, [...(m.get(p.floor) ?? []), p])
    return m
  }, [premises])
  const floors = useMemo(() => floorsOf(house, premises), [house, premises])
  // In a house with entrances, each floor row is split into the entrances' column groups, and one
  // more for the premises (with a floor) that are in none.
  const columns: Column[] | null = useMemo(() => {
    if (!house || entrances.length === 0) return null
    const out: Column[] = entrances.map((e) => ({ key: `e${e.id}`, entrance: e }))
    if (premises.some((p) => p.floor !== null && p.entranceId === null)) out.push({ key: 'none', entrance: null })
    return out
  }, [house, entrances, premises])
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
      <button key={key} type="button" className={`${classes.cell} ${p.origin === 'manual' ? classes.manual : ''} ${open?.key === key ? classes.active : ''}`}
        style={cellStyle(p)} title={label} aria-label={t('admin.stock.cell', { label, count: p.residents })}
        onClick={() => setOpen({ key, premise: p, floor: p.floor, entranceId: p.entranceId })}>
        <span>{p.number}</span>
        {colorBy === 'registration' && p.residents > 0 && <span className={classes.count}>{p.residents}</span>}
      </button>,
    )
  }

  const add = (floor: number | null, column?: Column) => {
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
    <Card withBorder>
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
          <Group gap={6} wrap="nowrap">
            <span className={classes.swatchManual} />
            <Text size="xs">{t('admin.stock.manualMark')}</Text>
          </Group>
          <Text size="xs" c="dimmed">{t('admin.stock.adminOnly')}</Text>
        </Group>
        {premises.length === 0 && (
          <Text size="sm" c="dimmed">{house ? t('admin.stock.empty') : t('admin.stock.emptyCommon')}</Text>
        )}
        <div className={classes.scroll} data-testid="floor-grid-scroll">
          <div className={classes.grid} role="grid" aria-label={t('admin.stock.grid')}>
            {columns && (
              <div className={classes.row} role="row">
                <div className={classes.label} />
                {columns.map((c) => (
                  <div key={c.key} className={`${classes.head} ${classes.group}`} role="columnheader">
                    {c.entrance ? <EntranceHeader entrance={c.entrance} /> : <span className={classes.headPlain}>{t('premise.noEntrance')}</span>}
                  </div>
                ))}
              </div>
            )}
            {floors.map((f) => (
              <div key={f} className={classes.row} role="row">
                <div className={classes.label} role="rowheader">{floorText(t, f)}</div>
                {columns ? (
                  columns.map((c) => (
                    <div key={c.key} className={`${classes.cells} ${classes.group}`} role="gridcell">
                      {(byFloor.get(f) ?? []).filter((p) => p.entranceId === (c.entrance?.id ?? null)).map(cell)}
                      {add(f, c)}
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
