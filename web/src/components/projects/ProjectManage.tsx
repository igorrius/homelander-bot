import { ActionIcon, Alert, Badge, Button, Card, Checkbox, FileButton, Group, Image, Modal, MultiSelect, NumberInput, Radio, Select, SimpleGrid, Stack, Switch, Text, Textarea, TextInput, Title } from '@mantine/core'
import { IconClipboardCheck, IconPencil, IconPhoto, IconPlus, IconTrash } from '@tabler/icons-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { acceptPhotos } from '../../lib/files'
import {
  isFinished, maxPayWays, payWayKinds, projectStatuses, useAddStage, useDeleteStage, useProjectOptions, useSetCover,
  useEstimate, useUpdateProject, useUpdateStage, type PayWay, type PayWayKind, type Project, type ProjectInput, type ProjectScope, type ProjectStage,
  type ProjectStatus, type SuggestMode,
} from '../../api/projects'
import { premiseTypes, type PremiseType } from '../../api/types'
import { ConfirmButton } from '../ConfirmButton'
import { DayInput } from '../DayInput'
import { DecimalInput } from '../DecimalInput'
import { FieldRow } from '../FieldRow'
import { ProjectStatusBadge } from '../ProjectParts'
import { useApiErrors } from '../../lib/errors'
import { currencySign, formatMoney, fromMinor, toMinor } from '../../lib/money'
import { ContributionsBlock } from './ContributionsBlock'
import { ExpensesBlock } from './ExpensesBlock'
import { EstimateBlock } from './EstimateBlock'
import { ClosingView, CloseStageModal } from './StageClosing'
import { FinishHint } from './FinishHint'
import { StatusMessageBlock } from './StatusMessageBlock'

/** A management card: a title, a hint, the fields and its own Save. */
function Block({ title, hint, children, testId }: { title: string; hint?: string; children: ReactNode; testId: string }) {
  return (
    <Card withBorder data-testid={testId}>
      <Stack gap="sm">
        <Stack gap={2}>
          <Title order={2} size="h4">{title}</Title>
          {hint && <Text size="sm" c="dimmed">{hint}</Text>}
        </Stack>
        {children}
      </Stack>
    </Card>
  )
}

/** Save with the outcome next to it: the error or "Saved". */
function SaveRow({ busy, saved, error, onSave, disabled }: { busy: boolean; saved: boolean; error: string | null; onSave(): void; disabled?: boolean }) {
  const { t } = useTranslation()
  return (
    <Stack gap="xs">
      {error && <Alert color="red">{error}</Alert>}
      <Group justify="flex-end" gap="sm">
        {saved && !busy && <Text size="sm" c="teal">{t('common.saved')}</Text>}
        <Button onClick={onSave} loading={busy} disabled={disabled}>{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

/** A patch of the project with its own saved/error state. */
function usePatch(p: Project) {
  const update = useUpdateProject(p.id)
  const { message, fields } = useApiErrors(update.error)
  return {
    save: (input: ProjectInput) => update.mutate(input),
    busy: update.isPending, saved: update.isSuccess, error: message, fields,
    reset: () => update.reset(),
  }
}

/** The percentage of a project without stages; with stages, what they say. */
function ProgressField({ p }: { p: Project }) {
  const { t } = useTranslation()
  const patch = usePatch(p)
  const [pct, setPct] = useState<number | ''>(p.progressPercent ?? '')
  if (p.stages.length > 0) {
    return (
      <Text size="sm" c="dimmed" data-testid="progress-from-stages">
        {p.progress?.kind === 'stages' ? t('manage.status.progressStages', { done: p.progress.done, total: p.progress.total }) : t('manage.status.progressNone')}
      </Text>
    )
  }
  return (
    <Stack gap={4}>
      <Group align="flex-end" gap="sm">
        <NumberInput label={t('manage.status.progress')} value={pct} min={0} max={100} clampBehavior="strict"
          allowDecimal={false} w={160} maw="100%" onChange={(v) => setPct(typeof v === 'number' ? v : '')} error={patch.fields.progressPercent}
          data-testid="progress-percent" />
        <Group gap="sm" mb={patch.fields.progressPercent ? 24 : 0}>
          <Button variant="default" onClick={() => patch.save({ progressPercent: pct === '' ? null : pct })} loading={patch.busy}
            disabled={(pct === '' ? null : pct) === p.progressPercent}>
            {t('common.save')}
          </Button>
          {patch.saved && !patch.busy && <Text size="sm" c="teal">{t('common.saved')}</Text>}
        </Group>
      </Group>
      <Text size="xs" c="dimmed">{t('manage.status.progressHint')}</Text>
    </Stack>
  )
}

function StatusBlock({ p }: { p: Project }) {
  const { t } = useTranslation()
  const patch = usePatch(p)
  return (
    <Block title={t('manage.status.title')} hint={t('manage.status.hint')} testId="manage-status">
      <Group align="flex-end" gap="sm">
        <Select label={t('manage.status.label')} data={projectStatuses.map((s) => ({ value: s, label: t(`projects.status.${s}`) }))}
          value={p.status} allowDeselect={false} w={240} maw="100%" disabled={patch.busy}
          onChange={(v) => v && v !== p.status && patch.save({ status: v as ProjectStatus })} />
        <Badge variant="outline" color={p.published ? 'teal' : 'gray'} mb={8}>{t(p.published ? 'manage.status.published' : 'projects.draft')}</Badge>
      </Group>
      <FinishHint p={p} />
      {patch.error && <Alert color="red">{patch.error}</Alert>}
      <ProgressField p={p} />
    </Block>
  )
}

function AboutBlock({ p }: { p: Project }) {
  const { t } = useTranslation()
  const patch = usePatch(p)
  const cover = useSetCover(p.id)
  const coverErr = useApiErrors(cover.error)
  const [title, setTitle] = useState(p.title)
  const [summary, setSummary] = useState(p.summary)
  const [description, setDescription] = useState(p.description)
  const [start, setStart] = useState(p.plannedStart)
  const [end, setEnd] = useState(p.plannedEnd)
  const [actual, setActual] = useState(p.actualEnd)
  const f = patch.fields
  return (
    <Block title={t('manage.about.title')} testId="manage-about">
      <TextInput label={t('manage.about.name')} value={title} onChange={(e) => setTitle(e.currentTarget.value)} required maxLength={120} error={f.title} />
      <Textarea label={t('manage.about.summary')} description={t('manage.about.summaryHint')} value={summary} autosize minRows={2}
        maxLength={300} onChange={(e) => setSummary(e.currentTarget.value)} error={f.summary} />
      <Textarea label={t('manage.about.description')} value={description} autosize minRows={4} maxRows={14} maxLength={5000}
        onChange={(e) => setDescription(e.currentTarget.value)} error={f.description} />
      <SimpleGrid cols={{ base: 1, xs: 3 }} spacing="sm">
        <DayInput label={t('manage.about.plannedStart')} value={start} onChange={setStart} error={f.plannedStart} />
        <DayInput label={t('manage.about.plannedEnd')} value={end} onChange={setEnd} error={f.plannedEnd} />
        <DayInput label={t('manage.about.actualEnd')} value={actual} onChange={setActual} error={f.actualEnd} />
      </SimpleGrid>
      <Stack gap={6}>
        <Text size="sm" fw={500}>{t('manage.about.cover')}</Text>
        {p.coverUrl && <Image src={p.coverUrl} radius="sm" h={140} w="100%" maw={360} fit="cover" alt="" />}
        <Group gap="sm">
          <FileButton accept={acceptPhotos()} onChange={(file) => file && cover.mutate(file)}>
            {(props) => (
              <Button {...props} variant="default" leftSection={<IconPhoto size={16} />} loading={cover.isPending} data-testid="cover-upload">
                {t(p.coverUrl ? 'manage.about.coverReplace' : 'manage.about.coverAdd')}
              </Button>
            )}
          </FileButton>
          {p.coverUrl && (
            <Button variant="subtle" color="red" onClick={() => cover.mutate(null)} disabled={cover.isPending}>{t('manage.about.coverRemove')}</Button>
          )}
        </Group>
        <Text size="xs" c="dimmed">{t('manage.about.coverHint')}</Text>
        {(coverErr.message || coverErr.fields.file) && <Text size="sm" c="red">{coverErr.message ?? coverErr.fields.file}</Text>}
      </Stack>
      <SaveRow busy={patch.busy} saved={patch.saved} error={patch.error} disabled={title.trim() === ''}
        onSave={() => patch.save({ title, summary, description, plannedStart: start, plannedEnd: end, actualEnd: actual })} />
    </Block>
  )
}

function ScopeBlock({ p }: { p: Project }) {
  const { t } = useTranslation()
  const patch = usePatch(p)
  const options = useProjectOptions()
  const [scope, setScope] = useState<ProjectScope>(p.scope)
  const [houses, setHouses] = useState(p.houseIds.map(String))
  const [entrances, setEntrances] = useState(p.entranceIds.map(String))
  const [types, setTypes] = useState<string[]>(p.premiseTypes)
  const f = patch.fields
  return (
    <Block title={t('manage.scope.title')} hint={t(p.collectionOn ? 'manage.scope.hintMoney' : 'manage.scope.hint')} testId="manage-scope">
      <Radio.Group value={scope} onChange={(v) => setScope(v as ProjectScope)}>
        <Stack gap="xs">
          {(['community', 'houses', 'entrances'] as const).map((s) => <Radio key={s} value={s} label={t(`manage.scope.${s}`)} />)}
        </Stack>
      </Radio.Group>
      {scope === 'houses' && (
        <MultiSelect label={t('manage.scope.houses')} data={(options.data?.houses ?? []).map((h) => ({ value: String(h.id), label: h.name }))}
          value={houses} onChange={setHouses} clearable error={f.houseIds} />
      )}
      {scope === 'entrances' && (
        <MultiSelect label={t('manage.scope.entrances')} searchable error={f.entranceIds} value={entrances} onChange={setEntrances} clearable
          data={(options.data?.entrances ?? []).map((e) => ({ value: String(e.id), label: `${e.houseName} · ${e.label}` }))} />
      )}
      <Checkbox.Group label={t('manage.scope.types')} description={t('manage.scope.typesHint')} value={types} onChange={setTypes} error={f.premiseTypes}>
        <Group mt="xs" gap="md">
          {premiseTypes.map((x) => <Checkbox key={x} value={x} label={t(`premise.types.${x}`)} />)}
        </Group>
      </Checkbox.Group>
      {p.counted !== null && <Text size="sm" c="dimmed" data-testid="counted">{t('projects.counted', { count: p.counted })}</Text>}
      <SaveRow busy={patch.busy} saved={patch.saved} error={patch.error}
        onSave={() => patch.save({ scope, houseIds: scope === 'houses' ? houses.map(Number) : [], entranceIds: scope === 'entrances' ? entrances.map(Number) : [],
          premiseTypes: premiseTypes.filter((x) => types.includes(x)) as PremiseType[] })} />
    </Block>
  )
}

/** The target of a collection as its form edits it: typed, or following the estimate (then the estimate's total). */
function useTarget(p: Project, stageId: number | null, target: number | null | undefined, follows: boolean) {
  const [typed, setTyped] = useState<number | ''>(fromMinor(target))
  const [follow, setFollow] = useState(follows)
  const estimate = useEstimate(p.id, p.can.seeEstimate)
  const plan = (estimate.data?.lines ?? []).filter((l) => stageId === null || l.stageId === stageId).reduce((n, l) => n + l.sum, 0)
  return {
    canFollow: p.estimateOn, follow, value: follow ? fromMinor(plan) : typed, setTyped,
    // Switched off, the target starts from the number it had.
    setFollow: (on: boolean) => {
      if (!on && plan > 0) setTyped(fromMinor(plan))
      setFollow(on)
    },
    input: { ...(follow ? {} : { target: typed === '' ? 0 : toMinor(typed) }), ...(p.estimateOn ? { targetFromEstimate: follow } : {}) },
  }
}

/** Target, open / closed and the suggested amount: of the project (no stages) or of a stage. */
function CollectionFields({ target, open, suggest, onOpen, onSuggest, currency, errors }: {
  target: ReturnType<typeof useTarget>; open: boolean; suggest: SuggestMode; currency: string
  onOpen(v: boolean): void; onSuggest(v: SuggestMode): void; errors: Record<string, string>
}) {
  const { t, i18n } = useTranslation()
  return (
    <>
      {target.canFollow && (
        <Switch label={t('manage.money.fromEstimate')} description={t('manage.money.fromEstimateHint')} checked={target.follow}
          onChange={(e) => target.setFollow(e.currentTarget.checked)} error={errors.targetFromEstimate} data-testid="target-from-estimate" />
      )}
      <FieldRow>
        <DecimalInput disabled={target.follow} label={t('manage.money.target', { currency: currencySign(currency, i18n.language) })} value={target.value}
          onChange={target.setTyped} error={errors.target} />
        <Select label={t('manage.money.suggest')} value={suggest} allowDeselect={false} onChange={(v) => onSuggest((v ?? 'none') as SuggestMode)}
          data={(['none', 'equal', 'area'] as const).map((m) => ({ value: m, label: t(`manage.money.suggestMode.${m}`) }))} error={errors.suggest} />
      </FieldRow>
      <Switch label={t('manage.money.open')} description={t('manage.money.openHint')} checked={open}
        onChange={(e) => onOpen(e.currentTarget.checked)} error={errors.collectionOpen} />
    </>
  )
}

function PayWayRow({ way, index, onChange, onRemove, errors }: { way: PayWay; index: number; onChange(w: PayWay): void; onRemove(): void; errors: Record<string, string> }) {
  const { t } = useTranslation()
  const err = (f: string) => errors[`payWays.${index}.${f}`]
  const set = (f: keyof PayWay) => (e: React.ChangeEvent<HTMLInputElement>) => onChange({ ...way, [f]: e.currentTarget.value })
  return (
    <Card withBorder padding="sm" data-testid={`pay-edit-${index}`}>
      <Stack gap="xs">
        <Group justify="space-between" gap="sm" wrap="nowrap">
          <Select aria-label={t('manage.pay.kind')} data={payWayKinds.map((k) => ({ value: k, label: t(`projects.pay.${k}`) }))} value={way.kind}
            allowDeselect={false} w={220} maw="80%" onChange={(v) => onChange({ kind: (v ?? 'other') as PayWayKind })} error={err('kind')} />
          <ActionIcon variant="subtle" color="red" onClick={onRemove} aria-label={t('manage.pay.remove')}><IconTrash size={16} /></ActionIcon>
        </Group>
        {way.kind === 'jar' && (
          <TextInput label={t('manage.pay.url')} placeholder="https://send.monobank.ua/jar/…" value={way.url ?? ''} onChange={set('url')} error={err('url')} />
        )}
        {way.kind === 'account' && (
          <>
            <TextInput label={t('manage.pay.recipient')} value={way.recipient ?? ''} onChange={set('recipient')} maxLength={120} error={err('recipient')} />
            <TextInput label="IBAN" placeholder="UA00 0000 0000 0000 0000 0000 0000 0" value={way.iban ?? ''} onChange={set('iban')} error={err('iban')} />
            <TextInput label={t('manage.pay.purposeLabel')} value={way.purpose ?? ''} onChange={set('purpose')} maxLength={200} error={err('purpose')} />
          </>
        )}
        {(way.kind === 'cash' || way.kind === 'other') && (
          <TextInput label={t(way.kind === 'cash' ? 'manage.pay.toWhom' : 'manage.pay.text')} value={way.text ?? ''} onChange={set('text')}
            maxLength={way.kind === 'cash' ? 200 : 300} error={err('text')} />
        )}
      </Stack>
    </Card>
  )
}

/** The collection's settings while it is on: target, open, suggestion (no stages), ways to pay, open collection. */
function MoneyFields({ p }: { p: Project }) {
  const { t } = useTranslation()
  const patch = usePatch(p)
  const c = p.collection
  const target = useTarget(p, null, c?.target, c?.targetFromEstimate ?? false)
  const [open, setOpen] = useState(c?.open ?? false)
  const [suggest, setSuggest] = useState<SuggestMode>(c?.suggest ?? 'none')
  const [ways, setWays] = useState<PayWay[]>(p.payWays)
  const [contributors, setContributors] = useState(p.showContributors)
  const save = () => {
    const input: ProjectInput = { payWays: ways, showContributors: contributors }
    if (c) input.collection = { ...target.input, collectionOpen: open, suggest }
    patch.save(input)
  }
  const collectionErrors = Object.fromEntries(Object.entries(patch.fields).filter(([k]) => !k.startsWith('payWays')))
  return (
    <>
      <Text size="sm" c="dimmed">{t(c ? 'manage.money.hintNoStages' : 'manage.money.hintStages')}</Text>
      {c && (
        <CollectionFields target={target} open={open} suggest={suggest} currency={p.currency} onOpen={setOpen}
          onSuggest={setSuggest} errors={collectionErrors} />
      )}
      <Switch label={t('manage.residents.contributors')} description={t('manage.residents.contributorsHint')} checked={contributors}
        onChange={(e) => setContributors(e.currentTarget.checked)} />
      <Stack gap="xs">
        <Text size="sm" fw={500}>{t('manage.pay.title')}</Text>
        {ways.length === 0 && <Text size="sm" c="dimmed">{t('manage.pay.none')}</Text>}
        {ways.map((w, i) => (
          <PayWayRow key={i} way={w} index={i} errors={patch.fields} onChange={(nw) => setWays(ways.map((x, j) => (j === i ? nw : x)))}
            onRemove={() => setWays(ways.filter((_, j) => j !== i))} />
        ))}
        {patch.fields.payWays && <Text size="sm" c="red">{patch.fields.payWays}</Text>}
        <Group>
          <Button variant="subtle" size="xs" leftSection={<IconPlus size={14} />} disabled={ways.length >= maxPayWays}
            onClick={() => setWays([...ways, { kind: 'jar', url: '' }])}>
            {t('manage.pay.add')}
          </Button>
        </Group>
      </Stack>
      <SaveRow busy={patch.busy} saved={patch.saved} error={patch.error} onSave={save} />
    </>
  )
}

/** The collection from residents: a part the project may have or not (§4.3), and its settings while on. */
function MoneyBlock({ p }: { p: Project }) {
  const { t } = useTranslation()
  const toggle = usePatch(p)
  return (
    <Block title={t('manage.money.title')} testId="manage-money">
      <Switch label={t('manage.money.switch')} description={t(p.collectionOn ? 'manage.money.switchHintOn' : 'manage.money.switchHint')} checked={p.collectionOn} disabled={toggle.busy}
        onChange={(e) => toggle.save({ collectionOn: e.currentTarget.checked })} error={toggle.fields.collectionOn} data-testid="collection-switch" />
      {toggle.error && !toggle.fields.collectionOn && <Alert color="red">{toggle.error}</Alert>}
      {p.collectionOn && <MoneyFields p={p} />}
    </Block>
  )
}

function StageEditModal({ p, stage, onClose }: { p: Project; stage: ProjectStage | 'new'; onClose(): void }) {
  const { t } = useTranslation()
  const add = useAddStage(p.id)
  const update = useUpdateStage(p.id)
  const isNew = stage === 'new'
  const [title, setTitle] = useState(isNew ? '' : stage.title)
  const target = useTarget(p, isNew ? 0 : stage.id, isNew ? null : stage.target, !isNew && (stage.targetFromEstimate ?? false))
  const [open, setOpen] = useState(isNew ? false : stage.collectionOpen ?? false)
  const [suggest, setSuggest] = useState<SuggestMode>(isNew ? 'none' : stage.suggest ?? 'none')
  const { message, fields } = useApiErrors(add.error ?? update.error)
  const save = () => {
    const input = p.collectionOn ? { title, ...target.input, collectionOpen: open, suggest } : { title }
    const done = { onSuccess: onClose }
    if (isNew) add.mutate(input, done)
    else update.mutate({ stageId: stage.id, input }, done)
  }
  return (
    <Modal opened onClose={onClose} title={t(isNew ? 'manage.stages.add' : 'manage.stages.edit')} centered>
      <Stack gap="sm">
        {isNew && p.stages.length === 0 && p.collectionOn && <Alert color="blue">{t('manage.stages.firstTakesOver')}</Alert>}
        <TextInput label={t('manage.stages.name')} value={title} onChange={(e) => setTitle(e.currentTarget.value)} required maxLength={120}
          error={fields.title} data-autofocus />
        {p.collectionOn && (
          <CollectionFields target={target} open={open} suggest={suggest} currency={p.currency} onOpen={setOpen}
            onSuggest={setSuggest} errors={fields} />
        )}
        {(message || fields.stages || fields.collection) && <Alert color="red">{message ?? fields.stages ?? fields.collection}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
          <Button onClick={save} loading={add.isPending || update.isPending} disabled={title.trim() === ''}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </Modal>
  )
}

function StagesBlock({ p }: { p: Project }) {
  const { t, i18n } = useTranslation()
  const update = useUpdateStage(p.id)
  const del = useDeleteStage(p.id)
  const [editing, setEditing] = useState<ProjectStage | 'new' | null>(null)
  const [closing, setClosing] = useState<ProjectStage | null>(null)
  const { message, fields } = useApiErrors(update.error ?? del.error)
  const edit = p.can.edit
  return (
    <Block title={t('manage.stages.title')} hint={t(!edit ? 'manage.stages.hintWork' : p.collectionOn ? 'manage.stages.hintMoney' : 'manage.stages.hint')}
      testId="manage-stages">
      {p.stages.length === 0 && <Text size="sm" c="dimmed">{t('manage.stages.none')}</Text>}
      {p.stages.map((s, i) => (
        <Card key={s.id} withBorder padding="sm" data-testid={`manage-stage-${s.id}`}>
          <Group justify="space-between" align="center" gap="sm">
            <Stack gap={2} style={{ minWidth: 0, flex: '1 1 200px' }}>
              <Text fw={500}>{i + 1}. {s.title}</Text>
              {p.collectionOn && (
                <Text size="xs" c="dimmed">
                  {[s.target ? t('projects.target', { amount: formatMoney(s.target, p.currency, i18n.language) }) : t('manage.stages.noTarget'),
                    s.collectionOpen ? t('projects.collectionOpen') : ''].filter(Boolean).join(' · ')}
                </Text>
              )}
              {p.expensesOn && (s.spent ?? 0) > 0 && (
                <Text size="xs" c="dimmed">{t('projects.expenses.stageSpent', { amount: formatMoney(s.spent ?? 0, p.currency, i18n.language) })}</Text>
              )}
            </Stack>
            <Group gap="xs" wrap="nowrap">
              {p.can.stageStatus ? (
                <Select aria-label={t('manage.stages.status', { name: s.title })} w={150} value={s.status} allowDeselect={false} disabled={update.isPending}
                  data={projectStatuses.map((x) => ({ value: x, label: t(`projects.status.${x}`) }))}
                  onChange={(v) => {
                    if (!v || v === s.status) return
                    // Done opens the closing dialog: a note and photos, then the status (§7).
                    if (v === 'done') setClosing(s)
                    else update.mutate({ stageId: s.id, input: { status: v as ProjectStatus } })
                  }} />
              ) : <ProjectStatusBadge status={s.status} />}
              {p.can.stageStatus && s.status === 'done' && (
                <ActionIcon variant="subtle" color="gray" onClick={() => setClosing(s)} aria-label={t('manage.closing.record')} title={t('manage.closing.record')}
                  data-testid={`closing-${s.id}`}>
                  <IconClipboardCheck size={16} />
                </ActionIcon>
              )}
              {edit && (
                <>
                  <ActionIcon variant="subtle" color="gray" onClick={() => setEditing(s)} aria-label={t('manage.stages.edit')}><IconPencil size={16} /></ActionIcon>
                  <ConfirmButton variant="subtle" color="red" size="xs" px={6} title={t('manage.stages.delete')} message={t('manage.stages.deleteConfirm', { name: s.title })}
                    onConfirm={() => del.mutate(s.id)} aria-label={t('manage.stages.delete')}>
                    <IconTrash size={16} />
                  </ConfirmButton>
                </>
              )}
            </Group>
          </Group>
          {s.status === 'done' && s.closing && (s.closing.note || s.closing.files.length > 0) && (
            <Stack mt="xs"><ClosingView closing={s.closing} /></Stack>
          )}
        </Card>
      ))}
      {(message || fields.stage || fields.collectionOpen) && <Alert color="red">{message ?? fields.stage ?? fields.collectionOpen}</Alert>}
      {edit && (
        <Group>
          <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setEditing('new')} data-testid="add-stage">{t('manage.stages.add')}</Button>
        </Group>
      )}
      {editing && <StageEditModal p={p} stage={editing} onClose={() => setEditing(null)} />}
      {closing && <CloseStageModal p={p} stage={closing} onClose={() => setClosing(null)} />}
    </Block>
  )
}

function ResidentsBlock({ p }: { p: Project }) {
  const { t } = useTranslation()
  const patch = usePatch(p)
  const options = useProjectOptions()
  const [onSite, setOnSite] = useState(p.showOnSite)
  const [sitePage, setSitePage] = useState(p.sitePage)
  const [polls, setPolls] = useState(p.polls.map((x) => String(x.id)))
  const pollData = (options.data?.polls ?? []).map((x) => ({ value: String(x.id), label: x.question }))
  // A linked poll the options do not list any more stays selectable.
  for (const x of p.polls) if (!pollData.some((d) => d.value === String(x.id))) pollData.push({ value: String(x.id), label: x.question })
  return (
    <Block title={t('manage.residents.title')} testId="manage-residents">
      <Switch label={t('manage.residents.onSite')} description={t('manage.residents.onSiteHint')} checked={onSite}
        onChange={(e) => setOnSite(e.currentTarget.checked)} />
      <TextInput label={t('manage.residents.sitePage')} description={t('manage.residents.sitePageHint')} placeholder="/cameras" value={sitePage}
        onChange={(e) => setSitePage(e.currentTarget.value)} error={patch.fields.sitePage} />
      <MultiSelect label={t('manage.residents.polls')} description={t('manage.residents.pollsHint')} data={pollData} value={polls} onChange={setPolls}
        searchable clearable maxValues={10} error={patch.fields.pollIds} nothingFoundMessage={t('manage.residents.noPolls')} />
      <SaveRow busy={patch.busy} saved={patch.saved} error={patch.error}
        onSave={() => patch.save({ showOnSite: onSite, sitePage, pollIds: polls.map(Number) })} />
    </Block>
  )
}

/**
 * A project's management (§8): the blocks the viewer's rights allow — the team's ticks in the cabinet, everything
 * for an admin in the admin panel. The place (ProjectsPlaceContext) decides which API the blocks write through.
 */
export function ProjectManageBlocks({ p }: { p: Project }) {
  const { t } = useTranslation()
  return (
    <>
      {p.can.edit && <StatusBlock p={p} />}
      {p.can.edit && <StatusMessageBlock p={p} />}
      {p.can.seeMoney && <ContributionsBlock p={p} />}
      {(p.can.edit || p.can.seeEstimate) && <EstimateBlock p={p} />}
      {(p.can.edit || p.can.expenses || (p.expensesOn && p.can.export)) && <ExpensesBlock p={p} />}
      {p.can.edit && <AboutBlock p={p} />}
      {(p.can.edit || p.can.stageStatus) && <StagesBlock p={p} />}
      {p.can.edit && <MoneyBlock p={p} />}
      {p.can.edit && <ScopeBlock p={p} />}
      {p.can.edit && <ResidentsBlock p={p} />}
      {!p.can.edit && !p.can.stageStatus && !p.can.seeMoney && !p.can.expenses && !(isFinished(p.status) && !p.can.admin) && <Alert color="gray">{t('manage.nothingYet')}</Alert>}
    </>
  )
}
