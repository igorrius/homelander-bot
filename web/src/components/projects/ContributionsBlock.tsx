import { ActionIcon, Alert, Anchor, Badge, Button, Card, Group, Modal, NumberInput, Pagination, SegmentedControl, Select, SimpleGrid, Skeleton, Stack, Text, Textarea, TextInput, Timeline, Title } from '@mantine/core'
import { IconCheck, IconDownload, IconHistory, IconPencil, IconPlus, IconX } from '@tabler/icons-react'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import {
  contributionsPageSize, csvUrl, manageLink, payWayKinds, searchProjectPremises, useContributionHistory, useContributions, useDecide, useEditContribution, useProjectsPlace, useQueue,
  useRecordContribution, type Contribution, type ContributionFilter, type Decision, type PayWayKind, type Project, type QueueItem,
} from '../../api/projects'
import { errorText, useApiErrors } from '../../lib/errors'
import { currencySign, formatMoney, fromMinor, toMinor } from '../../lib/money'
import { premisePlace } from '../../lib/premises'
import { today, useDays } from '../../lib/projects'
import { ReasonModal } from '../../pages/admin/property/ReasonModal'
import { DayInput } from '../DayInput'
import { EmptyState } from '../EmptyState'
import { PremisePicker } from '../PremisePicker'
import { CollectedBar, ContributionStateBadge, MoneyLines } from '../ProjectParts'
import { SpentLine } from './ExpensesBlock'

/** Where a contribution came from: "House 1 · apt 17" or the other source's name. */
function sourceText(t: TFunction, c: { premise: Contribution['premise']; otherName: string }): string {
  return c.premise ? premisePlace(t, c.premise) : c.otherName
}

/** Record a contribution the team received, or correct a confirmed one (with a reason). */
function RecordModal({ p, editing, onClose }: { p: Project; editing?: Contribution; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const place = useProjectsPlace()
  const record = useRecordContribution(p.id)
  const edit = useEditContribution(p.id)
  const [kind, setKind] = useState<'premise' | 'other'>(editing && !editing.premise ? 'other' : 'premise')
  const [premise, setPremise] = useState<number | null>(editing?.premise?.id ?? null)
  const [other, setOther] = useState(editing?.otherName ?? '')
  const stageDefault = editing?.stageId ?? p.openCollection?.stageId ?? p.stages.find((s) => s.status !== 'done' && s.status !== 'cancelled')?.id
  const [stage, setStage] = useState<string | null>(stageDefault ? String(stageDefault) : null)
  const [amount, setAmount] = useState<number | ''>(editing ? fromMinor(editing.amount) : '')
  const [way, setWay] = useState<PayWayKind>(editing?.way ?? 'cash')
  const [day, setDay] = useState(editing?.day ?? today())
  const [note, setNote] = useState(editing?.note ?? '')
  const [reason, setReason] = useState('')
  const busy = record.isPending || edit.isPending
  const { message, fields } = useApiErrors(record.error ?? edit.error)
  const save = () => {
    const input = {
      stageId: stage && p.stages.length > 0 ? Number(stage) : undefined, premiseId: kind === 'premise' ? premise : null,
      otherName: kind === 'other' ? other : '', amount: amount === '' ? 0 : toMinor(amount), way, day, note,
    }
    if (editing) edit.mutate({ cid: editing.id, input: { ...input, reason } }, { onSuccess: onClose })
    else record.mutate(input, { onSuccess: onClose })
  }
  const ready = amount !== '' && amount > 0 && (kind === 'premise' ? premise !== null : other.trim() !== '') && (!editing || reason.trim() !== '')
  return (
    <Modal opened onClose={onClose} title={t(editing ? 'manage.contributions.editTitle' : 'manage.contributions.recordTitle')} centered size="lg">
      <Stack gap="sm" data-testid="record-modal">
        {!editing && <Text size="sm" c="dimmed">{t('manage.contributions.recordHint')}</Text>}
        <SegmentedControl value={kind} onChange={(v) => setKind(v as 'premise' | 'other')} fullWidth
          data={[{ value: 'premise', label: t('manage.contributions.fromPremise') }, { value: 'other', label: t('manage.contributions.fromOther') }]} />
        {kind === 'premise' ? (
          <PremisePicker label={t('manage.contributions.premise')} description={t('manage.contributions.premiseHint')} value={premise}
            initial={editing?.premise ?? undefined} onChange={(id) => setPremise(id)} search={searchProjectPremises[place]} error={fields.premiseId ?? fields.source} />
        ) : (
          <TextInput label={t('manage.contributions.otherName')} description={t('manage.contributions.otherHint')} value={other} maxLength={120}
            onChange={(e) => setOther(e.currentTarget.value)} error={fields.otherName ?? fields.source} />
        )}
        {p.stages.length > 0 && (
          <Select label={t('manage.contributions.stage')} value={stage} onChange={setStage} allowDeselect={false} error={fields.stageId}
            data={p.stages.map((s, i) => ({ value: String(s.id), label: `${i + 1}. ${s.title}` }))} />
        )}
        <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="sm">
          <NumberInput label={t('cabinet.contribute.amount', { currency: currencySign(p.currency, i18n.language) })} value={amount} min={0} decimalScale={2} thousandSeparator=" "
            onChange={(v) => setAmount(typeof v === 'number' ? v : '')} error={fields.amount} required />
          <Select label={t('cabinet.contribute.way')} value={way} allowDeselect={false} onChange={(v) => setWay((v ?? 'cash') as PayWayKind)}
            data={payWayKinds.map((k) => ({ value: k, label: t(`projects.pay.${k}`) }))} error={fields.way} />
        </SimpleGrid>
        <DayInput label={t('cabinet.contribute.day')} value={day} onChange={setDay} error={fields.day} />
        <Textarea label={t('cabinet.contribute.note')} value={note} onChange={(e) => setNote(e.currentTarget.value)} autosize minRows={2} maxLength={300}
          error={fields.note} />
        {editing && (
          <Textarea label={t('manage.contributions.editReason')} value={reason} onChange={(e) => setReason(e.currentTarget.value)} autosize minRows={2}
            maxLength={500} required error={fields.reason} />
        )}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={save} loading={busy} disabled={!ready} data-testid="record-save">{t('common.save')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

const actionColors: Record<string, string> = { submitted: 'orange', recorded: 'blue', confirmed: 'teal', rejected: 'red', withdrawn: 'gray', updated: 'blue', cancelled: 'gray' }

/** Every version of one contribution: who, when, what and why. */
function HistoryModal({ p, cid, onClose }: { p: Project; cid: number; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const { day } = useDays()
  const history = useContributionHistory(p.id, cid)
  const when = (s: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(s))
  return (
    <Modal opened onClose={onClose} title={t('manage.contributions.history')} centered size="lg">
      {history.isPending ? <Skeleton h={120} /> : history.isError ? <Alert color="red">{errorText(t, history.error)}</Alert> : (
        <Timeline bulletSize={14} lineWidth={2} data-testid="history">
          {history.data.history.map((e, i) => (
            <Timeline.Item key={i} color={actionColors[e.action]} title={<Text size="sm" fw={600}>{t(`manage.contributions.action.${e.action}`)}</Text>}>
              <Text size="sm">
                {sourceText(t, e)} · {formatMoney(e.amount, p.currency, i18n.language)} · {t(`projects.pay.${e.way}`)} · {day(e.day)}
              </Text>
              {e.note && <Text size="xs" c="dimmed">{e.note}</Text>}
              {e.reason && <Text size="xs">{t('projects.money.reason', { reason: e.reason })}</Text>}
              <Text size="xs" c="dimmed">{[e.by, when(e.at)].filter(Boolean).join(' · ')}</Text>
            </Timeline.Item>
          ))}
        </Timeline>
      )}
    </Modal>
  )
}

/** Confirm, or reject / cancel with a reason, from a row or the queue. */
function useDecisions() {
  const decide = useDecide()
  const [asking, setAsking] = useState<{ id: number; cid: number; action: 'reject' | 'cancel' } | null>(null)
  const run = (id: number, cid: number, decision: Decision) => decide.mutate({ id, cid, decision }, { onSuccess: () => setAsking(null) })
  return { decide, asking, setAsking, run }
}

function DecisionModal({ d }: { d: ReturnType<typeof useDecisions> }) {
  const { t } = useTranslation()
  if (!d.asking) return null
  const a = d.asking
  return (
    <ReasonModal opened title={t(`manage.contributions.${a.action}Title`)} hint={t(`manage.contributions.${a.action}Hint`)}
      action={t(`manage.contributions.${a.action}`)} error={d.decide.error} busy={d.decide.isPending}
      onClose={() => { d.decide.reset(); d.setAsking(null) }} onConfirm={(reason) => d.run(a.id, a.cid, { action: a.action, reason })} />
  )
}

function ContributionRow({ p, c, d, onEdit, onHistory }: {
  p: Project; c: Contribution; d: ReturnType<typeof useDecisions>; onEdit(): void; onHistory(): void
}) {
  const { t, i18n } = useTranslation()
  const { day } = useDays()
  const stage = p.stages.find((s) => s.id === c.stageId)
  const who = c.origin === 'resident' ? t('manage.contributions.saidBy', { name: c.createdBy }) : t('manage.contributions.recordedBy', { name: c.createdBy })
  return (
    <Card withBorder padding="sm" data-testid={`contribution-${c.id}`}>
      <Group justify="space-between" align="flex-start" gap="sm">
        <Stack gap={2} style={{ minWidth: 0, flex: '1 1 220px' }}>
          <Group gap={6} wrap="nowrap">
            <Text fw={600} style={{ minWidth: 0 }}>{sourceText(t, c)}</Text>
            {!c.premise && <Badge size="xs" variant="outline" color="grape" style={{ flex: 'none' }}>{t('manage.contributions.otherBadge')}</Badge>}
          </Group>
          <Text size="sm">
            {formatMoney(c.amount, p.currency, i18n.language)} · {t(`projects.pay.${c.way}`)} · {day(c.day)}{stage ? ` · ${stage.title}` : ''}
          </Text>
          <Text size="xs" c="dimmed">
            {[c.createdBy ? who : '', c.confirmedBy && c.state === 'confirmed' && c.origin === 'resident'
              ? t('manage.contributions.confirmedBy', { name: c.confirmedBy }) : ''].filter(Boolean).join(' · ')}
          </Text>
          {c.note && <Text size="xs" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{c.note}</Text>}
          {c.reason && <Text size="xs">{t('projects.money.reason', { reason: c.reason })}</Text>}
        </Stack>
        <Group gap={6} wrap="wrap" justify="flex-end">
          <ContributionStateBadge state={c.state} />
          {p.can.money && c.state === 'pending' && (
            <>
              <Button size="compact-sm" color="teal" leftSection={<IconCheck size={14} />} loading={d.decide.isPending} style={{ flex: 'none' }}
                onClick={() => d.run(p.id, c.id, { action: 'confirm' })} data-testid={`confirm-${c.id}`}>
                {t('manage.contributions.confirm')}
              </Button>
              <ActionIcon variant="subtle" color="red" onClick={() => d.setAsking({ id: p.id, cid: c.id, action: 'reject' })}
                aria-label={t('manage.contributions.reject')} data-testid={`reject-${c.id}`}>
                <IconX size={16} />
              </ActionIcon>
            </>
          )}
          {p.can.money && c.state === 'confirmed' && (
            <>
              <ActionIcon variant="subtle" color="gray" onClick={onEdit} aria-label={t('manage.contributions.edit')}><IconPencil size={16} /></ActionIcon>
              <ActionIcon variant="subtle" color="red" onClick={() => d.setAsking({ id: p.id, cid: c.id, action: 'cancel' })}
                aria-label={t('manage.contributions.cancel')}>
                <IconX size={16} />
              </ActionIcon>
            </>
          )}
          <ActionIcon variant="subtle" color="gray" onClick={onHistory} aria-label={t('manage.contributions.history')}><IconHistory size={16} /></ActionIcon>
        </Group>
      </Group>
    </Card>
  )
}

/**
 * The project's contributions for the Money and Project team and admins: totals with what waits, the list with
 * its filters, and — for the Money tick — record, confirm, reject, edit and cancel (§5.2).
 */
export function ContributionsBlock({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const place = useProjectsPlace()
  const [filter, setFilter] = useState<ContributionFilter>(p.totals?.pending && p.totals.pending.count > 0 ? 'pending' : 'all')
  const [page, setPage] = useState(1)
  const list = useContributions(p.id, filter, page)
  const d = useDecisions()
  const [recording, setRecording] = useState<Contribution | 'new' | null>(null)
  const [history, setHistory] = useState<number | null>(null)
  const ts = p.teamSuggest
  return (
    <Card withBorder data-testid="manage-contributions">
      <Stack gap="sm">
        <Stack gap={2}>
          <Title order={2} size="h4">{t('manage.contributions.title')}</Title>
          <Text size="sm" c="dimmed">{t(p.can.money ? 'manage.contributions.hint' : 'manage.contributions.hintView')}</Text>
        </Stack>
        {p.totals && (
          <>
            <CollectedBar collected={p.totals.collected} target={p.totals.target} currency={p.currency} />
            <MoneyLines others={p.totals.others} contributed={p.totals.contributed} counted={p.counted ?? 0} pending={p.totals.pending} currency={p.currency} />
            <SpentLine p={p} />
          </>
        )}
        {ts?.perPremise ? <Text size="sm" c="dimmed">{t('projects.money.perPremise', { amount: formatMoney(ts.perPremise, p.currency, i18n.language) })}</Text> : null}
        {ts && ts.areaMissing > 0 && <Alert color="yellow" data-testid="area-missing">{t('manage.contributions.areaMissing', { n: ts.areaMissing })}</Alert>}
        <Group justify="space-between" gap="sm">
          <SegmentedControl size="xs" value={filter} onChange={(v) => { setFilter(v as ContributionFilter); setPage(1) }}
            data={(['pending', 'confirmed', 'all'] as const).map((f) => ({ value: f, label: t(`manage.contributions.filter.${f}`) }))} />
          <Group gap="xs">
            {p.can.export && (
              <Button component="a" href={csvUrl(place, p.id, 'contributions', i18n.language)} variant="subtle" size="xs" leftSection={<IconDownload size={14} />}
                data-testid="contributions-csv">
                contributions.csv
              </Button>
            )}
            {p.can.money && (
              <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setRecording('new')} data-testid="record-contribution">
                {t('manage.contributions.record')}
              </Button>
            )}
          </Group>
        </Group>
        {list.isPending ? <Skeleton h={80} /> : list.isError ? <Alert color="red">{errorText(t, list.error)}</Alert>
          : list.data.items.length === 0 ? <Text size="sm" c="dimmed">{t(`manage.contributions.empty.${filter}`)}</Text>
          : list.data.items.map((c) => (
            <ContributionRow key={c.id} p={p} c={c} d={d} onEdit={() => setRecording(c)} onHistory={() => setHistory(c.id)} />
          ))}
        {list.data && list.data.total > contributionsPageSize && (
          <Pagination size="sm" total={Math.ceil(list.data.total / contributionsPageSize)} value={page} onChange={setPage} data-testid="contributions-pages" />
        )}
        {d.decide.error && !d.asking && <Alert color="red">{errorText(t, d.decide.error)}</Alert>}
      </Stack>
      <DecisionModal d={d} />
      {recording && <RecordModal p={p} editing={recording === 'new' ? undefined : recording} onClose={() => setRecording(null)} />}
      {history !== null && <HistoryModal p={p} cid={history} onClose={() => setHistory(null)} />}
    </Card>
  )
}

function QueueCard({ it, d }: { it: QueueItem; d: ReturnType<typeof useDecisions> }) {
  const { t, i18n } = useTranslation()
  const place = useProjectsPlace()
  const { day } = useDays()
  return (
    <Card withBorder padding="md" data-testid={`queue-${it.id}`}>
      <Stack gap={6}>
        <Group justify="space-between" align="flex-start" gap="sm">
          <Stack gap={0} style={{ minWidth: 0, flex: '1 1 220px' }}>
            <Anchor component={Link} to={manageLink(place, it.project.id)} size="sm" fw={600}>{it.project.title}</Anchor>
            {it.stageTitle && <Text size="xs" c="dimmed">{it.stageTitle}</Text>}
          </Stack>
          <Text fw={700} style={{ flex: 'none' }}>{formatMoney(it.amount, it.project.currency, i18n.language)}</Text>
        </Group>
        <Text size="sm">{sourceText(t, it)} · {t(`projects.pay.${it.way}`)} · {day(it.day)}</Text>
        <Text size="xs" c="dimmed">{t('manage.contributions.saidBy', { name: it.createdBy })}</Text>
        {it.note && <Text size="sm" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{it.note}</Text>}
        <Group gap="xs" justify="flex-end">
          <Button variant="default" color="red" leftSection={<IconX size={14} />} onClick={() => d.setAsking({ id: it.project.id, cid: it.id, action: 'reject' })}>
            {t('manage.contributions.reject')}
          </Button>
          <Button color="teal" leftSection={<IconCheck size={14} />} loading={d.decide.isPending && d.decide.variables?.cid === it.id}
            onClick={() => d.run(it.project.id, it.id, { action: 'confirm' })} data-testid={`queue-confirm-${it.id}`}>
            {t('manage.contributions.confirm')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

/**
 * The confirmation queue, oldest first: in the cabinet the pending "I contributed" of the person's Money-tick
 * projects, in the admin panel those of projects without an active Money member.
 */
export function QueueList() {
  const { t } = useTranslation()
  const place = useProjectsPlace()
  const queue = useQueue()
  const d = useDecisions()
  if (queue.isPending) return <Skeleton h={120} radius="md" />
  if (queue.isError) return <Alert color="red">{errorText(t, queue.error)}</Alert>
  return (
    <Stack>
      <Text size="sm" c="dimmed" data-testid="queue-hint">{t(place === 'admin' ? 'admin.projects.queueHint' : 'cabinet.queue.hint')}</Text>
      {queue.data.items.length === 0 ? (
        <Card><EmptyState icon={IconCheck} title={t('cabinet.queue.empty')} /></Card>
      ) : queue.data.items.map((it) => <QueueCard key={it.id} it={it} d={d} />)}
      {d.decide.error && !d.asking && <Alert color="red">{errorText(t, d.decide.error)}</Alert>}
      <DecisionModal d={d} />
    </Stack>
  )
}
