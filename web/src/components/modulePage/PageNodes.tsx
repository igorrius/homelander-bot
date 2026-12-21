import {
  ActionIcon, Anchor, Avatar, Badge, Box, Breadcrumbs, Card, Checkbox, Collapse, Grid, Group, Image, Menu, Paper,
  SimpleGrid, Stack, Table, Tabs, Text, TextInput, Title, Tooltip, UnstyledButton,
} from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import {
  IconChevronDown, IconChevronRight, IconCopy, IconDots, IconFileOff, IconFileTypePdf, IconPhoto, IconPhotoOff, IconPrinter, IconSearch,
} from '@tabler/icons-react'
import { createContext, createElement, useContext, useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { PageBlock, PageButton, PageCrumb, PageItem, Tone } from '../../api/modulePages'
import { formatSize } from '../../lib/format'
import { MiniMarkdown } from './MiniMarkdown'
import { Block, Buttons, type BlockActions } from './PageBlocks'
import { pageIcon, toneColor } from './pageKit'

// Composable page markup (A+): containers nest any nodes; components are drawn in Homelander's own look; style comes
// only from tokens (tone, size, weight, align, width, gap), never from CSS. The old flat blocks are nodes too.

type Size = 'xs' | 'sm' | 'md' | 'lg' | 'xl'
type Link = { page?: string; arg?: string; url?: string }
/** A picture: src is the address the core gave it (none when the module may not show it); text is an avatar's letters. */
type Picture = { asset?: number; file?: number; src?: string; text?: string }
/** A file of the module on a files block, as the core filled it in (none: not available any more). */
type FileInfo = { id: number; name: string; kind: 'image' | 'pdf'; type: string; size: number; url?: string }
type Cell = string | { text: string; sub?: string; tone?: Tone; badge?: boolean; icon?: string; weight?: 'normal' | 'bold'; avatar?: Picture }

type NodeItem = Omit<PageItem, 'arg'> & {
  arg?: string; open?: Link; icon?: string; avatar?: Picture; image?: Picture; count?: number; children?: PageNode[]
  file?: number; fileInfo?: FileInfo
}

export interface PageNode extends Omit<PageBlock, 'type' | 'rows' | 'columns' | 'items'> {
  type: string
  children?: PageNode[]
  aside?: PageNode[]
  description?: string
  subtitle?: string
  badge?: { text: string; tone?: Tone }
  icon?: string
  actions?: PageButton[]
  open?: Link
  collapsible?: boolean
  collapsed?: boolean
  variant?: 'card' | 'plain' | 'subtle'
  cols?: number
  gap?: Size
  size?: Size
  weight?: 'normal' | 'bold'
  align?: 'left' | 'center' | 'right'
  level?: number
  columns?: { key: string; label: string; align?: 'left' | 'center' | 'right'; width?: Size; main?: boolean; hide?: 'phone' }[]
  rows?: { id?: string; cells: Record<string, Cell>; open?: Link; buttons?: PageButton[]; tone?: Tone }[]
  items?: NodeItem[]
  search?: string
  select?: { actions: PageButton[] }
  phone?: 'cards' | 'scroll'
  image?: Picture
  caption?: string
  fit?: 'cover' | 'contain'
}

export interface NodeActions extends BlockActions {
  open(l: Link): void
}

/** The drawings of the icons a page names, as the server sent them. */
const IconsCtx = createContext<Record<string, unknown>>({})

function useIcon(name?: string) {
  const icons = useContext(IconsCtx)
  return name ? pageIcon(name, icons[name]) : null
}

function NodeIcon({ name, size = 18, color }: { name?: string; size?: number; color?: string }) {
  const I = useIcon(name)
  return I ? createElement(I, { size, color, style: { flexShrink: 0 } }) : null
}

const widths: Record<Size, number> = { xs: 70, sm: 110, md: 160, lg: 240, xl: 360 }
const imageHeights: Record<Size, number> = { xs: 80, sm: 140, md: 220, lg: 320, xl: 440 }

function Tag({ b, size }: { b: { text: string; tone?: Tone }; size?: 'sm' | 'md' | 'lg' }) {
  return <Badge tt="none" size={size} variant="light" color={toneColor(b.tone) ?? 'gray'} style={{ flexShrink: 0 }}>{b.text}</Badge>
}

function Pic({ p, h, fit, radius = 'md' }: { p?: Picture; h?: number; fit?: 'cover' | 'contain'; radius?: string }) {
  const { t } = useTranslation()
  if (!p?.src) {
    return (
      <Box h={h ?? 120} bg="var(--mantine-color-default-hover)" style={{ borderRadius: 8, display: 'grid', placeItems: 'center' }}>
        <Tooltip label={t('modulePage.noPicture')}><IconPhotoOff size={24} color="var(--mantine-color-dimmed)" /></Tooltip>
      </Box>
    )
  }
  return <Image src={p.src} h={h} fit={fit ?? 'cover'} radius={radius} alt={p.text ?? ''} />
}

function Face({ p, size = 32 }: { p?: Picture; size?: number }) {
  if (!p) return null
  return <Avatar src={p.src} size={size} radius="xl" color="teal">{p.text}</Avatar>
}

function CellView({ c }: { c: Cell | undefined }) {
  const icon = typeof c === 'object' ? c.icon : undefined
  if (c === undefined || c === '') return <Text c="dimmed" size="sm">—</Text>
  if (typeof c === 'string') return <>{c}</>
  if (c.badge) return <Tag b={c} />
  return (
    <Group gap="xs" wrap="nowrap">
      {c.avatar && <Face p={c.avatar} size={28} />}
      <Stack gap={0}>
        <Group gap={6} wrap="nowrap">
          <NodeIcon name={icon} size={16} />
          <Text inherit c={toneColor(c.tone)} fw={c.weight === 'bold' ? 600 : undefined}>{c.text}</Text>
        </Group>
        {c.sub && <Text size="xs" c="dimmed">{c.sub}</Text>}
      </Stack>
    </Group>
  )
}

const cellText = (c: Cell | undefined) => (c === undefined ? '' : typeof c === 'string' ? c : `${c.text} ${c.sub ?? ''}`)

function SmartTable({ n, a }: { n: PageNode; a: NodeActions }) {
  const { t } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const [query, setQuery] = useState('')
  const [picked, setPicked] = useState<string[]>([])
  const all = useMemo(() => n.columns ?? [], [n.columns])
  const cols = phone ? all.filter((c) => c.hide !== 'phone') : all
  const rows = useMemo(() => {
    const q = query.trim().toLowerCase()
    return (n.rows ?? []).filter((r) => !q || all.some((c) => cellText(r.cells[c.key]).toLowerCase().includes(q)))
  }, [n.rows, query, all])
  const withButtons = rows.some((r) => r.buttons?.length)
  const withOpen = rows.some((r) => r.open)
  const main = cols.find((c) => c.main) ?? cols[0]
  const toggle = (id: string) => setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : [...p, id]))
  const placeholder = n.search && n.search !== 'true' ? n.search : t('modulePage.search')
  const top = (
    <>
      {n.search && (
        <TextInput leftSection={<IconSearch size={16} />} placeholder={placeholder} aria-label={placeholder}
          value={query} onChange={(e) => setQuery(e.currentTarget.value)} maw={phone ? undefined : 320} />
      )}
      {n.select && picked.length > 0 && (
        <Paper withBorder p="xs" radius="md" bg="var(--mantine-color-teal-light)">
          <Group justify="space-between">
            <Text size="sm" fw={600}>{t('modulePage.picked', { count: picked.length })}</Text>
            <Buttons list={n.select.actions.map((b) => ({ ...b, arg: picked.join(',') }))} a={a} size="xs" />
          </Group>
        </Paper>
      )}
    </>
  )
  if (rows.length === 0) return <Stack gap="xs">{top}<Text c="dimmed" size="sm">{n.empty || t('modulePage.empty')}</Text></Stack>
  if (phone && n.phone !== 'scroll' && main) {
    return (
      <Stack gap="xs">
        {top}
        {rows.map((r, i) => (
          <Card key={i} withBorder padding="sm" radius="md" c={toneColor(r.tone)} style={{ cursor: r.open ? 'pointer' : undefined }}
            onClick={() => r.open && a.open(r.open)}>
            <Group justify="space-between" wrap="nowrap" align="flex-start">
              <Group gap="sm" wrap="nowrap" align="flex-start">
                {n.select && r.id && (
                  <Checkbox checked={picked.includes(r.id)} onChange={() => toggle(r.id!)} onClick={(e) => e.stopPropagation()} aria-label={cellText(r.cells[main.key])} />
                )}
                <Box>
                  <Text fw={600} size="sm" component="div"><CellView c={r.cells[main.key]} /></Text>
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
        <Table highlightOnHover={withOpen} withTableBorder verticalSpacing="sm">
          <Table.Thead>
            <Table.Tr>
              {n.select && <Table.Th w={40} />}
              {cols.map((c) => <Table.Th key={c.key} ta={c.align} w={c.width ? widths[c.width] : undefined}>{c.label}</Table.Th>)}
              {(withButtons || withOpen) && <Table.Th w={withButtons ? undefined : 40} />}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((r, i) => (
              <Table.Tr key={i} c={toneColor(r.tone)} style={{ cursor: r.open ? 'pointer' : undefined }}
                bg={n.select && r.id && picked.includes(r.id) ? 'var(--mantine-color-teal-light)' : undefined}
                onClick={() => r.open && a.open(r.open)}>
                {n.select && (
                  <Table.Td onClick={(e) => e.stopPropagation()}>
                    {r.id && <Checkbox checked={picked.includes(r.id)} onChange={() => toggle(r.id!)} aria-label={main ? cellText(r.cells[main.key]) : r.id} />}
                  </Table.Td>
                )}
                {cols.map((c) => <Table.Td key={c.key} ta={c.align}><CellView c={r.cells[c.key]} /></Table.Td>)}
                {(withButtons || withOpen) && (
                  <Table.Td ta="right" onClick={(e) => { if (r.buttons?.length) e.stopPropagation() }}>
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
      <UnstyledButton disabled={!n.collapsible} onClick={() => setShut(!shut)} aria-expanded={n.collapsible ? !shut : undefined}>
        <Group gap={6} wrap="nowrap">
          {n.collapsible && (shut ? <IconChevronRight size={18} /> : <IconChevronDown size={18} />)}
          <NodeIcon name={n.icon} size={20} />
          <Box>
            <Group gap="xs">
              <Title order={3} size="h4">{n.title}</Title>
              {n.badge && <Tag b={n.badge} />}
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
  const edge = toneColor(n.tone)
  return (
    <Paper withBorder radius="md" p="lg" bg={n.variant === 'subtle' ? 'var(--mantine-color-default-hover)' : undefined}
      style={edge ? { borderLeft: `4px solid var(--mantine-color-${edge}-filled)` } : undefined}>
      <Stack gap="md">{head}{body}</Stack>
    </Paper>
  )
}

function DocumentView({ n }: { n: PageNode }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  const copy = () => {
    void navigator.clipboard?.writeText(n.text ?? '').then(() => setCopied(true))
  }
  const print = () => {
    const f = document.createElement('iframe')
    f.style.cssText = 'position: fixed; width: 0; height: 0; border: 0'
    document.body.appendChild(f)
    const d = f.contentDocument
    if (!d) return
    const pre = d.createElement('pre')
    pre.style.cssText = 'font: 12pt/1.6 Georgia, "Times New Roman", serif; white-space: pre-wrap; margin: 2cm'
    pre.textContent = n.text ?? ''
    d.body.appendChild(pre)
    f.contentWindow?.print()
    setTimeout(() => f.remove(), 1000)
  }
  return (
    <Paper withBorder radius="md" p={0}>
      <Group justify="space-between" px="md" py="xs" style={{ borderBottom: '1px solid var(--mantine-color-default-border)' }}>
        <Text fw={600} size="sm">{n.title}</Text>
        <Group gap={4}>
          <Tooltip label={copied ? t('modulePage.copied') : t('modulePage.copy')}>
            <ActionIcon variant="subtle" aria-label={t('modulePage.copy')} onClick={copy}><IconCopy size={18} /></ActionIcon>
          </Tooltip>
          <Tooltip label={t('modulePage.print')}>
            <ActionIcon variant="subtle" aria-label={t('modulePage.print')} onClick={print}><IconPrinter size={18} /></ActionIcon>
          </Tooltip>
        </Group>
      </Group>
      <Box p="xl" maw={760} mx="auto" style={{ fontFamily: 'Georgia, "Times New Roman", serif', lineHeight: 1.6, whiteSpace: 'pre-wrap' }}>
        {n.text}
      </Box>
    </Paper>
  )
}

function CardNode({ n, a }: { n: PageNode; a: NodeActions }) {
  return (
    <Card withBorder radius="md" padding="lg" h="100%" style={{ cursor: n.open ? 'pointer' : undefined }} onClick={() => n.open && a.open(n.open)}>
      {n.image && <Card.Section mb="md"><Pic p={n.image} h={160} radius="0" /></Card.Section>}
      <Stack gap={n.gap ?? 'sm'}>
        <Group justify="space-between" wrap="nowrap" align="flex-start">
          <Group gap="sm" wrap="nowrap" align="flex-start">
            {n.icon && <IconBox><NodeIcon name={n.icon} size={20} /></IconBox>}
            <Box>
              <Text fw={600}>{n.title}</Text>
              {n.subtitle && <Text size="sm" c="dimmed">{n.subtitle}</Text>}
            </Box>
          </Group>
          {n.badge && <Tag b={n.badge} />}
        </Group>
        {n.children && n.children.length > 0 && <Nodes list={n.children} a={a} gap="sm" />}
        {n.actions?.length ? <Box onClick={(e) => e.stopPropagation()}><Buttons list={n.actions} a={a} size="xs" /></Box> : null}
      </Stack>
    </Card>
  )
}

function ListNode({ n, a }: { n: PageNode; a: NodeActions }) {
  return (
    <Paper withBorder radius="md">
      {(n.items ?? []).map((it, i) => {
        const body = (
          <Group justify="space-between" wrap="nowrap" px="md" py="sm">
            <Group gap="sm" wrap="nowrap">
              {it.avatar ? <Face p={it.avatar} /> : <NodeIcon name={it.icon} size={20} color="var(--mantine-color-dimmed)" />}
              <Box>
                <Text size="sm" fw={600}>{it.title}</Text>
                {it.subtitle && <Text size="xs" c="dimmed">{it.subtitle}</Text>}
              </Box>
            </Group>
            <Group gap="xs" wrap="nowrap">
              {it.meta && <Text size="xs" c="dimmed">{it.meta}</Text>}
              {it.badge && <Tag b={it.badge} />}
              {it.buttons?.length ? <Box onClick={(e) => e.stopPropagation()}><Buttons list={it.buttons} a={a} size="xs" /></Box> : null}
              {it.open && <IconChevronRight size={18} color="var(--mantine-color-dimmed)" />}
            </Group>
          </Group>
        )
        const border = { borderTop: i ? '1px solid var(--mantine-color-default-border)' : undefined }
        return it.open
          ? <UnstyledButton key={i} w="100%" style={border} onClick={() => a.open(it.open!)}>{body}</UnstyledButton>
          : <Box key={i} style={border}>{body}</Box>
      })}
    </Paper>
  )
}

function LocalTabs({ n, a }: { n: PageNode; a: NodeActions }) {
  return (
    <Tabs defaultValue="t0">
      <Tabs.List mb="md">
        {(n.items ?? []).map((it, i) => (
          <Tabs.Tab key={i} value={`t${i}`} leftSection={it.icon ? <NodeIcon name={it.icon} size={16} /> : undefined}
            rightSection={it.count !== undefined ? <Badge tt="none" size="sm" circle variant="light">{it.count}</Badge> : undefined}>
            {it.label}
          </Tabs.Tab>
        ))}
      </Tabs.List>
      {(n.items ?? []).map((it, i) => <Tabs.Panel key={i} value={`t${i}`}><Nodes list={it.children ?? []} a={a} /></Tabs.Panel>)}
    </Tabs>
  )
}

function EmptyNode({ n, a }: { n: PageNode; a: NodeActions }) {
  return (
    <Stack align="center" gap="xs" py="xl" ta="center">
      <NodeIcon name={n.icon} size={36} color="var(--mantine-color-dimmed)" />
      {n.title && <Text fw={600}>{n.title}</Text>}
      <Text c="dimmed" size="sm">{n.text}</Text>
      {n.buttons?.length ? <Buttons list={n.buttons} a={a} size="sm" /> : null}
    </Stack>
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
    case 'grid':
      return (
        <SimpleGrid cols={{ base: 1, sm: Math.min(n.cols || 2, 2), lg: n.cols || 2 }} spacing={n.gap ?? 'md'}>
          {(n.children ?? []).map((c, i) => <Box key={i}><Node n={c} a={a} /></Box>)}
        </SimpleGrid>
      )
    case 'split':
      return (
        <Grid gap={n.gap ?? 'lg'}>
          <Grid.Col span={{ base: 12, md: 8 }}><Nodes list={n.children ?? []} a={a} /></Grid.Col>
          <Grid.Col span={{ base: 12, md: 4 }}><Nodes list={n.aside ?? []} a={a} /></Grid.Col>
        </Grid>
      )
    case 'card':
      return <CardNode n={n} a={a} />
    case 'heading': {
      const level = n.level || 2
      return (
        <Group gap="xs">
          <NodeIcon name={n.icon} size={level === 1 ? 24 : 20} />
          <Title order={(level + 1) as 2 | 3 | 4} size={level === 1 ? 'h3' : level === 3 ? 'h5' : 'h4'} c={toneColor(n.tone)} ta={n.align}>{n.text}</Title>
        </Group>
      )
    }
    case 'text':
      return (
        <Text component="div" size={n.size} fw={n.weight === 'bold' ? 600 : undefined} ta={n.align} c={toneColor(n.tone)}>
          <MiniMarkdown text={n.text ?? ''} />
        </Text>
      )
    case 'badge':
      return <Box><Tag b={{ text: n.text ?? '', tone: n.tone }} size={n.size === 'lg' || n.size === 'xl' ? 'lg' : n.size === 'xs' || n.size === 'sm' ? 'sm' : 'md'} /></Box>
    case 'fields':
      return (
        <SimpleGrid cols={{ base: 1, sm: n.cols || 2 }} spacing="lg" verticalSpacing="sm">
          {(n.items ?? []).map((it, i) => (
            <Box key={i}>
              <Group gap={4}>
                <NodeIcon name={it.icon} size={14} color="var(--mantine-color-dimmed)" />
                <Text size="xs" c="dimmed" fw={500}>{it.label}</Text>
              </Group>
              {it.badge ? <Box mt={2}><Tag b={it.badge} /></Box> : <Text fw={500} c={toneColor(it.tone)}>{it.value}</Text>}
              {it.hint && <Text size="xs" c="dimmed">{it.hint}</Text>}
            </Box>
          ))}
        </SimpleGrid>
      )
    case 'table':
      return <SmartTable n={n} a={a} />
    case 'list':
      return <ListNode n={n} a={a} />
    case 'tabs':
      // Tabs whose items hold blocks switch here; the others ask the module with their arg.
      return (n.items ?? []).some((it) => it.children) ? <LocalTabs n={n} a={a} /> : <Block b={n as PageBlock} a={a} />
    case 'document':
      return <DocumentView n={n} />
    case 'image':
      return (
        <Stack gap={4}>
          <Pic p={n.image} h={imageHeights[n.size ?? 'md']} fit={n.fit} />
          {n.caption && <Text size="xs" c="dimmed">{n.caption}</Text>}
        </Stack>
      )
    case 'gallery':
      return (
        <SimpleGrid cols={{ base: 2, sm: 3, lg: 4 }} spacing={n.gap ?? 'sm'}>
          {(n.items ?? []).map((it, i) => (
            <Stack key={i} gap={4}>
              {it.image?.src
                ? <Anchor href={it.image.src} target="_blank" rel="noreferrer"><Pic p={it.image} h={140} /></Anchor>
                : <Pic p={it.image} h={140} />}
              {it.text && <Text size="xs" c="dimmed">{it.text}</Text>}
            </Stack>
          ))}
        </SimpleGrid>
      )
    case 'files':
      return <FilesNode n={n} />
    case 'empty':
      return <EmptyNode n={n} a={a} />
    default:
      return <Block b={n as PageBlock} a={a} />
  }
}

/** A files block (#499): the module's photos and PDFs, each opening through a link signed for the viewer. */
function FilesNode({ n }: { n: PageNode }) {
  const { t } = useTranslation()
  return (
    <Stack gap={6}>
      {n.title && <Text fw={600}>{n.title}</Text>}
      {(n.items ?? []).map((it, i) => {
        const f = it.fileInfo
        const label = it.text || f?.name
        if (!f?.url) {
          return (
            <Group key={i} gap="xs" wrap="nowrap">
              <IconBox><IconFileOff size={18} /></IconBox>
              <Text size="sm" c="dimmed">{label ? `${label} · ` : ''}{t('modulePage.noFile')}</Text>
            </Group>
          )
        }
        return (
          <Group key={i} gap="xs" wrap="nowrap">
            <IconBox>{f.kind === 'pdf' ? <IconFileTypePdf size={18} /> : <IconPhoto size={18} />}</IconBox>
            <Box style={{ minWidth: 0 }}>
              <Anchor href={f.url} target="_blank" rel="noreferrer" size="sm" style={{ wordBreak: 'break-word' }}>{label}</Anchor>
              <Text size="xs" c="dimmed">{it.text && it.text !== f.name ? `${f.name} · ` : ''}{formatSize(f.size)}</Text>
            </Box>
          </Group>
        )
      })}
    </Stack>
  )
}

function IconBox({ children }: { children: ReactNode }) {
  return (
    <Box w={36} h={36} style={{ borderRadius: 8, display: 'grid', placeItems: 'center', background: 'var(--mantine-color-teal-light)', color: 'var(--mantine-color-teal-filled)', flexShrink: 0 }}>
      {children}
    </Box>
  )
}

export function Nodes({ list, a, gap }: { list: PageNode[]; a: NodeActions; gap?: Size }) {
  return <Stack gap={gap ?? 'lg'}>{list.map((n, i) => <Node key={i} n={n} a={a} />)}</Stack>
}

/** A page's nodes with the drawings of the icons it names. */
export function PageBody({ blocks, icons, a }: { blocks: PageNode[]; icons?: Record<string, unknown>; a: NodeActions }) {
  return <IconsCtx.Provider value={icons ?? {}}><Nodes list={blocks} a={a} /></IconsCtx.Provider>
}

/** The page head: crumbs, title, subtitle, badge, the page's own actions and the overflow menu. */
export function PageHead({ crumbs, title, subtitle, badge, actions, menu, a }: {
  crumbs?: PageCrumb[]; title: string; subtitle?: string; badge?: { text: string; tone?: Tone }
  actions?: PageButton[]; menu?: PageButton[]; a: NodeActions
}) {
  const { t } = useTranslation()
  return (
    <Stack gap={6}>
      {crumbs && crumbs.length > 0 && (
        <Breadcrumbs separator="›" separatorMargin={6} style={{ flexWrap: 'wrap' }}>
          {crumbs.map((c, i) => (c.page
            ? <Anchor key={i} size="sm" c="dimmed" component="button" type="button" onClick={() => a.open({ page: c.page, arg: c.arg })}>{c.label}</Anchor>
            : <Text key={i} size="sm" c="dimmed">{c.label}</Text>))}
        </Breadcrumbs>
      )}
      <Group justify="space-between" align="flex-start" wrap="wrap" gap="sm">
        <Box>
          <Group gap="sm" align="center">
            <Title order={1} size="h2">{title}</Title>
            {badge && <Tag b={badge} size="lg" />}
          </Group>
          {subtitle && <Text c="dimmed" mt={2}>{subtitle}</Text>}
        </Box>
        <Group gap="xs">
          <Buttons list={actions} a={a} />
          {menu && menu.length > 0 && (
            <Menu position="bottom-end">
              <Menu.Target><ActionIcon variant="default" size="lg" aria-label={t('modulePage.more')}><IconDots size={18} /></ActionIcon></Menu.Target>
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
