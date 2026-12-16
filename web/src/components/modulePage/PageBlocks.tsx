import { Alert, Badge, Box, Button, Card, Divider, Group, Paper, Progress, SimpleGrid, Stack, Table, Tabs, Text, Timeline, Title } from '@mantine/core'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { PageBlock, PageButton, PageItem } from '../../api/modulePages'
import { MiniMarkdown } from './MiniMarkdown'
import { toneColor } from './pageKit'

export interface BlockActions {
  /** A button was pressed; the page decides what it does. */
  press(b: PageButton): void
  /** A tab or the pager opens the same page with another arg. */
  go(arg: string): void
  /** Draws a form block inline. */
  form(b: PageBlock): ReactNode
  /** The arg the page is open with (which tab is active when the module did not say). */
  arg: string
  /** A pressed button's work is running. */
  busy?: PageButton | null
}

export function Buttons({ list, a, size = 'sm' }: { list?: PageButton[]; a: BlockActions; size?: 'xs' | 'sm' }) {
  if (!list?.length) return null
  return (
    <Group gap="xs">
      {list.map((b, i) => {
        const variant = b.style === 'primary' ? 'filled' : b.style === 'subtle' ? 'subtle' : 'light'
        const color = b.style === 'danger' ? 'red' : undefined
        return (
          <Button key={i} size={size} variant={variant} color={color} loading={a.busy === b} onClick={() => a.press(b)}>
            {b.label}
          </Button>
        )
      })}
    </Group>
  )
}

function Stats({ items }: { items: PageItem[] }) {
  return (
    <SimpleGrid cols={{ base: 2, sm: Math.min(items.length, 4) }}>
      {items.map((it, i) => (
        <Paper key={i} withBorder p="sm" radius="md">
          <Text size="xs" c="dimmed" tt="uppercase" fw={600}>{it.label}</Text>
          <Text size="xl" fw={700} c={toneColor(it.tone)}>{it.value}</Text>
          {it.hint && <Text size="xs" c="dimmed">{it.hint}</Text>}
        </Paper>
      ))}
    </SimpleGrid>
  )
}

function Fields({ items }: { items: PageItem[] }) {
  return (
    <Table variant="vertical" withTableBorder layout="fixed">
      <Table.Tbody>
        {items.map((it, i) => (
          <Table.Tr key={i}>
            <Table.Th w="40%">{it.label}</Table.Th>
            <Table.Td c={toneColor(it.tone)}>
              {it.value}
              {it.hint && <Text size="xs" c="dimmed">{it.hint}</Text>}
            </Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  )
}

/** A bar or line chart drawn as SVG: no chart library for a few dozen points. */
function Chart({ b }: { b: PageBlock }) {
  const pts = b.points ?? []
  const max = Math.max(...pts.map((p) => p.value), 0) || 1
  const w = 600
  const h = 180
  const step = w / pts.length
  const y = (v: number) => h - (Math.max(v, 0) / max) * (h - 20)
  const every = Math.ceil(pts.length / 12)
  return (
    <Stack gap={4}>
      {b.title && <Text fw={600}>{b.title}</Text>}
      <svg viewBox={`0 0 ${w} ${h + 24}`} width="100%" role="img" aria-label={b.title ?? 'chart'} style={{ maxHeight: 260 }}>
        <line x1={0} x2={w} y1={h} y2={h} stroke="var(--mantine-color-default-border)" />
        {b.kind === 'line' ? (
          <polyline fill="none" stroke="var(--mantine-color-teal-filled)" strokeWidth={2.5}
            points={pts.map((p, i) => `${i * step + step / 2},${y(p.value)}`).join(' ')} />
        ) : (
          pts.map((p, i) => (
            <rect key={i} x={i * step + step * 0.15} width={step * 0.7} y={y(p.value)} height={h - y(p.value)} rx={3}
              fill="var(--mantine-color-teal-filled)">
              <title>{`${p.label}: ${p.value}${b.unit ? ' ' + b.unit : ''}`}</title>
            </rect>
          ))
        )}
        {pts.map((p, i) => (i % every === 0 ? (
          <text key={i} x={i * step + step / 2} y={h + 16} fontSize={12} textAnchor="middle" fill="var(--mantine-color-dimmed)">{p.label}</text>
        ) : null))}
      </svg>
      <Text size="xs" c="dimmed">{`max ${max}${b.unit ? ' ' + b.unit : ''}`}</Text>
    </Stack>
  )
}

export function Block({ b, a }: { b: PageBlock; a: BlockActions }) {
  const { t } = useTranslation()
  switch (b.type) {
    case 'heading':
      return <Title order={3} size="h4" c={toneColor(b.tone)}>{b.text}</Title>
    case 'text':
      return <Text c={toneColor(b.tone)}><MiniMarkdown text={b.text ?? ''} /></Text>
    case 'notice':
      return <Alert color={toneColor(b.tone) ?? 'blue'} variant="light" title={b.title}><MiniMarkdown text={b.text ?? ''} /></Alert>
    case 'stats':
      return <Stats items={b.items ?? []} />
    case 'fields':
      return <Fields items={b.items ?? []} />
    case 'table': {
      const cols = b.columns ?? []
      const rows = b.rows ?? []
      const withButtons = rows.some((r) => r.buttons?.length)
      if (rows.length === 0) return <Text c="dimmed" size="sm">{b.empty || t('modulePage.empty')}</Text>
      return (
        <Table.ScrollContainer minWidth={480}>
          <Table striped highlightOnHover withTableBorder>
            <Table.Thead>
              <Table.Tr>
                {cols.map((c) => <Table.Th key={c.key} ta={c.align}>{c.label}</Table.Th>)}
                {withButtons && <Table.Th />}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {rows.map((r, i) => (
                <Table.Tr key={i} c={toneColor(r.tone)}>
                  {cols.map((c) => <Table.Td key={c.key} ta={c.align}>{r.cells[c.key] ?? ''}</Table.Td>)}
                  {withButtons && <Table.Td><Buttons list={r.buttons} a={a} size="xs" /></Table.Td>}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )
    }
    case 'cards':
      return (
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          {(b.items ?? []).map((it, i) => (
            <Card key={i} withBorder padding="md">
              <Stack gap={6}>
                <Group justify="space-between" wrap="nowrap" align="flex-start">
                  <Box>
                    <Text fw={600}>{it.title}</Text>
                    {it.subtitle && <Text size="sm" c="dimmed">{it.subtitle}</Text>}
                  </Box>
                  {it.badge && <Badge color={toneColor(it.badge.tone) ?? 'gray'} variant="light">{it.badge.text}</Badge>}
                </Group>
                {it.text && <Text size="sm"><MiniMarkdown text={it.text} /></Text>}
                {it.meta && <Text size="xs" c="dimmed">{it.meta}</Text>}
                <Buttons list={it.buttons} a={a} size="xs" />
              </Stack>
            </Card>
          ))}
        </SimpleGrid>
      )
    case 'progress': {
      const pct = Math.min(100, ((b.value ?? 0) / (b.max || 1)) * 100)
      return (
        <Stack gap={4}>
          <Group justify="space-between">
            <Text size="sm" fw={500}>{b.label}</Text>
            <Text size="sm" c="dimmed">{b.text ?? `${b.value} / ${b.max}`}</Text>
          </Group>
          <Progress value={pct} color={toneColor(b.tone) ?? 'teal'} size="lg" radius="xl" />
        </Stack>
      )
    }
    case 'timeline':
      return (
        <Timeline bulletSize={14} lineWidth={2} active={(b.items?.length ?? 0) - 1}>
          {(b.items ?? []).map((it, i) => (
            <Timeline.Item key={i} title={it.title} color={toneColor(it.tone)}>
              <Text size="xs" c="dimmed">{(it.at ?? '').replace('T', ' ')}</Text>
              {it.text && <Text size="sm"><MiniMarkdown text={it.text} /></Text>}
            </Timeline.Item>
          ))}
        </Timeline>
      )
    case 'chart':
      return <Chart b={b} />
    case 'tabs': {
      const items = b.items ?? []
      const active = b.active ?? (items.some((it) => it.arg === a.arg) ? a.arg : items[0]?.arg ?? '')
      // Mantine refuses an empty tab value, and "" is the usual arg of the first tab: values carry a prefix.
      const tab = (arg: string | undefined) => `tab:${arg ?? ''}`
      return (
        <Tabs value={tab(active)} onChange={(v) => v !== null && v !== tab(active) && a.go(v.slice(4))}>
          <Tabs.List>
            {items.map((it, i) => <Tabs.Tab key={i} value={tab(it.arg)}>{it.label}</Tabs.Tab>)}
          </Tabs.List>
        </Tabs>
      )
    }
    case 'buttons':
      return <Buttons list={b.buttons} a={a} />
    case 'pager':
      return (
        <Group justify="space-between">
          <Button variant="default" size="xs" disabled={b.prev === undefined} onClick={() => b.prev !== undefined && a.go(b.prev)}>
            {t('modulePage.prev')}
          </Button>
          {b.text && <Text size="sm" c="dimmed">{b.text}</Text>}
          <Button variant="default" size="xs" disabled={b.next === undefined} onClick={() => b.next !== undefined && a.go(b.next)}>
            {t('modulePage.next')}
          </Button>
        </Group>
      )
    case 'form':
      return <>{a.form(b)}</>
    case 'divider':
      return <Divider />
  }
  return null
}

/** A module page's blocks, drawn in Homelander's own look. */
export function PageBlocks({ blocks, actions }: { blocks: PageBlock[]; actions: BlockActions }) {
  return (
    <Stack gap="md">
      {blocks.map((b, i) => <Block key={i} b={b} a={actions} />)}
    </Stack>
  )
}
