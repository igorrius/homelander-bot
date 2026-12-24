import { ActionIcon, Alert, Autocomplete, Badge, Button, Card, Code, Group, JsonInput, List, Modal, Select, Stack, Switch, TagsInput, Text, Textarea, TextInput, Title } from '@mantine/core'
import { IconAlertTriangle, IconPencil, IconPlus, IconTrash } from '@tabler/icons-react'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../api/installedModules'
import {
  useDeleteRule, useRequestCatalog, useSaveRule, useTryRule,
  type ConditionOp, type PublishedTopic, type RequestCatalog, type RequestRule, type RequestSetup, type RuleCondition, type RuleInput, type RuleTrial,
} from '../../api/requests'
import { Duration } from '../../components/requests/Duration'
import { UrgencyBadge } from '../../components/requests/parts'
import { autoCan, durationText } from '../../lib/deadlines'
import { errorText, fieldErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { placeText } from '../../lib/requests'

const ops: ConditionOp[] = ['eq', 'ne', 'in', 'not_in', 'gt', 'lt', 'set', 'unset']

function condText(t: TFunction, c: RuleCondition): string {
  return [c.field, t(`requests.process.ops.${c.op}`), c.op === 'in' || c.op === 'not_in' ? (c.values ?? []).join(', ') : c.value].filter(Boolean).join(' ')
}

/** What a rule does, in words: when, what it opens, what happens on recovery. */
export function RuleSummary({ r, catalog }: { r: RequestRule; catalog?: Pick<RequestCatalog, 'categories' | 'urgencies'> }) {
  const { t } = useTranslation()
  const and = (cs: RuleCondition[] | undefined) => (cs ?? []).map((c) => condText(t, c)).join(t('requests.rules.and'))
  const cat = catalog?.categories.find((c) => c.id === r.categoryId)
  return (
    <List size="sm" spacing={2} data-testid="rule-summary">
      <List.Item>
        {t('requests.rules.onEvent')} <Code>{r.topic}</Code>{r.only.length > 0 && <>, {t('requests.rules.ifOnly')} {and(r.only)}</>}
      </List.Item>
      <List.Item>
        {r.when.length > 0 ? `${t('requests.rules.ifWhen')} ${and(r.when)}` : t('requests.rules.always')}
        {r.hold > 0 && ` ${t('requests.rules.forTime', { time: durationText(t, r.hold) })}`}
      </List.Item>
      <List.Item>
        {t('requests.rules.opens', { title: r.title, category: cat?.name ?? `#${r.categoryId}` })}
        {!!r.urgencyId && catalog && <> <UrgencyBadge u={catalog.urgencies.find((u) => u.id === r.urgencyId)} /></>}
      </List.Item>
      {(r.until ?? []).length > 0 && (
        <List.Item>
          {t('requests.rules.recovers', { when: and(r.until), text: r.untilText })}{r.untilEdge && ` ${t('requests.rules.andMoves')}`}
        </List.Item>
      )}
    </List>
  )
}

function Conditions({ name, label, hint, value, topic, fields, onChange }: {
  name: string; label: string; hint: string; value: RuleCondition[]; topic?: PublishedTopic; fields: Record<string, string>; onChange(v: RuleCondition[]): void
}) {
  const { t } = useTranslation()
  const set = (i: number, c: RuleCondition) => onChange(value.map((o, j) => (j === i ? c : o)))
  return (
    <Stack gap={6}>
      <Stack gap={0}>
        <Text size="sm" fw={500}>{label}</Text>
        <Text size="xs" c="dimmed">{hint}</Text>
      </Stack>
      {value.map((c, i) => {
        const many = c.op === 'in' || c.op === 'not_in'
        const err = (f: string) => fields[`${name}.${i}.${f}`]
        return (
          <Group key={i} gap="xs" align="flex-start" wrap="nowrap" data-testid={`rule-${name}-${i}`}>
            <Autocomplete style={{ flex: 1 }} aria-label={t('requests.rules.field')} placeholder={t('requests.rules.field')} value={c.field} error={err('field')}
              data={Object.keys(topic?.fields ?? {})} onChange={(field) => set(i, { ...c, field })} />
            <Select w={125} aria-label={t('requests.process.condOp')} value={c.op} allowDeselect={false} data={ops.map((o) => ({ value: o, label: t(`requests.process.ops.${o}`) }))}
              onChange={(op) => op && set(i, { field: c.field, op: op as ConditionOp, value: c.value, values: c.values })} />
            {c.op !== 'set' && c.op !== 'unset' && (many ? (
              <TagsInput style={{ flex: 1 }} aria-label={t('requests.process.condValue')} value={c.values ?? []} error={err('value')}
                onChange={(values) => set(i, { field: c.field, op: c.op, values })} />
            ) : (
              <TextInput style={{ flex: 1 }} aria-label={t('requests.process.condValue')} placeholder={t('requests.process.condValue')} value={c.value ?? ''} error={err('value')}
                onChange={(e) => set(i, { field: c.field, op: c.op, value: e.currentTarget.value })} />
            ))}
            <ActionIcon variant="subtle" color="red" mt={4} aria-label={t('requests.process.removeCondition')} onClick={() => onChange(value.filter((_, j) => j !== i))}><IconTrash size={16} /></ActionIcon>
          </Group>
        )
      })}
      {value.length < 10 && <Button variant="light" size="xs" leftSection={<IconPlus size={14} />} style={{ alignSelf: 'flex-start' }} data-testid={`rule-add-${name}`}
        onClick={() => onChange([...value, { field: '', op: 'eq', value: '' }])}>{t('requests.process.addCondition')}</Button>}
    </Stack>
  )
}

/** Where the request is: the community, one house or entrance, or the place the event names. */
function PlaceField({ v, topic, catalog, fields, onChange }: {
  v: RuleInput; topic?: PublishedTopic; catalog?: RequestCatalog; fields: Record<string, string>; onChange(p: RuleInput['place']): void
}) {
  const { t } = useTranslation()
  const p = v.place
  // Whether the event names the place is kept apart from the field's text, which is empty while it is typed.
  const [event, setEvent] = useState(!!p.from)
  const value = p.scope === 'community' ? 'community' : event ? `from:${p.scope}` : `${p.scope}:${p.id ?? 0}`
  const places = (catalog?.places ?? []).filter((x) => x.scope === 'house' || x.scope === 'entrance')
  const fixed = places.map((x) => ({ value: `${x.scope}:${x.entranceId ?? x.houseId}`, label: placeText(t, x) }))
  const known = value === 'community' || event || fixed.some((f) => f.value === value)
  return (
    <Group grow align="flex-start">
      <Select label={t('requests.rules.place')} value={value} allowDeselect={false} searchable error={fields.placeId ?? fields.placeScope} data-testid="rule-place"
        data={[
          { value: 'community', label: t('requests.scope.community') },
          { group: t('requests.rules.placeEvent'), items: (['house', 'entrance', 'premise'] as const).map((s) => ({ value: `from:${s}`, label: t(`requests.rules.from.${s}`) })) },
          { group: t('requests.rules.placeFixed'), items: known ? fixed : [...fixed, { value, label: `#${p.id}` }] },
        ]}
        onChange={(x) => {
          if (!x) return
          const [a, b] = x.split(':')
          setEvent(a === 'from')
          onChange(a === 'community' ? { scope: 'community', text: p.text } : a === 'from'
            ? { scope: b as RuleInput['place']['scope'], from: p.from ?? '', text: p.text } : { scope: a as RuleInput['place']['scope'], id: Number(b), text: p.text })
        }} />
      {event && p.scope !== 'community' && <Autocomplete label={t('requests.rules.placeField')} description={undefined} value={p.from ?? ''} error={fields.placeFrom ?? fields.placeId}
        data={Object.keys(topic?.fields ?? {})} onChange={(from) => onChange({ ...p, from })} data-testid="rule-place-field" />}
    </Group>
  )
}

function example(topic?: PublishedTopic): string {
  return JSON.stringify(Object.fromEntries(Object.entries(topic?.fields ?? { state: 'string' }).map(([k, type]) =>
    [k, /^(number|int)/.test(type) ? 1 : /^bool/.test(type) ? true : ''])), null, 2)
}

function Trial({ out }: { out: RuleTrial }) {
  const { t } = useTranslation()
  if (!out.only) return <Alert color="gray" variant="light">{t('requests.rules.trial.passed')}</Alert>
  if (out.until) return <Alert color="green" variant="light">{t('requests.rules.trial.until', { text: out.untilText })}</Alert>
  if (!out.when) return <Alert color="gray" variant="light">{t('requests.rules.trial.nothing')}</Alert>
  return (
    <Alert color="blue" variant="light" data-testid="rule-trial">
      <Text size="sm">{t('requests.rules.trial.opens', { title: out.title })}</Text>
      {out.text && <Text size="sm">{out.text}</Text>}
      <Text size="xs" c="dimmed">{t('requests.rules.trial.key', { key: out.key })}</Text>
      {!out.placeFound && <Text size="xs" c="orange">{t('requests.rules.trial.noPlace')}</Text>}
    </Alert>
  )
}

const blank: RuleInput = {
  name: '', enabled: true, topic: '', only: [], when: [{ field: '', op: 'eq', value: '' }], hold: 0, key: '', categoryId: 0, title: '', text: '',
  place: { scope: 'community' }, until: [], untilText: '', untilEdge: '',
}

function RuleForm({ setup, initial, onDone }: { setup: RequestSetup; initial: RequestRule | null; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const catalog = useRequestCatalog()
  const save = useSaveRule()
  const del = useDeleteRule()
  const trial = useTryRule()
  const [asking, setAsking] = useState(false)
  const [v, setV] = useState<RuleInput>(initial ?? blank)
  const [payload, setPayload] = useState<string | null>(null)
  const fields = { ...fieldErrors(t, trial.error), ...fieldErrors(t, save.error) }
  const set = (p: Partial<RuleInput>) => setV((x) => ({ ...x, ...p }))
  const topic = setup.topics.find((x) => x.topic === v.topic)
  const process = setup.processes.find((p) => p.key === setup.categories.find((c) => c.id === v.categoryId)?.process)
  const edges = (process?.published?.edges ?? []).filter((e) => (e.who ?? []).includes('module') && !e.approvals && autoCan(e))
  const names = Object.keys(topic?.fields ?? {}).map((f) => `{{${f}}}`).join(', ')
  const until = v.until ?? []
  let example_: unknown = null
  try { example_ = JSON.parse(payload ?? '') } catch { /* not finished typing */ }
  return (
    <Stack>
      <TextInput label={t('requests.setup.name')} required value={v.name} error={fields.name} onChange={(e) => set({ name: e.currentTarget.value })} data-testid="rule-name" />
      <Autocomplete label={t('requests.rules.topic')} description={topic ? t('requests.rules.topicOf', { module: pickText(topic.name, lang) || topic.module }) : t('requests.rules.topicHint')}
        required value={v.topic} error={fields.topic} data={[...new Set(setup.topics.map((x) => x.topic))]} onChange={(x) => set({ topic: x })} data-testid="rule-topic" />
      <Conditions name="only" label={t('requests.rules.only')} hint={t('requests.rules.onlyHint')} value={v.only} topic={topic} fields={fields} onChange={(only) => set({ only })} />
      <Conditions name="when" label={t('requests.rules.when')} hint={t('requests.rules.whenHint')} value={v.when} topic={topic} fields={fields} onChange={(when) => set({ when })} />
      <Duration label={t('requests.rules.hold')} minutes={v.hold} onChange={(hold) => set({ hold })} error={fields.hold} testId="rule-hold" />
      <TextInput label={t('requests.rules.key')} description={t('requests.rules.keyHint')} placeholder="lift:{{id}}" value={v.key} error={fields.key} onChange={(e) => set({ key: e.currentTarget.value })} data-testid="rule-key" />
      <Group grow align="flex-start">
        <Select label={t('requests.board.category')} required allowDeselect={false} value={v.categoryId ? String(v.categoryId) : null} error={fields.categoryId} data-testid="rule-category"
          data={setup.categories.filter((c) => !c.archived || c.id === v.categoryId).map((c) => ({ value: String(c.id), label: c.name }))}
          onChange={(x) => x && set({ categoryId: Number(x), untilEdge: '' })} />
        <Select label={t('requests.board.urgency')} placeholder={t('requests.rules.urgencyDefault')} clearable value={v.urgencyId ? String(v.urgencyId) : null} error={fields.urgencyId}
          data={setup.urgencies.filter((u) => !u.archived || u.id === v.urgencyId).map((u) => ({ value: String(u.id), label: u.name }))}
          onChange={(x) => set({ urgencyId: x ? Number(x) : undefined })} />
      </Group>
      <TextInput label={t('requests.rules.title_')} description={names ? t('requests.rules.fieldsAre', { names }) : t('requests.rules.fieldsHint')} required value={v.title} error={fields.title}
        onChange={(e) => set({ title: e.currentTarget.value })} data-testid="rule-title" />
      <Textarea label={t('requests.rules.text')} autosize minRows={2} value={v.text ?? ''} error={fields.text} onChange={(e) => set({ text: e.currentTarget.value })} />
      <PlaceField v={v} topic={topic} catalog={catalog.data} fields={fields} onChange={(place) => set({ place })} />
      <Conditions name="until" label={t('requests.rules.until')} hint={t('requests.rules.untilHint')} value={until} topic={topic} fields={fields} onChange={(x) => set({ until: x })} />
      {until.length > 0 && (
        <>
          <Textarea label={t('requests.rules.untilText')} required autosize minRows={2} value={v.untilText ?? ''} error={fields.untilText} onChange={(e) => set({ untilText: e.currentTarget.value })} data-testid="rule-until-text" />
          <Select label={t('requests.rules.untilEdge')} description={edges.length === 0 ? t('requests.rules.noEdges') : undefined} placeholder={t('requests.rules.untilPeople')} clearable disabled={edges.length === 0 && !v.untilEdge}
            value={v.untilEdge || null} error={fields.untilEdge} data={[...edges.map((e) => ({ value: e.id, label: pickText(e.label, lang) || e.id })),
              ...(v.untilEdge && !edges.some((e) => e.id === v.untilEdge) ? [{ value: v.untilEdge, label: v.untilEdge }] : [])]}
            onChange={(x) => set({ untilEdge: x ?? '' })} />
        </>
      )}
      {payload === null ? (
        <Button variant="light" size="xs" style={{ alignSelf: 'flex-start' }} onClick={() => setPayload(example(topic))} data-testid="rule-try-open">{t('requests.rules.try')}</Button>
      ) : (
        <Stack gap="xs">
          <JsonInput label={t('requests.rules.payload')} description={t('requests.rules.payloadHint')} autosize minRows={3} value={payload} onChange={setPayload}
            validationError={t('validation.invalid')} data-testid="rule-payload" />
          <Button variant="light" size="xs" style={{ alignSelf: 'flex-start' }} loading={trial.isPending} disabled={!example_ || typeof example_ !== 'object'}
            onClick={() => { save.reset(); trial.mutate({ rule: v, payload: example_ }) }} data-testid="rule-try">{t('requests.rules.check')}</Button>
          {trial.data && !trial.isPending && <Trial out={trial.data} />}
        </Stack>
      )}
      <Switch label={t('requests.rules.enabled')} checked={v.enabled} onChange={(e) => set({ enabled: e.currentTarget.checked })} />
      {[save.error, trial.error].map((e, i) => (e && (Object.keys(fieldErrors(t, e)).length > 0
        ? <Alert key={i} color="red">{t('requests.rules.fix')}</Alert> : <Alert key={i} color="red">{errorText(t, e)}</Alert>)))}
      {del.error && <Alert color="red">{errorText(t, del.error)}</Alert>}
      <Group justify="space-between">
        {initial ? (asking
          ? <Button color="red" loading={del.isPending} onClick={() => del.mutate(initial.id, { onSuccess: onDone })}>{t('requests.deadlines.confirmDelete')}</Button>
          : <Button variant="subtle" color="red" onClick={() => setAsking(true)}>{t('common.delete')}</Button>) : <span />}
        <Group>
          <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
          <Button loading={save.isPending} onClick={() => { trial.reset(); save.mutate(v, { onSuccess: onDone }) }} data-testid="rule-save">{t('common.save')}</Button>
        </Group>
      </Group>
    </Stack>
  )
}

/** Rules that open requests from what modules report. */
export function RequestRules({ setup: s }: { setup: RequestSetup }) {
  const { t, i18n } = useTranslation()
  const [edit, setEdit] = useState<RequestRule | 'new' | null>(null)
  return (
    <Stack>
      <Group justify="space-between">
        <Stack gap={2} style={{ flex: '1 1 320px' }}>
          <Group gap="xs">
            <Title order={3} size="h4">{t('requests.rules.title')}</Title>
            {s.rules.length > 0 && <Badge variant="default">{s.rules.length}</Badge>}
          </Group>
          <Text size="sm" c="dimmed">{t('requests.rules.hint')}</Text>
        </Stack>
        <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setEdit('new')} data-testid="new-rule">{t('requests.rules.new')}</Button>
      </Group>
      {s.rules.length === 0 && <Text c="dimmed" size="sm">{s.topics.length ? t('requests.rules.none') : t('requests.rules.noTopics')}</Text>}
      {s.rules.map((r) => (
        <Card key={r.id} withBorder opacity={r.enabled ? 1 : 0.6} data-testid={`setup-rule-${r.id}`}>
          <Group justify="space-between" align="flex-start" wrap="nowrap">
            <Stack gap={6}>
              <Group gap="xs">
                <Text size="sm" fw={600}>{r.name}</Text>
                {!r.enabled && <Badge size="xs" variant="default">{t('requests.rules.offBadge')}</Badge>}
              </Group>
              <RuleSummary r={r} catalog={s} />
              {r.lastError ? <Text size="xs" c="orange"><IconAlertTriangle size={12} /> {t(`requests.rules.errors.${r.lastError}`, { defaultValue: t('requests.rules.errors.other', { field: r.lastError }) })}</Text>
                : r.firedAt && <Text size="xs" c="dimmed">{t('requests.rules.fired', { at: formatDateTime(r.firedAt, i18n.language) })}</Text>}
            </Stack>
            <Button size="xs" variant="subtle" leftSection={<IconPencil size={14} />} style={{ flexShrink: 0 }} onClick={() => setEdit(r)}>{t('common.edit')}</Button>
          </Group>
        </Card>
      ))}
      <Modal opened={edit !== null} onClose={() => setEdit(null)} title={edit === 'new' ? t('requests.rules.new') : t('requests.rules.edit')} size="lg">
        {edit !== null && <RuleForm setup={s} initial={edit === 'new' ? null : edit} onDone={() => setEdit(null)} />}
      </Modal>
    </Stack>
  )
}
