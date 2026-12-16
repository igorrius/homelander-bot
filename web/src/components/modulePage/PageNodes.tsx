import {
  ActionIcon, Anchor, Badge, Box, Breadcrumbs, Card, Checkbox, Collapse, Grid, Group, Menu, Paper, SimpleGrid,
  Stack, Table, Tabs, Text, TextInput, Title, UnstyledButton,
} from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconChevronDown, IconChevronRight, IconCopy, IconDots, IconPrinter, IconSearch } from '@tabler/icons-react'
import { useMemo, useState, type ReactNode } from 'react'
import type { PageBlock, PageButton, PageItem, Tone } from '../../api/modulePages'
import { MiniMarkdown } from './MiniMarkdown'
import { Block, Buttons, type BlockActions } from './PageBlocks'
import { pageIcon, toneColor } from './pageKit'

// Composable page markup (A+): containers nest any nodes; components are drawn in Homelander's own look; style comes
// only from tokens (tone, size, weight, align, width, gap), never from CSS. Old flat blocks are nodes too.

type Size = 'xs' | 'sm' | 'md' | 'lg' | 'xl'
type Link = { page?: string; arg?: string; url?: string }
type Cell = string | { text: string; tone?: Tone; badge?: boolean; icon?: string; sub?: string; weight?: 'bold' }

export interface PageNode extends Omit<PageBlock, 'type' | 'rows' | 'columns' | 'items'> {
  type: string
  children?: PageNode[]
  aside?: PageNode[]
  description?: string
  actions?: PageButton[]
  collapsible?: boolean
  collapsed?: boolean
  variant?: 'plain' | 'card' | 'subtle'
  cols?: number | { base?: number; sm?: number; lg?: number }
  span?: number
  gap?: Size
  size?: Size
  weight?: 'normal' | 'bold'
  align?: 'left' | 'center' | 'right'
  icon?: string
  badge?: { text: string; tone?: Tone }
  subtitle?: string
  open?: Link
  level?: 1 | 2 | 3
  columns?: { key: string; label: string; align?: 'left' | 'center' | 'right'; width?: Size; hide?: 'phone'; main?: boolean }[]
  rows?: { id?: string; cells: Record<string, Cell>; open?: Link; buttons?: PageButton[]; tone?: Tone }[]
  items?: (PageItem & { open?: Link; icon?: string; children?: PageNode[]; count?: number })[]
  search?: boolean | string
  select?: { actions: PageButton[] }
  phone?: 'cards' | 'scroll'
}

export interface NodeActions extends BlockActions {
  open(l: Link): void
}

const widths: Record<Size, number> = { xs: 70, sm: 110, md: 160, lg: 240, xl: 360 }

function CellView({ c }: { c: Cell | undefined }) {
  if (c === undefined || c === '') return <Text c="dimmed" size="sm">—</Text>
  if (typeof c === 'string') return <>{c}</>
  const Icon = c.icon ? pageIcon(c.icon) : null
  if (c.badge) return <Badge tt="none" variant="light" color={toneColor(c.tone) ?? 'gray'}>{c.text}</Badge>
  return (
    <Stack gap={0}>
      <Group gap={6} wrap="nowrap">
        {Icon && <Icon size={16} />}
        <Text inherit c={toneColor(c.tone)} fw={c.weight === 'bold' ? 600 : undefined}>{c.text}</Text>
      </Group>
      {c.sub && <Text size="xs" c="dimmed">{c.sub}</Text>}
    </Stack>
  )
}

function SmartTable({ n, a }: { n: PageNode; a: NodeActions }) {
  const phone = useMediaQuery('(max-width: 48em)')
  const [query, setQuery] = useState('')
  const [picked, setPicked] = useState<string[]>([])
  const cols = n.columns ?? []
  const text = (c: Cell | undefined) => (c === undefined ? '' : typeof c === 'string' ? c : c.text)
  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (n.rows ?? []).filter((r) => !q || cols.some((c) => text(r.cells[c.key]).toLowerCase().includes(q)))
  }, [n.rows, query, cols])
  const withButtons = rows.some((r) => r.buttons?.length)
  const main = cols.find((c) => c.main) ?? cols[0]
  const toggle = (id: string) => setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : [...p, id]))
  const top = (
    <>
      {n.search && (
        <TextInput leftSection={<IconSearch size={16} />} placeholder={typeof n.search === 'string' ? n.search : 'Пошук'}
          value={query} onChange={(e) => setQuery(e.currentTarget.value)} maw={phone ? undefined : 320} />
      )}
      {n.select && picked.length > 0 && (
        <Paper withBorder p="xs" radius="md" bg="var(--mantine-color-teal-light)">
          <Group justify="space-between">
            <Text size="sm" fw={600}>Обрано: {picked.length}</Text>
            <Buttons list={n.select.actions.map((b) => ({ ...b, arg: picked.join(',') }))} a={a} size="xs" />
          </Group>
        </Paper>
      )}
    </>
  )
  if (rows.length === 0) return <Stack gap="xs">{top}<Text c="dimmed" size="sm">{n.empty || 'Нічого немає.'}</Text></Stack>
  if (phone && n.phone !== 'scroll') {
    return (
      <Stack gap="xs">
        {top}
        {rows.map((r, i) => (
          <Card key={i} withBorder padding="sm" radius="md" style={{ cursor: r.open ? 'pointer' : undefined }}
            onClick={() => r.open && a.open(r.open)}>
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              <Group gap="sm" wrap="nowrap" align="flex-start">
                {n.select && r.id && <Checkbox checked={picked.includes(r.id)} onChange={() => toggle(r.id!)} onClick={(e) => e.stopPropagation()} />}
                <Box>
                  <Text fw={600} size="sm"><CellView c={r.cells[main.key]} /></Text>
                  <Group gap={8} mt={4}>
                    {cols.filter((c) => c !== main).map((c) => (
                      <Group key={c.key} gap={4} wrap="nowrap">
                        <Text size="xs" c="dimmed">{c.label}:</Text>
                        <Text size="xs" component="div"><CellView c={r.cells[c.key]} /></Text>
                      </Group>
                    ))}
                  </Group>
                </Box>
              </Group>
              {r.open && <IconChevronRight size={18} color="var(--mantine-color-dimmed)" />}
            </Group>
            {r.buttons?.length ? <Box mt="xs" onClick={(e) => e.stopPropagation()}><Buttons list={r.buttons} a={a} size="xs" /></Box> : null}
          </Card>
        ))}
      </Stack>
    )
  }
  return (
    <Stack gap="xs">
      {top}
      <Table.ScrollContainer minWidth={480}>
        <Table highlightOnHover withTableBorder verticalSpacing="sm">
          <Table.Thead>
            <Table.Tr>
              {n.select && <Table.Th w={40} />}
              {cols.map((c) => <Table.Th key={c.key} ta={c.align} w={c.width ? widths[c.width] : undefined}>{c.label}</Table.Th>)}
              {(withButtons || rows.some((r) => r.open)) && <Table.Th w={withButtons ? undefined : 40} />}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((r, i) => (
              <Table.Tr key={i} c={toneColor(r.tone)} style={{ cursor: r.open ? 'pointer' : undefined }}
                bg={n.select && r.id && picked.includes(r.id) ? 'var(--mantine-color-teal-light)' : undefined}
                onClick={() => r.open && a.open(r.open)}>
                {n.select && (
                  <Table.Td onClick={(e) => e.stopPropagation()}>
                    {r.id && <Checkbox checked={picked.includes(r.id)} onChange={() => toggle(r.id!)} />}
                  </Table.Td>
                )}
                {cols.map((c) => <Table.Td key={c.key} ta={c.align}><CellView c={r.cells[c.key]} /></Table.Td>)}
                {(withButtons || rows.some((x) => x.open)) && (
                  <Table.Td ta="right" onClick={(e) => e.stopPropagation()}>
                    {r.buttons?.length ? <Buttons list={r.buttons} a={a} size="xs" /> : r.open ? <IconChevronRight size={18} color="var(--mantine-color-dimmed)" /> : null}
                  </Table.Td>
                )}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Stack>
  )
}

function Section({ n, a }: { n: PageNode; a: NodeActions }) {
  const [shut, setShut] = useState(!!n.collapsed)
  const head = (n.title || n.actions?.length) && (
    <Group justify="space-between" align="flex-start" wrap="nowrap">
      <UnstyledButton disabled={!n.collapsible} onClick={() => setShut(!shut)}>
        <Group gap={6} wrap="nowrap">
          {n.collapsible && (shut ? <IconChevronRight size={18} /> : <IconChevronDown size={18} />)}
          <Box>
            <Group gap="xs">
              <Title order={3} size="h4">{n.title}</Title>
              {n.badge && <Badge tt="none" variant="light" color={toneColor(n.badge.tone) ?? 'gray'}>{n.badge.text}</Badge>}
            </Group>
            {n.description && <Text size="sm" c="dimmed">{n.description}</Text>}
          </Box>
        </Group>
      </UnstyledButton>
      {!shut && <Buttons list={n.actions} a={a} size="xs" />}
    </Group>
  )
  const body = <Collapse expanded={!shut}><Nodes list={n.children ?? []} a={a} gap={n.gap} /></Collapse>
  if (n.variant === 'plain') return <Stack gap="sm">{head}{body}</Stack>
  return (
    <Paper withBorder radius="md" p="lg" bg={n.variant === 'subtle' ? 'var(--mantine-color-default-hover)' : undefined}
      style={n.tone ? { borderLeft: `4px solid var(--mantine-color-${toneColor(n.tone)}-filled)` } : undefined}>
      <Stack gap="md">{head}{body}</Stack>
    </Paper>
  )
}

function DocumentView({ n }: { n: PageNode }) {
  return (
    <Paper withBorder radius="md" p={0}>
      <Group justify="space-between" px="md" py="xs" style={{ borderBottom: '1px solid var(--mantine-color-default-border)' }}>
        <Text fw={600} size="sm">{n.title}</Text>
        <Group gap={4}>
          <ActionIcon variant="subtle" aria-label="copy"><IconCopy size={18} /></ActionIcon>
          <ActionIcon variant="subtle" aria-label="print"><IconPrinter size={18} /></ActionIcon>
        </Group>
      </Group>
      <Box p="xl" maw={760} mx="auto" style={{ fontFamily: 'Georgia, "Times New Roman", serif', lineHeight: 1.6, whiteSpace: 'pre-wrap' }}>
        {n.text}
      </Box>
    </Paper>
  )
}

export function Node({ n, a }: { n: PageNode; a: NodeActions }): ReactNode {
  switch (n.type) {
    case 'section':
      return <Section n={n} a={a} />
    case 'row':
      return (
        <Group gap={n.gap ?? 'md'} align="flex-start" justify={n.align === 'right' ? 'flex-end' : n.align === 'center' ? 'center' : 'flex-start'}>
          {(n.children ?? []).map((c, i) => <Box key={i}><Node n={c} a={a} /></Box>)}
        </Group>
      )
    case 'grid': {
      const cols = typeof n.cols === 'number' ? { base: 1, sm: n.cols } : n.cols ?? { base: 1, sm: 2 }
      return (
        <SimpleGrid cols={cols} spacing={n.gap ?? 'md'}>
          {(n.children ?? []).map((c, i) => <Box key={i}><Node n={c} a={a} /></Box>)}
        </SimpleGrid>
      )
    }
    case 'split':
      return (
        <Grid gap="lg">
          <Grid.Col span={{ base: 12, md: 8 }}><Nodes list={n.children ?? []} a={a} /></Grid.Col>
          <Grid.Col span={{ base: 12, md: 4 }}><Nodes list={n.aside ?? []} a={a} /></Grid.Col>
        </Grid>
      )
    case 'card': {
      const Icon = n.icon ? pageIcon(n.icon) : null
      return (
        <Card withBorder radius="md" padding="lg" h="100%" style={{ cursor: n.open ? 'pointer' : undefined }} onClick={() => n.open && a.open(n.open)}>
          <Stack gap="sm">
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              <Group gap="sm" wrap="nowrap" align="flex-start">
                {Icon && <ThemeIconBox><Icon size={20} /></ThemeIconBox>}
                <Box>
                  <Text fw={600} size={n.size ?? 'md'}>{n.title}</Text>
                  {n.subtitle && <Text size="sm" c="dimmed">{n.subtitle}</Text>}
                </Box>
              </Group>
              {n.badge && <Badge tt="none" variant="light" color={toneColor(n.badge.tone) ?? 'gray'} style={{ flexShrink: 0 }}>{n.badge.text}</Badge>}
            </Group>
            {n.children && <Nodes list={n.children} a={a} gap="sm" />}
            {n.actions?.length ? <Box onClick={(e) => e.stopPropagation()}><Buttons list={n.actions} a={a} size="xs" /></Box> : null}
          </Stack>
        </Card>
      )
    }
    case 'heading':
      return <Title order={(n.level ?? 2) + 1 as 2 | 3 | 4} size={n.level === 1 ? 'h3' : n.level === 3 ? 'h5' : 'h4'} c={toneColor(n.tone)}>{n.text}</Title>
    case 'text':
      return <Text size={n.size} fw={n.weight === 'bold' ? 600 : undefined} ta={n.align} c={toneColor(n.tone)}><MiniMarkdown text={n.text ?? ''} /></Text>
    case 'badge':
      return <Badge tt="none" size={n.size === 'lg' ? 'lg' : 'md'} variant="light" color={toneColor(n.tone) ?? 'gray'}>{n.text}</Badge>
    case 'fields': {
      const cols = typeof n.cols === 'number' ? n.cols : 2
      return (
        <SimpleGrid cols={{ base: 1, sm: cols }} spacing="lg" verticalSpacing="sm">
          {(n.items ?? []).map((it, i) => (
            <Box key={i}>
              <Text size="xs" c="dimmed" fw={500}>{it.label}</Text>
              {it.badge
                ? <Badge tt="none" variant="light" color={toneColor(it.badge.tone) ?? 'gray'} mt={2}>{it.badge.text}</Badge>
                : <Text fw={500} c={toneColor(it.tone)}>{it.value}</Text>}
            </Box>
          ))}
        </SimpleGrid>
      )
    }
    case 'table':
      return <SmartTable n={n} a={a} />
    case 'list':
      return (
        <Paper withBorder radius="md">
          {(n.items ?? []).map((it, i) => {
            const Icon = it.icon ? pageIcon(it.icon) : null
            return (
              <UnstyledButton key={i} w="100%" px="md" py="sm" onClick={() => it.open && a.open(it.open)}
                style={{ borderTop: i ? '1px solid var(--mantine-color-default-border)' : undefined }}>
                <Group justify="space-between" wrap="nowrap">
                  <Group gap="sm" wrap="nowrap">
                    {Icon && <Icon size={20} color="var(--mantine-color-dimmed)" />}
                    <Box>
                      <Text size="sm" fw={600}>{it.title}</Text>
                      {it.subtitle && <Text size="xs" c="dimmed">{it.subtitle}</Text>}
                    </Box>
                  </Group>
                  <Group gap="xs" wrap="nowrap">
                    {it.badge && <Badge tt="none" variant="light" color={toneColor(it.badge.tone) ?? 'gray'}>{it.badge.text}</Badge>}
                    {it.open && <IconChevronRight size={18} color="var(--mantine-color-dimmed)" />}
                  </Group>
                </Group>
              </UnstyledButton>
            )
          })}
        </Paper>
      )
    case 'tabs': {
      // Client-side tabs when items carry children; otherwise the old arg-switching tabs.
      if (!(n.items ?? []).some((it) => it.children)) return <Block b={n as PageBlock} a={a} />
      const first = 't0'
      return (
        <Tabs defaultValue={first}>
          <Tabs.List mb="md">
            {(n.items ?? []).map((it, i) => (
              <Tabs.Tab key={i} value={`t${i}`} rightSection={it.count !== undefined ? <Badge size="xs" circle variant="light">{it.count}</Badge> : undefined}>
                {it.label}
              </Tabs.Tab>
            ))}
          </Tabs.List>
          {(n.items ?? []).map((it, i) => <Tabs.Panel key={i} value={`t${i}`}><Nodes list={it.children ?? []} a={a} /></Tabs.Panel>)}
        </Tabs>
      )
    }
    case 'document':
      return <DocumentView n={n} />
    default:
      return <Block b={n as PageBlock} a={a} />
  }
}

function ThemeIconBox({ children }: { children: ReactNode }) {
  return (
    <Box w={36} h={36} style={{ borderRadius: 8, display: 'grid', placeItems: 'center', background: 'var(--mantine-color-teal-light)', color: 'var(--mantine-color-teal-filled)', flexShrink: 0 }}>
      {children}
    </Box>
  )
}

export function Nodes({ list, a, gap }: { list: PageNode[]; a: NodeActions; gap?: Size }) {
  return <Stack gap={gap ?? 'lg'}>{list.map((n, i) => <Node key={i} n={n} a={a} />)}</Stack>
}

/** The page head: crumbs, title, subtitle, badge, the page's own actions and the overflow menu. */
export function PageHead({ crumbs, title, subtitle, badge, actions, menu, a }: {
  crumbs?: { label: string; page?: string; arg?: string }[]; title: string; subtitle?: string; badge?: { text: string; tone?: Tone }
  actions?: PageButton[]; menu?: PageButton[]; a: NodeActions
}) {
  return (
    <Stack gap={6}>
      {crumbs && crumbs.length > 0 && (
        <Breadcrumbs separator="›" separatorMargin={6}>
          {crumbs.map((c, i) => (c.page !== undefined
            ? <Anchor key={i} size="sm" c="dimmed" onClick={() => a.open({ page: c.page, arg: c.arg })}>{c.label}</Anchor>
            : <Text key={i} size="sm" c="dimmed">{c.label}</Text>))}
        </Breadcrumbs>
      )}
      <Group justify="space-between" align="flex-start" wrap="wrap" gap="sm">
        <Box>
          <Group gap="sm" align="center">
            <Title order={1} size="h2">{title}</Title>
            {badge && <Badge tt="none" size="lg" variant="light" color={toneColor(badge.tone) ?? 'gray'}>{badge.text}</Badge>}
          </Group>
          {subtitle && <Text c="dimmed" mt={2}>{subtitle}</Text>}
        </Box>
        <Group gap="xs">
          <Buttons list={actions} a={a} />
          {menu && menu.length > 0 && (
            <Menu position="bottom-end">
              <Menu.Target><ActionIcon variant="default" size="lg" aria-label="more"><IconDots size={18} /></ActionIcon></Menu.Target>
              <Menu.Dropdown>
                {menu.map((b, i) => <Menu.Item key={i} color={b.style === 'danger' ? 'red' : undefined} onClick={() => a.press(b)}>{b.label}</Menu.Item>)}
              </Menu.Dropdown>
            </Menu>
          )}
        </Group>
      </Group>
    </Stack>
  )
}
