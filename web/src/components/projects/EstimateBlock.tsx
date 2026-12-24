import { ActionIcon, Alert, Autocomplete, Badge, Button, Card, FileButton, Group, Modal, Progress, Select, SimpleGrid, Skeleton, Stack, Switch, Table, Text, TextInput, Timeline, Title, Tooltip } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { IconDownload, IconHistory, IconPaperclip, IconPencil, IconPlus, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  estimateUrl, fileAccept, useAddEstimateFiles, useDeleteClosingFile, useDeleteEstimateLine, useEstimate, useEstimateHistory, useProjectsPlace,
  useSaveEstimateLine, useUpdateProject, type Estimate, type EstimateLine, type Project,
} from '../../api/projects'
import { errorText, useApiErrors } from '../../lib/errors'
import { currencySign, formatMoney, fromMinor, toMinor } from '../../lib/money'
import { filesOk, useFileError } from '../../lib/projectFiles'
import { DecimalInput } from '../DecimalInput'
import { FieldRow } from '../FieldRow'
import { FileList } from './ProjectFiles'
import classes from './EstimateBlock.module.css'

const sumOf = (lines: EstimateLine[]) => lines.reduce((n, l) => n + l.sum, 0)
const spentOf = (lines: EstimateLine[]) => lines.reduce((n, l) => n + l.spent, 0)

function useFormat(p: Project) {
  const { i18n } = useTranslation()
  return {
    money: (n: number) => formatMoney(n, p.currency, i18n.language),
    qty: (l: { qty: number; unit: string }) => `${new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 3 }).format(l.qty / 1000)} ${l.unit}`.trim(),
  }
}

/** Spent beside planned, as a bar: red only when over. Without expenses, the plan alone. */
function PlanFact({ p, plan }: { p: Project; plan: number }) {
  const { t } = useTranslation()
  const { money } = useFormat(p)
  if (p.spent === null) return <Text fw={600} data-testid="plan-fact">{t('projects.estimate.planned', { plan: money(plan) })}</Text>
  const over = p.spent > plan
  return (
    <Stack gap={6} data-testid="plan-fact">
      <Text fw={600}>{t('projects.estimate.spentOf', { spent: money(p.spent), plan: money(plan) })}</Text>
      <Progress value={plan > 0 ? Math.min(100, (p.spent * 100) / plan) : 0} color={over ? 'red' : 'blue'} radius="xl" aria-label={t('projects.estimate.progress')} />
      <Text size="sm" c={over ? 'red' : 'dimmed'}>
        {over ? t('projects.estimate.over', { amount: money(p.spent - plan) }) : t('projects.estimate.left', { amount: money(plan - p.spent) })}
      </Text>
    </Stack>
  )
}

function LineModal({ p, line, onClose }: { p: Project; line?: EstimateLine; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const { money } = useFormat(p)
  const save = useSaveEstimateLine(p.id)
  const { message, fields } = useApiErrors(save.error)
  const stageDefault = line?.stageId ?? p.openCollection?.stageId ?? p.stages.find((s) => s.status !== 'done' && s.status !== 'cancelled')?.id ?? p.stages.at(-1)?.id
  const [what, setWhat] = useState(line?.what ?? '')
  const [stage, setStage] = useState<string | null>(stageDefault ? String(stageDefault) : null)
  const [qty, setQty] = useState<number | ''>(line ? line.qty / 1000 : 1)
  const [unit, setUnit] = useState(line?.unit ?? '')
  const [price, setPrice] = useState<number | ''>(line ? fromMinor(line.price) : '')
  const milli = Math.round((qty || 0) * 1000)
  const ready = what.trim() !== '' && milli > 0 && price !== ''
  const submit = () => save.mutate({
    lid: line?.id ?? null,
    input: { stageId: stage && p.stages.length > 0 ? Number(stage) : undefined, what, qty: milli, unit, price: toMinor(price || 0) },
  }, { onSuccess: onClose })
  return (
    <Modal opened onClose={onClose} title={t(line ? 'manage.estimate.editTitle' : 'manage.estimate.addTitle')} centered size="lg">
      <Stack gap="sm" data-testid="estimate-line-modal">
        <TextInput label={t('manage.expenses.what')} placeholder={t('manage.expenses.whatHint')} value={what} maxLength={200} required data-autofocus
          onChange={(e) => setWhat(e.currentTarget.value)} error={fields.what} />
        {p.stages.length > 0 && (
          <Select label={t('manage.expenses.stage')} value={stage} onChange={setStage} allowDeselect={false} error={fields.stageId}
            data={p.stages.map((s, i) => ({ value: String(s.id), label: `${i + 1}. ${s.title}` }))} />
        )}
        <FieldRow>
          <DecimalInput label={t('projects.estimate.qty')} value={qty} onChange={setQty} decimalScale={3}
            required error={fields.qty} />
          <Autocomplete label={t('manage.estimate.unit')} value={unit} onChange={setUnit} maxLength={20} error={fields.unit}
            data={t('manage.estimate.units').split(',')} />
          <DecimalInput label={t('manage.estimate.price', { currency: currencySign(p.currency, i18n.language) })} value={price}
            onChange={setPrice} required error={fields.price} />
        </FieldRow>
        <Group justify="space-between">
          <Text size="sm" c="dimmed">{t('manage.estimate.sum')}</Text>
          <Text fw={700} data-testid="estimate-line-sum">{money(Math.round((milli * toMinor(price || 0)) / 1000))}</Text>
        </Group>
        {(message || fields.lines) && <Alert color="red">{message ?? fields.lines}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={submit} loading={save.isPending} disabled={!ready} data-testid="estimate-line-save">{t('common.save')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

function DeleteLineModal({ p, line, onClose }: { p: Project; line: EstimateLine; onClose(): void }) {
  const { t } = useTranslation()
  const del = useDeleteEstimateLine(p.id)
  return (
    <Modal opened onClose={onClose} title={t('manage.estimate.deleteTitle')} centered>
      <Stack gap="md">
        <Text>{t(line.spent > 0 ? 'manage.estimate.deleteSpent' : 'manage.estimate.deleteText', { what: line.what })}</Text>
        {del.error && <Alert color="red">{errorText(t, del.error)}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button color="red" loading={del.isPending} onClick={() => del.mutate(line.id, { onSuccess: onClose })}>{t('manage.expenses.delete')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

/** Every change of the estimate: who, when and the line as it became. */
function HistoryModal({ p, onClose }: { p: Project; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const { money, qty } = useFormat(p)
  const history = useEstimateHistory(p.id)
  const when = (s: string) => new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(s))
  return (
    <Modal opened onClose={onClose} title={t('manage.estimate.history')} centered size="lg">
      {history.isPending ? <Skeleton h={120} /> : history.isError ? <Alert color="red">{errorText(t, history.error)}</Alert>
        : history.data.length === 0 ? <Text size="sm" c="dimmed">{t('projects.estimate.none')}</Text> : (
          <Timeline bulletSize={14} lineWidth={2} data-testid="estimate-history">
            {history.data.map((e, i) => (
              <Timeline.Item key={i} color={e.action === 'deleted' ? 'gray' : 'blue'} title={<Text size="sm" fw={600}>{t(`manage.estimate.action.${e.action}`)}</Text>}>
                <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{e.what} · {qty(e)} × {money(e.price)}</Text>
                <Text size="xs" c="dimmed">{[e.by, when(e.at)].filter(Boolean).join(' · ')}</Text>
              </Timeline.Item>
            ))}
          </Timeline>
        )}
    </Modal>
  )
}

interface Actions { onEdit(l: EstimateLine): void; onDelete(l: EstimateLine): void }

/**
 * The lines by stage with plan and fact. On a computer it is one table, so the numbers of lines, stages and the
 * total stand in the same columns; on a phone each line is a row of two halves.
 */
function Lines({ p, lines, actions }: { p: Project; lines: EstimateLine[]; actions?: Actions }) {
  const { t } = useTranslation()
  const { money, qty } = useFormat(p)
  const phone = useMediaQuery('(max-width: 48em)')
  const facts = p.spent !== null
  const groups = p.stages.length > 0
    ? p.stages.map((s, i) => ({ id: s.id, title: `${i + 1}. ${s.title}`, spent: s.spent ?? 0, lines: lines.filter((l) => l.stageId === s.id) }))
      .filter((g) => g.lines.length > 0 || g.spent > 0)
    : [{ id: 0, title: '', spent: p.spent ?? 0, lines }]
  if (lines.length === 0) return <Text size="sm" c="dimmed">{t('projects.estimate.none')}</Text>
  const fact = (l: EstimateLine) => <Text span inherit c={l.spent > l.sum ? 'red' : l.spent ? undefined : 'dimmed'}>{l.spent ? money(l.spent) : '—'}</Text>
  const buttons = (l: EstimateLine) => actions && (
    <Group gap={2} wrap="nowrap" justify="flex-end">
      <Tooltip label={t('manage.expenses.edit')}>
        <ActionIcon variant="subtle" color="gray" onClick={() => actions.onEdit(l)} aria-label={`${t('manage.expenses.edit')}: ${l.what}`}><IconPencil size={16} /></ActionIcon>
      </Tooltip>
      <Tooltip label={t('manage.expenses.delete')}>
        <ActionIcon variant="subtle" color="red" onClick={() => actions.onDelete(l)} aria-label={`${t('manage.expenses.delete')}: ${l.what}`}><IconTrash size={16} /></ActionIcon>
      </Tooltip>
    </Group>
  )
  if (phone) {
    const halves = (plan: string | null, spent: React.ReactNode, bold = false) => (
      <SimpleGrid cols={2} spacing="sm">
        <Text size="sm" fw={bold ? 600 : undefined}>{plan !== null && `${t('projects.estimate.plan')} ${plan}`}</Text>
        {facts && <Text size="sm" ta="right" fw={bold ? 600 : undefined}>{t('projects.estimate.fact')} {spent}</Text>}
      </SimpleGrid>
    )
    return (
      <Stack gap="md" data-testid="estimate-lines">
        {groups.map((g) => (
          <div key={g.id}>
            {g.title && <Stack gap={2} pb="xs"><Text fw={600}>{g.title}</Text>{halves(money(sumOf(g.lines)), money(g.spent), true)}</Stack>}
            {g.lines.map((l) => (
              <Stack key={l.id} gap={2} className={classes.item} data-testid={`estimate-line-${l.id}`}>
                <Group justify="space-between" wrap="nowrap" align="center" gap="xs">
                  <Text size="sm" fw={500} style={{ minWidth: 0, overflowWrap: 'anywhere' }}>{l.what}</Text>{buttons(l)}
                </Group>
                <Text size="xs" c="dimmed">{qty(l)} × {money(l.price)}</Text>
                {halves(money(l.sum), fact(l))}
              </Stack>
            ))}
            {facts && g.spent > spentOf(g.lines) && (
              <Group justify="space-between" className={classes.item} wrap="nowrap" data-testid="estimate-outside">
                <Text size="sm" c="dimmed">{t('projects.estimate.outside')}</Text><Text size="sm">{money(g.spent - spentOf(g.lines))}</Text>
              </Group>
            )}
          </div>
        ))}
      </Stack>
    )
  }
  return (
    <Table layout="fixed" verticalSpacing="xs" horizontalSpacing="xs" data-testid="estimate-lines">
      <Table.Thead>
        <Table.Tr>
          <Table.Th>{t('manage.expenses.what')}</Table.Th>
          <Table.Th w="13%" className={classes.money}>{t('projects.estimate.qty')}</Table.Th>
          <Table.Th w="16%" className={classes.money}>{t('projects.estimate.price')}</Table.Th>
          <Table.Th w="16%" className={classes.money}>{t('projects.estimate.plan')}</Table.Th>
          {facts && <Table.Th w="16%" className={classes.money}>{t('projects.estimate.fact')}</Table.Th>}
          {actions && <Table.Th w={76} />}
        </Table.Tr>
      </Table.Thead>
      {groups.map((g) => (
        <Table.Tbody key={g.id}>
          {g.title && (
            <Table.Tr className={classes.stage}>
              <Table.Td colSpan={3} fw={600}>{g.title}</Table.Td>
              <Table.Td className={classes.money} fw={600}>{money(sumOf(g.lines))}</Table.Td>
              {facts && <Table.Td className={classes.money} fw={600}>{money(g.spent)}</Table.Td>}
              {actions && <Table.Td />}
            </Table.Tr>
          )}
          {g.lines.map((l) => (
            <Table.Tr key={l.id} data-testid={`estimate-line-${l.id}`}>
              <Table.Td style={{ overflowWrap: 'anywhere' }}>{l.what}</Table.Td>
              <Table.Td className={classes.money} c="dimmed">{qty(l)}</Table.Td>
              <Table.Td className={classes.money} c="dimmed">{money(l.price)}</Table.Td>
              <Table.Td className={classes.money}>{money(l.sum)}</Table.Td>
              {facts && <Table.Td className={classes.money}>{fact(l)}</Table.Td>}
              {actions && <Table.Td>{buttons(l)}</Table.Td>}
            </Table.Tr>
          ))}
          {facts && g.spent > spentOf(g.lines) && (
            <Table.Tr data-testid="estimate-outside">
              <Table.Td colSpan={4} c="dimmed">{t('projects.estimate.outside')}</Table.Td>
              <Table.Td className={classes.money}>{money(g.spent - spentOf(g.lines))}</Table.Td>
              {actions && <Table.Td />}
            </Table.Tr>
          )}
        </Table.Tbody>
      ))}
    </Table>
  )
}

/** The estimate for those who may change it or see its files: the lines, the contractors' files, history, Excel. */
function EstimateEditor({ p, estimate }: { p: Project; estimate: Estimate }) {
  const { t, i18n } = useTranslation()
  const place = useProjectsPlace()
  const upload = useAddEstimateFiles(p.id)
  const removeFile = useDeleteClosingFile(p.id)
  const [editing, setEditing] = useState<EstimateLine | 'new' | null>(null)
  const [deleting, setDeleting] = useState<EstimateLine | null>(null)
  const [history, setHistory] = useState(false)
  const [tooBig, setTooBig] = useState(false)
  const fileError = useFileError(upload.error)
  const can = p.can.estimate
  const add = (files: File[]) => {
    setTooBig(!filesOk(files))
    if (files.length > 0 && filesOk(files)) upload.mutate(files)
  }
  return (
    <>
      <PlanFact p={p} plan={sumOf(estimate.lines)} />
      <SimpleGrid cols={{ base: 2, sm: can ? 4 : 2 }} spacing="xs">
        {can && <Button variant="light" px="xs" leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} data-testid="add-line">{t('manage.estimate.add')}</Button>}
        {can && (
          <FileButton multiple accept={fileAccept} onChange={add}>
            {(props) => <Button {...props} variant="default" px="xs" leftSection={<IconPaperclip size={16} />} loading={upload.isPending}>{t('manage.estimate.addFile')}</Button>}
          </FileButton>
        )}
        {estimate.full && <Button variant="default" px="xs" leftSection={<IconHistory size={16} />} onClick={() => setHistory(true)}>{t('manage.estimate.history')}</Button>}
        {estimate.full && <Button component="a" href={estimateUrl(place, p.id, i18n.language)} variant="default" px="xs" leftSection={<IconDownload size={16} />}>Excel</Button>}
      </SimpleGrid>
      {(tooBig || fileError || upload.error) && (
        <Alert color="red">{tooBig ? t('manage.files.err.size') : fileError ?? errorText(t, upload.error)}</Alert>
      )}
      <FileList files={estimate.files} onDelete={can ? (f) => removeFile.mutate(f.id) : undefined} deleting={removeFile.isPending ? removeFile.variables : null} />
      <Lines p={p} lines={estimate.lines} actions={can ? { onEdit: setEditing, onDelete: setDeleting } : undefined} />
      {editing && <LineModal p={p} line={editing === 'new' ? undefined : editing} onClose={() => setEditing(null)} />}
      {deleting && <DeleteLineModal p={p} line={deleting} onClose={() => setDeleting(null)} />}
      {history && <HistoryModal p={p} onClose={() => setHistory(false)} />}
    </>
  )
}

/**
 * The estimate in the management view (#460): the Project team (and admins) switch it on and show it to residents;
 * the Money and Project team and admins keep its lines.
 */
export function EstimateBlock({ p }: { p: Project }) {
  const { t } = useTranslation()
  const update = useUpdateProject(p.id)
  const { message, fields } = useApiErrors(update.error)
  const estimate = useEstimate(p.id, p.can.seeEstimate)
  return (
    <Card withBorder data-testid="manage-estimate">
      <Stack gap="sm">
        <Stack gap={2}>
          <Group gap="xs">
            <Title order={2} size="h4">{t('projects.estimate.title')}</Title>
            {p.estimateOn && estimate.data && estimate.data.lines.length > 0 && <Badge variant="light" tt="none">{estimate.data.lines.length}</Badge>}
          </Group>
          <Text size="sm" c="dimmed">{t(p.estimateOn && p.expensesOn ? 'manage.estimate.hintFact' : 'manage.estimate.hint')}</Text>
        </Stack>
        {p.can.edit && (
          <Switch label={t('manage.estimate.switch')} description={t(p.estimateOn ? 'manage.estimate.switchHintOn' : 'manage.estimate.switchHint')}
            checked={p.estimateOn} disabled={update.isPending} onChange={(e) => update.mutate({ estimateOn: e.currentTarget.checked })}
            error={fields.estimateOn} data-testid="estimate-switch" />
        )}
        {p.can.edit && p.estimateOn && (
          <Switch label={t('manage.estimate.show')} description={t('manage.estimate.showHint')} checked={p.showEstimate} disabled={update.isPending}
            onChange={(e) => update.mutate({ showEstimate: e.currentTarget.checked })} data-testid="show-estimate" />
        )}
        {message && <Alert color="red">{message}</Alert>}
        {p.can.seeEstimate && (estimate.isPending ? <Skeleton h={120} /> : estimate.isError ? <Alert color="red">{errorText(t, estimate.error)}</Alert>
          : <EstimateEditor p={p} estimate={estimate.data} />)}
      </Stack>
    </Card>
  )
}

/** The estimate on the project's page, read-only: residents while it is shown to them, the team. */
export function EstimateCard({ p }: { p: Project }) {
  const { t } = useTranslation()
  const estimate = useEstimate(p.id, p.can.seeEstimate)
  if (!p.can.seeEstimate || estimate.data?.lines.length === 0) return null
  return (
    <Card withBorder data-testid="estimate-card">
      <Stack gap="sm">
        <Text fw={600}>{t('projects.estimate.title')}</Text>
        {estimate.isPending ? <Skeleton h={120} /> : estimate.isError ? <Alert color="red">{errorText(t, estimate.error)}</Alert> : (
          <>
            <PlanFact p={p} plan={sumOf(estimate.data.lines)} />
            <Lines p={p} lines={estimate.data.lines} />
          </>
        )}
      </Stack>
    </Card>
  )
}
