import { ActionIcon, Alert, Button, Card, Checkbox, Group, Modal, Select, Skeleton, Stack, Switch, Text, Textarea, TextInput, Timeline, Title, Tooltip } from '@mantine/core'
import { IconDownload, IconHistory, IconPencil, IconPlus, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  csvUrl, maxExpenseFiles, useDeleteExpense, useExpenseHistory, useEstimate, useExpenses, useProjectsPlace, useSaveExpense, useUpdateProject,
  type Expense, type Project,
} from '../../api/projects'
import { errorText, useApiErrors } from '../../lib/errors'
import { currencySign, formatMoney, fromMinor, toMinor } from '../../lib/money'
import { today, useDays } from '../../lib/projects'
import { ReasonModal } from '../../pages/admin/property/ReasonModal'
import { DayInput } from '../DayInput'
import { DecimalInput } from '../DecimalInput'
import { FieldRow } from '../FieldRow'
import { filesOk, useFileError } from '../../lib/projectFiles'
import { FileList, FilePicker } from './ProjectFiles'

/** A stage's name for an expense line: its number and title; nothing for a project without stages. */
function stageName(p: Project, stageId: number): string {
  const i = p.stages.findIndex((s) => s.id === stageId)
  return i < 0 ? '' : `${i + 1}. ${p.stages[i].title}`
}

/** The estimate line of an expense in words, for the team while the project keeps an estimate. */
function useLineName(p: Project): (lineId?: number) => string {
  const { t } = useTranslation()
  const estimate = useEstimate(p.id, p.can.seeEstimate)
  if (!estimate.data?.full) return () => ''
  const lines = estimate.data.lines
  return (lineId) => {
    const line = lines.find((l) => l.id === lineId)
    return line ? t('projects.estimate.line', { what: line.what }) : t('projects.estimate.outside')
  }
}

/** Add an expense, or correct one with a reason: stage, what, amount, day, receipts (up to five). */
function ExpenseModal({ p, editing, onClose }: { p: Project; editing?: Expense; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const save = useSaveExpense(p.id)
  const stageDefault = editing?.stageId ?? p.openCollection?.stageId ?? [...p.stages].reverse().find((s) => s.status !== 'done' && s.status !== 'cancelled')?.id ?? p.stages.at(-1)?.id
  const [stage, setStage] = useState<string | null>(stageDefault ? String(stageDefault) : null)
  const estimate = useEstimate(p.id, p.can.estimate)
  const [line, setLine] = useState<string | null>(editing?.estimateLineId ? String(editing.estimateLineId) : null)
  const lines = (estimate.data?.lines ?? []).filter((l) => p.stages.length === 0 || String(l.stageId) === stage)
  // A line deleted since, or of another stage, is no line: the expense is outside the estimate.
  const lineValue = lines.some((l) => String(l.id) === line) ? line : null
  const [what, setWhat] = useState(editing?.what ?? '')
  const [amount, setAmount] = useState<number | ''>(editing ? fromMinor(editing.amount) : '')
  const [day, setDay] = useState(editing?.day ?? today())
  const [files, setFiles] = useState<File[]>([])
  const [remove, setRemove] = useState<number[]>([])
  const [reason, setReason] = useState('')
  const { message, fields } = useApiErrors(save.error)
  const fileError = useFileError(save.error)
  const kept = (editing?.files.length ?? 0) - remove.length
  const ready = what.trim() !== '' && amount !== '' && amount > 0 && filesOk(files) && (!editing || reason.trim() !== '')
  const submit = () => save.mutate({
    eid: editing?.id ?? null,
    input: { stageId: stage && p.stages.length > 0 ? Number(stage) : undefined, what, amount: amount === '' ? 0 : toMinor(amount), day, files,
      estimateLineId: estimate.data ? Number(lineValue ?? 0) : undefined,
      removeFiles: remove, reason: editing ? reason : undefined },
  }, { onSuccess: onClose })
  return (
    <Modal opened onClose={onClose} title={t(editing ? 'manage.expenses.editTitle' : 'manage.expenses.addTitle')} centered size="lg">
      <Stack gap="sm" data-testid="expense-modal">
        <TextInput label={t('manage.expenses.what')} placeholder={t('manage.expenses.whatHint')} value={what} maxLength={200} required data-autofocus
          onChange={(e) => setWhat(e.currentTarget.value)} error={fields.what} />
        {p.stages.length > 0 && (
          <Select label={t('manage.expenses.stage')} value={stage} onChange={setStage} allowDeselect={false} error={fields.stageId}
            data={p.stages.map((s, i) => ({ value: String(s.id), label: `${i + 1}. ${s.title}` }))} />
        )}
        {p.can.estimate && (
          <Select label={t('manage.expenses.line')} description={t('manage.expenses.lineHint')} placeholder={t('projects.estimate.outside')} clearable
            searchable value={lineValue} onChange={setLine} error={fields.estimateLineId} disabled={!estimate.data}
            data={lines.map((l) => ({ value: String(l.id), label: l.what }))} data-testid="expense-line" />
        )}
        <FieldRow>
          <DecimalInput label={t('manage.expenses.amount', { currency: currencySign(p.currency, i18n.language) })} value={amount}
            onChange={setAmount} error={fields.amount} required />
          <DayInput label={t('manage.expenses.day')} value={day} onChange={setDay} error={fields.day} />
        </FieldRow>
        {editing && editing.files.length > 0 && (
          <Stack gap={4}>
            <Text size="sm" fw={500}>{t('manage.expenses.files')}</Text>
            {editing.files.map((f) => (
              <Checkbox key={f.id} label={t('manage.expenses.removeFile', { name: f.name })} checked={remove.includes(f.id)}
                onChange={(e) => setRemove(e.currentTarget.checked ? [...remove, f.id] : remove.filter((x) => x !== f.id))} />
            ))}
          </Stack>
        )}
        <FilePicker files={files} onChange={setFiles} room={maxExpenseFiles - kept} label={t('manage.expenses.addFiles')} error={fileError} />
        <Text size="xs" c="dimmed">{t('manage.expenses.filesPrivacy')}</Text>
        {editing && (
          <Textarea label={t('manage.expenses.reason')} value={reason} onChange={(e) => setReason(e.currentTarget.value)} autosize minRows={2}
            maxLength={500} required error={fields.reason} />
        )}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={submit} loading={save.isPending} disabled={!ready} data-testid="expense-save">{t('common.save')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

const actionColors: Record<string, string> = { created: 'blue', updated: 'blue', deleted: 'gray' }

/** Every version of one expense: who, when, what and why. */
function ExpenseHistoryModal({ p, eid, onClose }: { p: Project; eid: number; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const { day } = useDays()
  const history = useExpenseHistory(p.id, eid)
  const lineName = useLineName(p)
  const when = (s: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(s))
  return (
    <Modal opened onClose={onClose} title={t('manage.expenses.history')} centered size="lg">
      {history.isPending ? <Skeleton h={120} /> : history.isError ? <Alert color="red">{errorText(t, history.error)}</Alert> : (
        <Timeline bulletSize={14} lineWidth={2} data-testid="expense-history">
          {history.data.history.map((e, i) => (
            <Timeline.Item key={i} color={actionColors[e.action]} title={<Text size="sm" fw={600}>{t(`manage.expenses.action.${e.action}`)}</Text>}>
              <Text size="sm" style={{ overflowWrap: 'anywhere' }}>
                {[e.what, formatMoney(e.amount, p.currency, i18n.language), day(e.day), stageName(p, e.stageId), lineName(e.estimateLineId)].filter(Boolean).join(' · ')}
              </Text>
              <Text size="xs" c="dimmed">{t('manage.expenses.fileCount', { count: e.fileIds.length })}</Text>
              {e.reason && <Text size="xs">{t('projects.money.reason', { reason: e.reason })}</Text>}
              <Text size="xs" c="dimmed">{[e.by, when(e.at)].filter(Boolean).join(' · ')}</Text>
            </Timeline.Item>
          ))}
        </Timeline>
      )}
    </Modal>
  )
}

/** One expense line: what, amount, stage and day, receipts; the team's actions when given. */
function ExpenseRow({ p, e, line, onEdit, onDelete, onHistory }: { p: Project; e: Expense; line?: string; onEdit?(): void; onDelete?(): void; onHistory?(): void }) {
  const { t, i18n } = useTranslation()
  const { day } = useDays()
  const deleted = e.state === 'deleted'
  return (
    <Card withBorder padding="sm" data-testid={`expense-${e.id}`} style={deleted ? { opacity: 0.7 } : undefined}>
      <Stack gap={6}>
        <Group justify="space-between" align="flex-start" gap="sm" wrap="nowrap">
          <Stack gap={2} style={{ minWidth: 0 }}>
            <Text fw={500} td={deleted ? 'line-through' : undefined} style={{ overflowWrap: 'anywhere' }}>{e.what}</Text>
            <Text size="xs" c="dimmed">
              {[stageName(p, e.stageId), day(e.day), e.createdBy ? t('manage.expenses.recordedBy', { name: e.createdBy }) : '', deleted ? '' : line].filter(Boolean).join(' · ')}
            </Text>
          </Stack>
          <Text fw={700} style={{ flex: 'none' }} td={deleted ? 'line-through' : undefined}>{formatMoney(e.amount, p.currency, i18n.language)}</Text>
        </Group>
        {deleted && <Text size="xs" c="red">{t('manage.expenses.deleted', { reason: e.reason, name: e.deletedBy ?? '' })}</Text>}
        {(e.files.length > 0 || onEdit || onHistory) && (
          <Group justify="space-between" align="flex-end" gap="xs" wrap="nowrap">
            <div style={{ minWidth: 0, flex: 1 }}><FileList files={e.files} /></div>
            {(onEdit || onHistory) && (
              <Group gap={4} wrap="nowrap" ml="auto">
                {onHistory && (
                  <Tooltip label={t('manage.expenses.history')}>
                    <ActionIcon variant="subtle" color="gray" onClick={onHistory} aria-label={t('manage.expenses.history')}><IconHistory size={16} /></ActionIcon>
                  </Tooltip>
                )}
                {onEdit && !deleted && (
                  <Tooltip label={t('manage.expenses.edit')}>
                    <ActionIcon variant="subtle" color="gray" onClick={onEdit} aria-label={t('manage.expenses.edit')}><IconPencil size={16} /></ActionIcon>
                  </Tooltip>
                )}
                {onDelete && !deleted && (
                  <Tooltip label={t('manage.expenses.delete')}>
                    <ActionIcon variant="subtle" color="red" onClick={onDelete} aria-label={t('manage.expenses.delete')}><IconTrash size={16} /></ActionIcon>
                  </Tooltip>
                )}
              </Group>
            )}
          </Group>
        )}
      </Stack>
    </Card>
  )
}

/** Spent (and the balance, for the team or while the project shows it), as one line. */
export function SpentLine({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  if (p.spent === null) return null
  const money = (n: number) => formatMoney(n, p.currency, i18n.language)
  return (
    <Text size="sm" data-testid="spent">
      {t('projects.expenses.spent', { amount: money(p.spent) })}
      {p.balance !== undefined && <Text span c={p.balance < 0 ? 'red' : 'dimmed'} size="sm"> · {t('projects.expenses.balance', { amount: money(p.balance) })}</Text>}
    </Text>
  )
}

/** The expense lines a viewer may see, read-only (residents with Show expense lines on, the team). */
export function ExpenseLines({ p }: { p: Project }) {
  const { t } = useTranslation()
  const list = useExpenses(p.id, p.can.seeExpenses)
  if (!p.can.seeExpenses) return null
  if (list.isPending) return <Skeleton h={60} />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  const live = list.data.items.filter((e) => e.state === 'live')
  if (live.length === 0) return <Text size="sm" c="dimmed">{t('projects.expenses.none')}</Text>
  return <Stack gap="xs" data-testid="expense-lines">{live.map((e) => <ExpenseRow key={e.id} p={p} e={e} />)}</Stack>
}

/** The team's list with add, edit, delete and history. */
function ExpensesList({ p }: { p: Project }) {
  const { t } = useTranslation()
  const list = useExpenses(p.id)
  const del = useDeleteExpense(p.id)
  const [editing, setEditing] = useState<Expense | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Expense | null>(null)
  const [history, setHistory] = useState<number | null>(null)
  const can = p.can.expenses
  const lineName = useLineName(p)
  return (
    <>
      {can && (
        <Group>
          <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} data-testid="add-expense">{t('manage.expenses.add')}</Button>
        </Group>
      )}
      {list.isPending ? <Skeleton h={60} /> : list.isError ? <Alert color="red">{errorText(t, list.error)}</Alert>
        : list.data.items.length === 0 ? <Text size="sm" c="dimmed">{t('projects.expenses.none')}</Text>
        : list.data.items.map((e) => (
          <ExpenseRow key={e.id} p={p} e={e} line={lineName(e.estimateLineId)} onEdit={can ? () => setEditing(e) : undefined} onDelete={can ? () => setDeleting(e) : undefined}
            onHistory={list.data.full ? () => setHistory(e.id) : undefined} />
        ))}
      {editing && <ExpenseModal p={p} editing={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />}
      {history !== null && <ExpenseHistoryModal p={p} eid={history} onClose={() => setHistory(null)} />}
      <ReasonModal opened={deleting !== null} title={t('manage.expenses.deleteTitle')} hint={t('manage.expenses.deleteHint')} action={t('manage.expenses.delete')}
        error={del.error} busy={del.isPending} onClose={() => { setDeleting(null); del.reset() }}
        onConfirm={(reason) => deleting && del.mutate({ eid: deleting.id, reason }, { onSuccess: () => setDeleting(null) })} />
    </>
  )
}

/**
 * Expenses in the management view (§7): the Project team (and admins) switch the part and the residents' lines; the
 * Money and Project team and admins keep the list and download the CSV.
 */
export function ExpensesBlock({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const place = useProjectsPlace()
  const update = useUpdateProject(p.id)
  const { message, fields } = useApiErrors(update.error)
  return (
    <Card withBorder data-testid="manage-expenses">
      <Stack gap="sm">
        <Stack gap={2}>
          <Title order={2} size="h4">{t('manage.expenses.title')}</Title>
          {p.expensesOn && <Text size="sm" c="dimmed">{t(p.can.expenses ? 'manage.expenses.hint' : 'manage.expenses.hintView')}</Text>}
        </Stack>
        {p.can.edit && (
          <>
            <Switch label={t('manage.expenses.switch')} description={t(p.expensesOn ? 'manage.expenses.switchHintOn' : 'manage.expenses.switchHint')}
              checked={p.expensesOn} disabled={update.isPending} onChange={(e) => update.mutate({ expensesOn: e.currentTarget.checked })}
              error={fields.expensesOn} data-testid="expenses-switch" />
            {p.expensesOn && (
              <Switch label={t('manage.expenses.showLines')} description={t('manage.expenses.showLinesHint')} checked={p.showExpenses}
                disabled={update.isPending} onChange={(e) => update.mutate({ showExpenses: e.currentTarget.checked })} data-testid="show-expenses" />
            )}
            {p.expensesOn && p.collectionOn && (p.balanceAllowed || p.showBalance) && (
              <Switch label={t('manage.expenses.showBalance')} description={t('manage.expenses.showBalanceHint')} checked={p.showBalance}
                disabled={update.isPending} onChange={(e) => update.mutate({ showBalance: e.currentTarget.checked })}
                error={fields.showBalance} data-testid="show-balance" />
            )}
            {message && <Alert color="red">{message}</Alert>}
          </>
        )}
        {p.expensesOn && (
          <>
            <Group justify="space-between" gap="sm">
              <SpentLine p={p} />
              {p.can.export && (
                <Button component="a" href={csvUrl(place, p.id, 'expenses', i18n.language)} variant="subtle" size="xs" leftSection={<IconDownload size={14} />}
                  data-testid="expenses-csv">
                  expenses.csv
                </Button>
              )}
            </Group>
            {(p.can.expenses || p.can.export) && <ExpensesList p={p} />}
          </>
        )}
      </Stack>
    </Card>
  )
}
