import { ActionIcon, Alert, Badge, Button, Card, Group, Modal, NumberInput, Select, Stack, Switch, Table, Text, Textarea, TextInput, Title } from '@mantine/core'
import { IconAlertTriangle, IconClock, IconPencil, IconPlus, IconTrash, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import {
  useDeleteDeadline, useSaveDeadline, useSaveWorkHours,
  type DeadlineAction, type DeadlineInput, type RequestDeadline, type RequestDeadlineStep, type RequestSetup, type RequestWorkHours,
} from '../../api/requests'
import { LabelSelect } from '../../components/LabelPicker'
import { UrgencyBadge } from '../../components/requests/parts'
import { autoCan, durationText, edgesFrom, edgeText, splitMinutes, units, type Unit } from '../../lib/deadlines'
import { errorText, fieldErrors } from '../../lib/errors'
import { formatDate } from '../../lib/format'
import { useCan } from '../../lib/permissions'

/** A length of time as a number and a unit; days are left out where a working day is meant. */
function Duration({ label, minutes, onChange, days = true, error, testId }: {
  label: string; minutes: number; onChange(min: number): void; days?: boolean; error?: string; testId?: string
}) {
  const { t } = useTranslation()
  const [unit, setUnit] = useState<Unit>(() => splitMinutes(minutes, days).unit)
  const u: Unit = unit === 'd' && !days ? 'h' : unit
  return (
    <Group gap={6} align="flex-end" wrap="nowrap">
      <NumberInput label={label} value={minutes / units[u]} min={0} decimalScale={2} w={110} error={error} data-testid={testId}
        onChange={(n) => onChange(Math.round(Number(n || 0) * units[u]))} />
      <Select aria-label={t('requests.deadlines.unit')} value={u} allowDeselect={false} w={110} mb={error ? 20 : 0}
        data={(['m', 'h', ...(days ? ['d'] : [])] as Unit[]).map((x) => ({ value: x, label: t(`requests.deadlines.units.${x}`) }))}
        onChange={(x) => { if (x) { setUnit(x as Unit); onChange(Math.round((minutes / units[u]) * units[x as Unit])) } }} />
    </Group>
  )
}

const actions: DeadlineAction[] = ['remind', 'dispatchers', 'label', 'urgency', 'edge']

function StepRow({ setup, d, s, i, fields, onChange, onRemove }: {
  setup: RequestSetup; d: DeadlineInput; s: RequestDeadlineStep; i: number; fields: Record<string, string>
  onChange(s: RequestDeadlineStep): void; onRemove(): void
}) {
  const { t, i18n } = useTranslation()
  const canLabels = useCan('labels.manage')
  const [when, setWhen] = useState<'before' | 'at' | 'after'>(s.after < 0 ? 'before' : s.after > 0 ? 'after' : 'at')
  const err = (f: string) => fields[`steps.${i}.${f}`]
  const edges = edgesFrom(setup.processes.find((p) => p.key === d.process), d.state)
  const edge = edges.find((e) => e.id === s.edge)
  const asks = edgeText(edge)
  const sign = when === 'before' ? -1 : 1
  return (
    <Card withBorder p="sm" data-testid={`deadline-step-${i}`}>
      <Stack gap="xs">
        <Group gap="xs" align="flex-end">
          <Select label={t('requests.deadlines.when')} value={when} allowDeselect={false} w={190}
            data={(['before', 'at', 'after'] as const).map((x) => ({ value: x, label: t(`requests.deadlines.whens.${x}`) }))}
            onChange={(x) => {
              if (!x) return
              setWhen(x as typeof when)
              onChange({ ...s, after: x === 'at' ? 0 : (x === 'before' ? -1 : 1) * (Math.abs(s.after) || 60) })
            }} />
          {when !== 'at' && <Duration label={t('requests.deadlines.by')} minutes={Math.abs(s.after)} days={!d.workHours} error={err('after')}
            onChange={(m) => onChange({ ...s, after: sign * m })} />}
          <ActionIcon variant="subtle" color="red" ml="auto" mb={4} onClick={onRemove} aria-label={t('requests.deadlines.removeStep')}><IconTrash size={16} /></ActionIcon>
        </Group>
        <Select label={t('requests.deadlines.do')} value={s.do} allowDeselect={false} error={err('do')} data-testid={`deadline-do-${i}`}
          description={t(`requests.deadlines.actionsHint.${s.do}`)}
          data={actions.filter((a) => (a !== 'edge' || d.state) && (a !== 'label' || canLabels || s.do === 'label')).map((a) => ({ value: a, label: t(`requests.deadlines.actions.${a}`) }))}
          onChange={(a) => a && onChange({ after: s.after, do: a as DeadlineAction })} />
        {s.do === 'label' && canLabels && <LabelSelect label={t('requests.deadlines.label')} value={s.labelId ?? null} error={err('labelId')} clearable={false}
          onChange={(id) => onChange({ ...s, labelId: id ?? undefined })} />}
        {s.do === 'urgency' && <Select label={t('requests.board.urgency')} value={s.urgencyId ? String(s.urgencyId) : null} error={err('urgencyId')} allowDeselect={false}
          data={setup.urgencies.filter((u) => !u.archived || u.id === s.urgencyId).map((u) => ({ value: String(u.id), label: u.name }))}
          onChange={(id) => id && onChange({ ...s, urgencyId: Number(id) })} />}
        {s.do === 'edge' && (
          <>
            <Select label={t('requests.deadlines.edge')} value={s.edge ?? null} error={err('edge')} allowDeselect={false} data-testid={`deadline-edge-${i}`}
              description={edges.some((e) => !autoCan(e)) ? t('requests.deadlines.edgeHint') : undefined}
              data={edges.map((e) => ({ value: e.id, label: pickText(e.label, i18n.language) || e.id, disabled: !autoCan(e) }))}
              onChange={(e) => e && onChange({ ...s, edge: e, text: s.text })} />
            {edge && <Textarea label={asks ? pickText(asks.label, i18n.language) || t('requests.deadlines.text') : t('requests.deadlines.text')} autosize minRows={2}
              description={!asks || asks.public ? t('requests.deadlines.textPublic') : t('requests.field.team')} required={!!asks?.required}
              value={s.text ?? ''} error={err('text')} data-testid={`deadline-text-${i}`} onChange={(e) => onChange({ ...s, text: e.currentTarget.value })} />}
          </>
        )}
      </Stack>
    </Card>
  )
}

function DeadlineForm({ setup, initial, onDone }: { setup: RequestSetup; initial: RequestDeadline | null; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const save = useSaveDeadline()
  const del = useDeleteDeadline()
  const [asking, setAsking] = useState(false)
  const [v, setV] = useState<DeadlineInput>(initial ?? {
    categoryId: null, urgencyId: null, process: '', state: '', limit: 24 * 60, workHours: false, enabled: true, steps: [{ after: 0, do: 'dispatchers' }],
  })
  // Rows keep their own unit and "before/after" choice, so each needs an identity that outlives its place.
  const [keys, setKeys] = useState<number[]>(() => (initial ? initial.steps.map((_, i) => i) : [0]))
  const fields = fieldErrors(t, save.error)
  const set = (p: Partial<DeadlineInput>) => setV((x) => ({ ...x, ...p }))
  const target = v.state ? `${v.process}/${v.state}` : ''
  const groups = setup.processes.filter((p) => p.published).map((p) => ({
    group: pickText(p.name, lang) || p.key,
    items: p.published!.nodes.filter((n) => n.kind !== 'final').map((n) => ({ value: `${p.key}/${n.id}`, label: pickText(n.name, lang) || n.id })),
  }))
  const pick = (x: string | null) => {
    const [process, state] = x ? [x.slice(0, x.indexOf('/')), x.slice(x.indexOf('/') + 1)] : ['', '']
    // A move belongs to the step it leaves.
    setV((o) => ({ ...o, process, state, steps: o.steps.map((s) => (s.do === 'edge' ? (state ? { after: s.after, do: 'edge' } : { after: s.after, do: 'dispatchers' }) : s)) }))
  }
  const known = !target || groups.some((g) => g.items.some((i) => i.value === target))
  return (
    <Stack>
      <Select label={t('requests.deadlines.target')} description={t('requests.deadlines.targetHint')} value={target || 'whole'} allowDeselect={false} searchable
        error={fields.state ?? fields.process ?? (known ? undefined : t('requests.deadlines.stepGone'))} data-testid="deadline-target"
        data={[{ value: 'whole', label: t('requests.deadlines.whole') }, ...groups]} onChange={(x) => pick(x === 'whole' ? null : x)} />
      <Group grow align="flex-start">
        <Select label={t('requests.board.category')} placeholder={t('requests.deadlines.any')} clearable value={v.categoryId ? String(v.categoryId) : null} error={fields.categoryId}
          data={setup.categories.filter((c) => !c.archived || c.id === v.categoryId).map((c) => ({ value: String(c.id), label: c.name }))}
          onChange={(x) => set({ categoryId: x ? Number(x) : null })} />
        <Select label={t('requests.board.urgency')} placeholder={t('requests.deadlines.any')} clearable value={v.urgencyId ? String(v.urgencyId) : null} error={fields.urgencyId}
          data={setup.urgencies.filter((u) => !u.archived || u.id === v.urgencyId).map((u) => ({ value: String(u.id), label: u.name }))}
          onChange={(x) => set({ urgencyId: x ? Number(x) : null })} />
      </Group>
      <Duration label={t('requests.deadlines.limit')} minutes={v.limit} onChange={(limit) => set({ limit })} days={!v.workHours} error={fields.limit} testId="deadline-limit" />
      <Switch label={t('requests.deadlines.workHours')} description={t('requests.deadlines.workHoursHint')} checked={v.workHours}
        onChange={(e) => set({ workHours: e.currentTarget.checked })} data-testid="deadline-work-hours" />
      <Stack gap="xs">
        <Text size="sm" fw={500}>{t('requests.deadlines.steps')}</Text>
        {v.steps.length === 0 && <Text size="sm" c="dimmed">{t('requests.deadlines.noSteps')}</Text>}
        {v.steps.map((s, i) => (
          <StepRow key={keys[i]} setup={setup} d={v} s={s} i={i} fields={fields}
            onChange={(n) => setV((x) => ({ ...x, steps: x.steps.map((o, j) => (j === i ? n : o)) }))}
            onRemove={() => { setV((x) => ({ ...x, steps: x.steps.filter((_, j) => j !== i) })); setKeys((k) => k.filter((_, j) => j !== i)) }} />
        ))}
        {v.steps.length < 10 && <Button variant="light" size="xs" leftSection={<IconPlus size={14} />} style={{ alignSelf: 'flex-start' }} data-testid="deadline-add-step"
          onClick={() => { setV((x) => ({ ...x, steps: [...x.steps, { after: 0, do: 'remind' }] })); setKeys((k) => [...k, Math.max(-1, ...k) + 1]) }}>{t('requests.deadlines.addStep')}</Button>}
      </Stack>
      {initial && <Switch label={t('requests.deadlines.enabled')} checked={v.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />}
      <Text size="xs" c="dimmed">{t('requests.deadlines.applies')}</Text>
      {save.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, save.error)}</Alert>}
      {del.error && <Alert color="red">{errorText(t, del.error)}</Alert>}
      <Group justify="space-between">
        {initial ? (asking
          ? <Button color="red" loading={del.isPending} onClick={() => del.mutate(initial.id, { onSuccess: onDone })}>{t('requests.deadlines.confirmDelete')}</Button>
          : <Button variant="subtle" color="red" onClick={() => setAsking(true)}>{t('common.delete')}</Button>) : <span />}
        <Group>
          <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
          <Button loading={save.isPending} onClick={() => save.mutate(v, { onSuccess: onDone })} data-testid="deadline-save">{t('common.save')}</Button>
        </Group>
      </Group>
    </Stack>
  )
}

function WorkHoursForm({ initial, onDone }: { initial: RequestWorkHours; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const save = useSaveWorkHours()
  const [v, setV] = useState(initial)
  const [date, setDate] = useState('')
  const fields = fieldErrors(t, save.error)
  const day = (i: number, d: RequestWorkHours['days'][number]) => setV((x) => ({ ...x, days: x.days.map((o, j) => (j === i ? d : o)) }))
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('requests.hours.hint')}</Text>
      <Stack gap="xs">
        {v.days.map((d, i) => (
          <Group key={i} gap="sm" mih={36}>
            <Switch checked={!!d} label={t(`requests.hours.days.${i}`)} w={145} onChange={(e) => day(i, e.currentTarget.checked ? { from: '09:00', to: '18:00' } : null)} />
            {d ? (
              <Group gap={6} wrap="nowrap">
                <TextInput type="time" w={122} aria-label={t('requests.hours.from')} value={d.from} onChange={(e) => day(i, { ...d, from: e.currentTarget.value })} error={!!fields[`days.${i}`]} />
                <Text>–</Text>
                {/* A time input can't hold 24:00, the end of the day: it shows and is saved as 00:00 there. */}
                <TextInput type="time" w={122} aria-label={t('requests.hours.to')} value={d.to === '24:00' ? '00:00' : d.to}
                  onChange={(e) => day(i, { ...d, to: e.currentTarget.value === '00:00' ? '24:00' : e.currentTarget.value })} error={!!fields[`days.${i}`]} />
              </Group>
            ) : <Text size="sm" c="dimmed">{t('requests.hours.off')}</Text>}
          </Group>
        ))}
      </Stack>
      <Stack gap={6}>
        <Text size="sm" fw={500}>{t('requests.hours.daysOff')}</Text>
        <Group gap="xs">
          {v.daysOff.map((d) => (
            <Badge key={d} variant="default" size="lg" tt="none" rightSection={
              <ActionIcon size="xs" variant="transparent" color="gray" aria-label={t('requests.hours.removeDay', { day: formatDate(d, i18n.language) })}
                onClick={() => setV((x) => ({ ...x, daysOff: x.daysOff.filter((o) => o !== d) }))}><IconX size={12} /></ActionIcon>}>{formatDate(d, i18n.language)}</Badge>
          ))}
        </Group>
        <Group gap="xs" align="flex-end">
          <TextInput type="date" aria-label={t('requests.hours.daysOff')} value={date} onChange={(e) => setDate(e.currentTarget.value)} />
          <Button variant="light" disabled={!date || v.daysOff.includes(date)} onClick={() => { setV((x) => ({ ...x, daysOff: [...x.daysOff, date].sort() })); setDate('') }}>{t('requests.hours.addDay')}</Button>
        </Group>
      </Stack>
      {save.error && <Alert color="red">{Object.values(fields)[0] ?? errorText(t, save.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button loading={save.isPending} onClick={() => save.mutate(v, { onSuccess: onDone })} data-testid="hours-save">{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

/** Deadline rules and the working hours some of them count. */
export function RequestDeadlines({ setup: s }: { setup: RequestSetup }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const [edit, setEdit] = useState<RequestDeadline | 'new' | null>(null)
  const [hours, setHours] = useState(false)
  const target = (d: RequestDeadline) => {
    if (!d.state) return { text: t('requests.deadlines.whole'), gone: false }
    const p = s.processes.find((x) => x.key === d.process)
    const n = p?.published?.nodes.find((x) => x.id === d.state && x.kind !== 'final')
    return { text: `${pickText(n?.name, lang) || d.state} · ${pickText(p?.name, lang) || d.process}`, gone: !n }
  }
  const stepText = (d: RequestDeadline, x: RequestDeadlineStep) => {
    const time = durationText(t, x.after, !d.workHours)
    const when = x.after === 0 ? t('requests.deadlines.whens.at') : t(x.after < 0 ? 'requests.deadlines.beforeBy' : 'requests.deadlines.afterBy', { time })
    const e = x.do === 'edge' ? edgesFrom(s.processes.find((p) => p.key === d.process), d.state).find((y) => y.id === x.edge) : undefined
    const what = x.do === 'edge' ? t('requests.deadlines.take', { edge: pickText(e?.label, lang) || x.edge })
      : x.do === 'urgency' ? t('requests.deadlines.setUrgency', { name: s.urgencies.find((u) => u.id === x.urgencyId)?.name ?? '' })
        : t(`requests.deadlines.actions.${x.do}`)
    return `${when}: ${what}`
  }
  return (
    <Stack>
      <Group justify="space-between">
        <Stack gap={2}>
          <Group gap="xs">
            <Title order={3} size="h4">{t('requests.deadlines.title')}</Title>
            {s.deadlines.length > 0 && <Badge variant="default">{s.deadlines.length}</Badge>}
          </Group>
          <Text size="sm" c="dimmed">{t('requests.deadlines.hint')}</Text>
        </Stack>
        <Group gap="xs">
          <Button variant="default" leftSection={<IconClock size={16} />} onClick={() => setHours(true)} data-testid="work-hours">{t('requests.hours.title')}</Button>
          <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setEdit('new')} data-testid="new-deadline">{t('requests.deadlines.new')}</Button>
        </Group>
      </Group>
      {s.deadlines.length === 0 ? <Text c="dimmed" size="sm">{t('requests.deadlines.none')}</Text> : (
        <Card withBorder p={0}>
          <Table.ScrollContainer minWidth={640}>
            <Table>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('requests.deadlines.target')}</Table.Th>
                  <Table.Th>{t('requests.deadlines.for')}</Table.Th>
                  <Table.Th>{t('requests.deadlines.limit')}</Table.Th>
                  <Table.Th>{t('requests.deadlines.steps')}</Table.Th>
                  <Table.Th />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {s.deadlines.map((d) => {
                  const to = target(d)
                  return (
                    <Table.Tr key={d.id} opacity={d.enabled ? 1 : 0.55} data-testid={`setup-deadline-${d.id}`}>
                      <Table.Td>
                        <Text size="sm" fw={500}>{to.text}</Text>
                        {to.gone && <Text size="xs" c="orange"><IconAlertTriangle size={12} /> {t('requests.deadlines.stepGone')}</Text>}
                        {!d.enabled && <Badge size="xs" variant="default">{t('requests.deadlines.offBadge')}</Badge>}
                      </Table.Td>
                      <Table.Td>
                        <Group gap={6}>
                          {d.categoryId && <Text size="sm">{s.categories.find((c) => c.id === d.categoryId)?.name}</Text>}
                          {d.urgencyId && <UrgencyBadge u={s.urgencies.find((u) => u.id === d.urgencyId)} />}
                          {!d.categoryId && !d.urgencyId && <Text size="sm" c="dimmed">{t('requests.deadlines.all')}</Text>}
                        </Group>
                      </Table.Td>
                      <Table.Td>
                        <Text size="sm" style={{ whiteSpace: 'nowrap' }}>{durationText(t, d.limit, !d.workHours)}</Text>
                        {d.workHours && <Text size="xs" c="dimmed">{t('requests.deadlines.workHoursShort')}</Text>}
                      </Table.Td>
                      <Table.Td>{d.steps.length ? d.steps.map((x, i) => <Text key={i} size="sm">{stepText(d, x)}</Text>) : <Text size="sm" c="dimmed">{t('requests.deadlines.noSteps')}</Text>}</Table.Td>
                      <Table.Td><Group justify="flex-end"><Button size="xs" variant="subtle" leftSection={<IconPencil size={14} />} onClick={() => setEdit(d)}>{t('common.edit')}</Button></Group></Table.Td>
                    </Table.Tr>
                  )
                })}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      )}
      <Modal opened={edit !== null} onClose={() => setEdit(null)} title={edit === 'new' ? t('requests.deadlines.new') : t('requests.deadlines.edit')} size="lg">
        {edit !== null && <DeadlineForm setup={s} initial={edit === 'new' ? null : edit} onDone={() => setEdit(null)} />}
      </Modal>
      <Modal opened={hours} onClose={() => setHours(false)} title={t('requests.hours.title')}>
        {hours && <WorkHoursForm initial={s.workHours} onDone={() => setHours(false)} />}
      </Modal>
    </Stack>
  )
}
