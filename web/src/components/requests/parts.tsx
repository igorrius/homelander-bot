import { ActionIcon, Anchor, Badge, Button, Card, Group, Paper, SegmentedControl, SimpleGrid, Stack, Text, Textarea, ThemeIcon, Title, Tooltip } from '@mantine/core'
import {
  IconAlertTriangle, IconArrowRight, IconBolt, IconBucket, IconBuilding, IconCamera, IconCar, IconClock, IconDoor, IconDroplet, IconElevator,
  IconEye, IconFile, IconFlame, IconKey, IconLock, IconTool, IconTrash, IconTree, IconWifi,
  IconWorld, type Icon,
} from '@tabler/icons-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import type { TFunction } from 'i18next'
import {
  requestFileUrl, uploadRequestFile, type Process, type RequestDue, type RequestEntry, type RequestFile, type RequestUrgency, type RequestView,
} from '../../api/requests'
import { dueText } from '../../lib/deadlines'
import { errorText } from '../../lib/errors'
import { FilesPicker } from '../FilesPicker'
import { isFinal, personName, placeText, stateName } from '../../lib/requests'
import { formatDateTime, formatSize } from '../../lib/format'

/** The icons a category may take (domain.RequestCategoryIcons). */
const categoryIcons: Record<string, Icon> = {
  wrench: IconTool, droplet: IconDroplet, bolt: IconBolt, elevator: IconElevator, flame: IconFlame, trash: IconTrash,
  broom: IconBucket, key: IconKey, tree: IconTree, door: IconDoor, camera: IconCamera, wifi: IconWifi, car: IconCar,
  building: IconBuilding, alert: IconAlertTriangle, other: IconTool,
}

export function CategoryIcon({ icon, size = 18 }: { icon: string; size?: number }) {
  const C = categoryIcons[icon] ?? IconTool
  return <C size={size} stroke={1.6} />
}

export function UrgencyBadge({ u }: { u: Pick<RequestUrgency, 'name' | 'color'> | undefined }) {
  if (!u) return null
  return <Badge color={u.color} variant="light" size="sm">{u.name}</Badge>
}

const stateColors: Record<string, string> = { new: 'blue', accepted: 'cyan', in_work: 'orange', done: 'teal', closed: 'gray', rejected: 'red', cancelled: 'gray', in_project: 'indigo' }

export function StateBadge({ p, state, isPublic }: { p: Process | undefined; state: string; isPublic?: boolean }) {
  const { i18n } = useTranslation()
  return <Badge color={stateColors[state] ?? 'violet'} variant={isFinal(p, state) ? 'outline' : 'filled'} size="sm">{stateName(p, state, i18n.language, isPublic)}</Badge>
}

/** When a request is due: how long is left, or how long ago it should have been done. */
export function DueBadge({ due }: { due: RequestDue | null | undefined }) {
  const { t, i18n } = useTranslation()
  if (!due) return null
  const { text, color } = dueText(t, due)
  return (
    <Tooltip label={`${due.whole ? t('requests.due.whole') : t('requests.due.step')}: ${due.at ? formatDateTime(due.at, i18n.language) : t('requests.due.pausedHint')}`}>
      <Badge color={color} variant={color === 'red' ? 'filled' : 'light'} size="sm" tt="none" leftSection={<IconClock size={12} />} style={{ flexShrink: 0 }} data-testid="due-badge">{text}</Badge>
    </Tooltip>
  )
}

/** A file of an entry: a photo as a thumbnail, anything else as a link. */
export function FileChip({ requestId, f }: { requestId: number; f: RequestFile }) {
  const url = requestFileUrl(requestId, f)
  if (f.contentType.startsWith('image/')) {
    return (
      <Anchor href={url} target="_blank" rel="noreferrer" aria-label={f.name}>
        <img src={url} alt={f.name} style={{ width: 96, height: 72, objectFit: 'cover', borderRadius: 6, display: 'block' }} />
      </Anchor>
    )
  }
  return (
    <Button component="a" href={url} target="_blank" rel="noreferrer" size="xs" variant="default" leftSection={<IconFile size={14} />}>
      {f.name} · {formatSize(f.size)}
    </Button>
  )
}

/** What a timeline entry says beyond its text: a move, an assignment. */
function entryLine(t: TFunction, v: RequestView, e: RequestEntry, lang: string, isPublic: boolean): string {
  const d = (e.data ?? {}) as Record<string, unknown>
  if (e.kind === 'transition') {
    const to = stateName(v.processGraph, String(d.to ?? ''), lang, isPublic)
    if (d.deadline) return t('requests.entry.deadlineMoved', { to })
    return d.manual ? t('requests.entry.moved', { to }) : t('requests.entry.transition', { to })
  }
  if (e.kind === 'assignment') {
    const ids = (d.assignees as number[] | undefined) ?? []
    return ids.length ? t('requests.entry.assigned', { names: ids.map((id) => personName(v, id, t)).join(', ') }) : t('requests.entry.unassigned')
  }
  if (e.kind === 'follow') return t('requests.entry.follow')
  if (e.kind === 'approval') return d.vote === 'approve' ? t('requests.entry.approved') : t('requests.entry.rejected')
  if (e.kind === 'field') {
    const label = pickText(d.label as Record<string, string> | undefined, lang) || String(d.field ?? '')
    let value = String(d.value ?? '')
    if (d.type === 'select') value = pickText(d.option as Record<string, string> | undefined, lang) || value
    if (d.type === 'checkbox') value = value === 'true' ? t('common.yes') : t('common.no')
    if (d.type === 'urgency') value = t('requests.entry.urgencyChanged')
    return `${label}: ${value}`
  }
  if (e.kind === 'system') {
    if (d.deadline_passed) return t(d.whole ? 'requests.entry.deadlineWhole' : 'requests.entry.deadlineStep', { due: formatDateTime(String(d.due ?? ''), lang) })
    if (d.deadline_urgency) return t('requests.entry.deadlineUrgency', { name: d.urgency_name })
    if (d.deadline_stuck) return t('requests.entry.deadlineStuck', { edge: pickText(v.processGraph.edges.find((x) => x.id === d.deadline_stuck)?.label, lang) || String(d.deadline_stuck) })
    if (d.merged_into) return t('requests.entry.merged', { number: d.merged_into })
    if (d.duplicate) return t('requests.entry.duplicate', { number: d.duplicate })
    if (d.unmerged_from) return t('requests.entry.unmerged', { number: d.unmerged_from })
    if (d.duplicate_removed) return t('requests.entry.duplicateRemoved', { number: d.duplicate_removed })
    const title = typeof d.project_title === 'string' ? d.project_title : ''
    if (d.project_linked) return title ? t('requests.entry.projectLinked', { title }) : t('requests.project.planned')
    if (d.project_unlinked) return t('requests.entry.projectUnlinked', { title })
    if (d.project_update) return t('requests.entry.projectUpdate', { title })
    if (d.project_status) return t('requests.entry.projectStatus', { title, status: t(`projects.status.${String(d.project_status)}`) })
    if (d.process_version) return t('requests.entry.processVersion', { version: d.process_version, to: stateName(v.processGraph, String(d.to ?? ''), lang, isPublic) })
  }
  return ''
}

/** One entry of the timeline. */
function Entry({ v, e, isPublicView, onPublish }: { v: RequestView; e: RequestEntry; isPublicView: boolean; onPublish?(id: number): void }) {
  const { t, i18n } = useTranslation()
  const line = entryLine(t, v, e, i18n.language, isPublicView)
  const auto = e.authorModule?.startsWith('rule:') || !e.authorUserId && Object.keys(e.data ?? {}).some((k) => k.startsWith('deadline'))
  const who = auto ? t('requests.automatic') : e.authorModule ? t('requests.module', { code: e.authorModule }) : personName(v, e.authorUserId, t)
  return (
    <Paper withBorder p="sm" radius="md" data-testid={`entry-${e.id}`}
      bg={e.public ? undefined : 'var(--mantine-color-yellow-light)'}>
      <Group justify="space-between" gap="xs" wrap="nowrap" mb={line || e.text || e.files.length ? 4 : 0}>
        <Group gap={6} wrap="nowrap" style={{ minWidth: 0 }}>
          {!e.public && <Tooltip label={t('requests.teamOnly')}><IconLock size={14} aria-label={t('requests.teamOnly')} /></Tooltip>}
          <Text size="sm" fw={600} truncate>{who}</Text>
          <Text size="xs" c="dimmed" style={{ whiteSpace: 'nowrap' }}>{formatDateTime(e.createdAt, i18n.language)}</Text>
        </Group>
        {onPublish && !e.public && e.kind === 'comment' && !e.erased && (
          <Tooltip label={t('requests.publishHint')}>
            <ActionIcon variant="subtle" size="sm" aria-label={t('requests.publish')} onClick={() => onPublish(e.id)}><IconWorld size={14} /></ActionIcon>
          </Tooltip>
        )}
      </Group>
      {line && <Group gap={4}><IconArrowRight size={14} /><Text size="sm" fw={500}>{line}</Text></Group>}
      {e.erased ? <Text size="sm" c="dimmed" fs="italic">{t('requests.erased')}</Text>
        : e.text && <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{e.text}</Text>}
      {e.files.length > 0 && <Group gap="xs" mt={6}>{e.files.map((f) => <FileChip key={f.id} requestId={v.id} f={f} />)}</Group>}
    </Paper>
  )
}

/** The timeline: every entry the viewer may read, oldest first; filter picks a part. */
export function Timeline({ v, filter, isPublicView, onPublish, empty }: {
  v: RequestView; filter?: (e: RequestEntry) => boolean; isPublicView: boolean; onPublish?(id: number): void; empty?: string
}) {
  const list = v.entries.filter(filter ?? (() => true))
  if (list.length === 0 && empty) return <Text size="sm" c="dimmed">{empty}</Text>
  return <Stack gap="xs">{list.map((e) => <Entry key={e.id} v={v} e={e} isPublicView={isPublicView} onPublish={onPublish} />)}</Stack>
}

/** Files chosen and uploaded at once (photos or PDF); their ids go with the form. */
export function FilePicker({ files, onChange, max = 10, label }: { files: RequestFile[]; onChange(f: RequestFile[]): void; max?: number; label?: string }) {
  const { t } = useTranslation()
  return <FilesPicker files={files} onChange={onChange} upload={uploadRequestFile} max={max} label={label} hint={t('requests.attachHint', { max })} />
}

/** The comment box: the team chooses the part; a resident's comment is always public. */
export function CommentBox({ team, pending, error, onSend }: {
  team: boolean; pending: boolean; error: unknown; onSend(v: { text: string; public: boolean; fileIds: number[] }, done: () => void): void
}) {
  const { t } = useTranslation()
  const [text, setText] = useState('')
  const [files, setFiles] = useState<RequestFile[]>([])
  const [pub, setPub] = useState(!team)
  const send = () => onSend({ text: text.trim(), public: pub, fileIds: files.map((f) => f.id) }, () => { setText(''); setFiles([]) })
  return (
    <Card withBorder data-testid="comment-box">
      <Stack gap="sm">
        {team && (
          <Group gap="sm">
            <SegmentedControl value={pub ? 'public' : 'team'} onChange={(x) => setPub(x === 'public')} aria-label={t('requests.comment.to')} data-testid="comment-to"
              data={[{ value: 'team', label: t('requests.comment.toTeam') }, { value: 'public', label: t('requests.comment.toResident') }]} />
            <Text size="xs" c="dimmed">{pub ? t('requests.comment.publicHint') : t('requests.comment.teamHint')}</Text>
          </Group>
        )}
        <Textarea autosize minRows={2} maxRows={8} placeholder={team && !pub ? t('requests.comment.teamPlaceholder') : t('requests.comment.placeholder')}
          aria-label={team && !pub ? t('requests.comment.teamPlaceholder') : t('requests.comment.placeholder')}
          value={text} onChange={(e) => setText(e.currentTarget.value)} />
        <Group justify="space-between" align="flex-end" gap="sm">
          <FilePicker files={files} onChange={setFiles} />
          <Button onClick={send} loading={pending} disabled={!text.trim() && files.length === 0} ml="auto"
            leftSection={pub ? <IconEye size={16} /> : <IconLock size={16} />}>
            {!pub ? t('requests.comment.sendTeam') : team ? t('requests.comment.sendResident') : t('requests.comment.send')}
          </Button>
        </Group>
        {!!error && <Text size="sm" c="red">{errorText(t, error)}</Text>}
      </Stack>
    </Card>
  )
}

/** A labelled fact of a request. */
function Fact({ label, children, testId }: { label: string; children: ReactNode; testId?: string }) {
  return (
    <div style={{ minWidth: 0 }} data-testid={testId}>
      <Text size="xs" c="dimmed">{label}</Text>
      <Text size="sm" component="div" style={{ overflowWrap: 'anywhere' }}>{children}</Text>
    </div>
  )
}

/** Who filed it: a person, a module or a rule; for whom, and who called. Only the team sees it. */
function people(t: TFunction, v: RequestView): { label: string; value: string }[] {
  const out: { label: string; value: string }[] = []
  const filed = v.authorModule?.startsWith('rule:') ? t('requests.filedByRule')
    : v.authorModule ? t('requests.module', { code: v.authorModule })
      : v.authorUserId ? personName(v, v.authorUserId, t) : ''
  if (filed) out.push({ label: t('requests.facts.filedBy'), value: filed })
  if (v.onBehalfUserId) out.push({ label: t('requests.facts.filedFor'), value: [personName(v, v.onBehalfUserId, t), v.onBehalfPhone].filter(Boolean).join(' · ') })
  const caller = [v.callerName, v.callerPhone].filter(Boolean).join(' · ')
  if (caller) out.push({ label: t('requests.facts.caller'), value: caller })
  return out
}

/** The heading block of a request: its title and number, one row of badges, then the labelled facts on a grid. */
export function RequestFacts({ v, isPublicView }: { v: RequestView; isPublicView: boolean }) {
  const { t, i18n } = useTranslation()
  return (
    <Stack gap="md">
      <Group gap="sm" wrap="nowrap" align="flex-start">
        <ThemeIcon variant="light" size="xl" radius="md" aria-hidden><CategoryIcon icon={v.category.icon} size={22} /></ThemeIcon>
        <Stack gap={2} style={{ minWidth: 0 }}>
          <Title order={2} size="h3" style={{ overflowWrap: 'anywhere' }}>{v.title}</Title>
          <Text size="sm" c="dimmed">{v.category.name} · №{v.number} · {formatDateTime(v.createdAt, i18n.language)}</Text>
        </Stack>
      </Group>
      <Group gap="xs">
        <StateBadge p={v.processGraph} state={v.state} isPublic={isPublicView} />
        <UrgencyBadge u={v.urgency} />
        {!isPublicView && v.dues.map((d, i) => <DueBadge key={i} due={d} />)}
      </Group>
      <SimpleGrid cols={{ base: 1, xs: 2, md: 4 }} spacing="lg" verticalSpacing="sm">
        <Fact label={t('requests.facts.place')}>{placeText(t, v.place)}</Fact>
        {!isPublicView && people(t, v).map((f) => <Fact key={f.label} label={f.label}>{f.value}</Fact>)}
        {!isPublicView && v.assignees.length > 0 && (
          <Fact label={t('requests.assignees')}>{v.assignees.map((id) => personName(v, id, t)).join(', ')}</Fact>
        )}
        {!isPublicView && v.dues.map((d, i) => {
          const auto = d.autoEdge ? pickText(v.processGraph.edges.find((e) => e.id === d.autoEdge)?.label, i18n.language) || d.autoEdge : ''
          return (
            <Fact key={i} label={d.whole ? t('requests.due.whole') : t('requests.due.step')} testId="request-due">
              {d.at ? formatDateTime(d.at, i18n.language) : t('requests.due.pausedHint')}
              {auto && <Text size="xs" c="dimmed">{t('requests.due.auto', { edge: auto })}</Text>}
            </Fact>
          )
        })}
      </SimpleGrid>
    </Stack>
  )
}
