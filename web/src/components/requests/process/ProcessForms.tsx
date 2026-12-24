import { ActionIcon, Alert, Button, Card, Checkbox, Group, MultiSelect, NumberInput, SegmentedControl, Select, Stack, Switch, TagsInput, Text, TextInput, Title, Tooltip } from '@mantine/core'
import { IconPlus, IconTrash } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { pickText } from '../../../api/installedModules'
import type { ConditionOp, Process, ProcessCondition, ProcessEdge, ProcessField, ProcessFieldType, ProcessNode, ProcessProblem, RequestCategory, RequestUrgency } from '../../../api/requests'
import type { Role } from '../../../api/types'
import { freshId, idRe, problemsOf, textIn, valueKeys, whoOptions, withText } from './graph'

/** Says what is wrong in words. */
export function ProblemText({ p }: { p: ProcessProblem }) {
  const { t } = useTranslation()
  return <>{t(`requests.process.problems.${p.code}`, { defaultValue: p.code, field: p.field })}</>
}

function Problems({ list }: { list: ProcessProblem[] }) {
  if (list.length === 0) return null
  return (
    <Alert color="orange" variant="light" p="xs">
      <Stack gap={2}>{list.map((p, i) => <Text key={i} size="xs"><ProblemText p={p} /></Text>)}</Stack>
    </Alert>
  )
}

export function NodeForm({ g, node, problems, onChange, onRename, onRemove }: {
  g: Process; node: ProcessNode; problems: ProcessProblem[]
  onChange(patch: Partial<ProcessNode>): void; onRename(id: string): void; onRemove(): void
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const hasVote = g.edges.some((e) => e.from === node.id && e.approvals)
  const kind = node.kind === 'start' || node.kind === 'final' ? node.kind : 'normal'
  return (
    <Stack gap="sm" data-testid="node-form">
      <Group justify="space-between">
        <Title order={4} size="h5">{t('requests.process.node')}</Title>
        <Tooltip label={t('requests.process.removeNode')}>
          <ActionIcon variant="subtle" color="red" onClick={onRemove} aria-label={t('requests.process.removeNode')}><IconTrash size={16} /></ActionIcon>
        </Tooltip>
      </Group>
      <Problems list={problemsOf(problems, { node: node.id })} />
      <TextInput label={t('requests.process.nodeName')} description={t('requests.process.nodeNameHint')} value={textIn(node.name, lang)}
        placeholder={pickText(node.name, lang)} onChange={(e) => onChange({ name: withText(node.name, lang, e.currentTarget.value) })} data-testid="node-name" />
      <TextInput label={t('requests.process.publicName')} description={t('requests.process.publicNameHint')} value={textIn(node.public_name, lang)}
        placeholder={pickText(node.name, lang)} onChange={(e) => onChange({ public_name: withText(node.public_name, lang, e.currentTarget.value) })} />
      <Stack gap={4}>
        <Text size="sm" fw={500}>{t('requests.process.kind')}</Text>
        <SegmentedControl value={kind} onChange={(k) => onChange({ kind: k === 'normal' ? '' : (k as ProcessNode['kind']) })} fullWidth
          data={['start', 'normal', 'final'].map((k) => ({ value: k, label: t(`requests.process.kinds.${k}`) }))} />
        <Text size="xs" c="dimmed">{t(`requests.process.kindsHint.${kind}`)}</Text>
      </Stack>
      {hasVote && <Switch label={t('requests.process.manualSkip')} description={t('requests.process.manualSkipHint')} checked={!!node.manual_skip}
        onChange={(e) => onChange({ manual_skip: e.currentTarget.checked || undefined })} />}
      {kind === 'normal' && <Switch label={t('requests.process.projectStep')} description={t('requests.process.projectStepHint')}
        checked={!!node.project} onChange={(e) => onChange({ project: e.currentTarget.checked || undefined })} data-testid="node-project" />}
      {kind !== 'final' && !node.project && <Switch label={t('requests.process.pausesDeadline')} description={t('requests.process.pausesDeadlineHint')}
        checked={!!node.pauses_deadline} onChange={(e) => onChange({ pauses_deadline: e.currentTarget.checked || undefined })} data-testid="node-pauses" />}
      <TextInput label={t('requests.process.id')} description={t('requests.process.idHint')} defaultValue={node.id} key={node.id}
        onBlur={(e) => { const v = e.currentTarget.value.trim(); if (v !== node.id && idRe.test(v) && !g.nodes.some((n) => n.id === v)) onRename(v) }} />
    </Stack>
  )
}

const fieldTypes: ProcessFieldType[] = ['textarea', 'text', 'files', 'number', 'select', 'checkbox', 'date', 'assignee', 'urgency']

function FieldRow({ f, onChange, onRemove }: { f: ProcessField; onChange(f: ProcessField): void; onRemove(): void }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  return (
    <Card withBorder p="xs">
      <Stack gap={6}>
        <Group gap="xs" wrap="nowrap" align="flex-end">
          <TextInput size="xs" style={{ flex: 1 }} label={t('requests.process.fieldLabel')} value={textIn(f.label, lang)} placeholder={pickText(f.label, lang) || f.key}
            onChange={(e) => onChange({ ...f, label: withText(f.label, lang, e.currentTarget.value) })} />
          <Select size="xs" w={150} label={t('requests.process.fieldType')} value={f.type} allowDeselect={false}
            data={fieldTypes.map((x) => ({ value: x, label: t(`requests.process.types.${x}`) }))}
            onChange={(x) => x && onChange({ ...f, type: x as ProcessFieldType, options: x === 'select' ? (f.options ?? []) : undefined })} />
          <ActionIcon variant="subtle" color="red" onClick={onRemove} aria-label={t('requests.process.removeField')} mb={2}><IconTrash size={14} /></ActionIcon>
        </Group>
        {f.type === 'select' && (
          <TagsInput size="xs" label={t('requests.process.options')} description={t('requests.process.optionsHint')}
            value={(f.options ?? []).map((o) => pickText(o.label, lang) || o.value)}
            onChange={(labels) => onChange({ ...f, options: labels.map((l, i) => {
              const old = (f.options ?? []).find((o) => (pickText(o.label, lang) || o.value) === l)
              return old ?? { value: freshId('option', (f.options ?? []).map((o) => o.value).concat(String(i))), label: { [lang]: l } }
            }) })} />
        )}
        <Group gap="md">
          <Checkbox size="xs" label={t('requests.process.required')} checked={!!f.required} onChange={(e) => onChange({ ...f, required: e.currentTarget.checked || undefined })} />
          {f.type !== 'assignee' && <Checkbox size="xs" label={t('requests.process.public')} checked={!!f.public} onChange={(e) => onChange({ ...f, public: e.currentTarget.checked || undefined })} />}
          <Text size="xs" c="dimmed">{t('requests.process.key', { key: f.key })}</Text>
        </Group>
      </Stack>
    </Card>
  )
}

const ops: ConditionOp[] = ['eq', 'ne', 'gt', 'lt', 'in', 'not_in', 'set', 'unset']

function ConditionRow({ g, c, categories, urgencies, onChange, onRemove }: {
  g: Process; c: ProcessCondition; categories: RequestCategory[]; urgencies: RequestUrgency[]
  onChange(c: ProcessCondition): void; onRemove(): void
}) {
  const { t, i18n } = useTranslation()
  const keys = valueKeys(g)
  const field = keys.find((k) => k.key === c.field)
  const choices = c.field === 'urgency' ? urgencies.map((u) => ({ value: String(u.id), label: u.name }))
    : c.field === 'category' ? categories.map((x) => ({ value: String(x.id), label: x.name }))
      : field?.type === 'select' ? (field.options ?? []).map((o) => ({ value: o.value, label: pickText(o.label, i18n.language) || o.value }))
        : field?.type === 'checkbox' ? [{ value: 'true', label: t('common.yes') }, { value: 'false', label: t('common.no') }] : null
  const many = c.op === 'in' || c.op === 'not_in'
  const none = c.op === 'set' || c.op === 'unset'
  return (
    <Group gap="xs" wrap="nowrap" align="flex-end">
      <Select size="xs" style={{ flex: 1 }} label={t('requests.process.condField')} value={c.field} allowDeselect={false}
        data={[{ value: 'urgency', label: t('requests.process.condUrgency') }, { value: 'category', label: t('requests.process.condCategory') },
          ...keys.map((k) => ({ value: k.key, label: pickText(k.label, i18n.language) || k.key }))]}
        onChange={(x) => x && onChange({ field: x, op: c.op })} />
      <Select size="xs" w={110} label={t('requests.process.condOp')} value={c.op} allowDeselect={false}
        data={ops.map((o) => ({ value: o, label: t(`requests.process.ops.${o}`) }))}
        onChange={(x) => x && onChange({ field: c.field, op: x as ConditionOp, value: c.value, values: c.values })} />
      {!none && (many ? (
        <MultiSelect size="xs" style={{ flex: 1 }} label={t('requests.process.condValue')} value={c.values ?? []} data={choices ?? []}
          onChange={(vs) => onChange({ ...c, values: vs, value: undefined })} />
      ) : choices ? (
        <Select size="xs" style={{ flex: 1 }} label={t('requests.process.condValue')} value={c.value ?? null} data={choices}
          onChange={(x) => onChange({ ...c, value: x ?? undefined, values: undefined })} />
      ) : (
        <TextInput size="xs" style={{ flex: 1 }} label={t('requests.process.condValue')} value={c.value ?? ''}
          onChange={(e) => onChange({ ...c, value: e.currentTarget.value, values: undefined })} />
      ))}
      <ActionIcon variant="subtle" color="red" onClick={onRemove} aria-label={t('requests.process.removeCondition')} mb={2}><IconTrash size={14} /></ActionIcon>
    </Group>
  )
}

export function EdgeForm({ g, edge, problems, roles, categories, urgencies, onChange, onRemove }: {
  g: Process; edge: ProcessEdge; problems: ProcessProblem[]; roles: Role[]; categories: RequestCategory[]; urgencies: RequestUrgency[]
  onChange(patch: Partial<ProcessEdge>): void; onRemove(): void
}) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const who = whoOptions(t, roles)
  const nodes = g.nodes.map((n) => ({ value: n.id, label: pickText(n.name, lang) || n.id }))
  const vote = !!edge.approvals
  const fields = edge.require ?? []
  const conds = edge.when ?? []
  const setFields = (fs: ProcessField[]) => onChange({ require: fs.length ? fs : undefined })
  const setConds = (cs: ProcessCondition[]) => onChange({ when: cs.length ? cs : undefined })
  return (
    <Stack gap="sm" data-testid="edge-form">
      <Group justify="space-between">
        <Title order={4} size="h5">{t('requests.process.edge')}</Title>
        <Tooltip label={t('requests.process.removeEdge')}>
          <ActionIcon variant="subtle" color="red" onClick={onRemove} aria-label={t('requests.process.removeEdge')}><IconTrash size={16} /></ActionIcon>
        </Tooltip>
      </Group>
      <Problems list={problemsOf(problems, { edge: edge.id })} />
      <TextInput label={t('requests.process.edgeLabel')} description={t('requests.process.edgeLabelHint')} value={textIn(edge.label, lang)}
        placeholder={pickText(edge.label, lang)} onChange={(e) => onChange({ label: withText(edge.label, lang, e.currentTarget.value) })} data-testid="edge-label" />
      <Group grow>
        <Select label={t('requests.process.from')} value={edge.from} allowDeselect={false} onChange={(x) => x && onChange({ from: x })}
          data={[{ value: '*', label: t('requests.process.anyNode') }, ...nodes]} />
        <Select label={t('requests.process.to')} value={edge.to} allowDeselect={false} onChange={(x) => x && onChange({ to: x })} data={nodes} />
      </Group>
      <SegmentedControl fullWidth value={vote ? 'vote' : 'action'} data={[{ value: 'action', label: t('requests.process.action') }, { value: 'vote', label: t('requests.process.vote') }]}
        onChange={(m) => onChange(m === 'vote'
          ? { approvals: { who: ['permission:requests.approve'], count: 1 }, who: undefined, require: undefined }
          : { approvals: undefined, who: ['permission:requests.dispatch'] })} />
      {!vote && (
        <MultiSelect label={t('requests.process.whoTakes')} description={t('requests.process.whoTakesHint')} value={edge.who ?? []} data={who}
          onChange={(w) => onChange({ who: w })} searchable data-testid="edge-who" />
      )}
      {vote && edge.approvals && (
        <Stack gap="xs">
          <Text size="xs" c="dimmed">{t('requests.process.voteHint')}</Text>
          <MultiSelect label={t('requests.process.approvers')} value={edge.approvals.who} data={who.filter((w) => w.value !== 'author' && w.value !== 'module')}
            onChange={(w) => onChange({ approvals: { ...edge.approvals!, who: w } })} searchable />
          <Group grow>
            <NumberInput label={t('requests.process.count')} min={1} max={10} value={edge.approvals.count}
              onChange={(n) => onChange({ approvals: { ...edge.approvals!, count: Number(n) || 1 } })} />
            <Select label={t('requests.process.rejectTo')} clearable placeholder={t('requests.process.rejectBack')} value={edge.approvals.reject_to ?? null}
              data={nodes} onChange={(x) => onChange({ approvals: { ...edge.approvals!, reject_to: x ?? undefined } })} />
          </Group>
          <Switch label={t('requests.process.allowRequester')} checked={!!edge.approvals.allow_requester}
            onChange={(e) => onChange({ approvals: { ...edge.approvals!, allow_requester: e.currentTarget.checked || undefined } })} />
        </Stack>
      )}
      {!vote && (
        <Stack gap="xs">
          <Group justify="space-between">
            <Text size="sm" fw={500}>{t('requests.process.fields')}</Text>
            <Button size="compact-xs" variant="light" leftSection={<IconPlus size={12} />}
              onClick={() => setFields([...fields, { key: freshId('field', g.edges.flatMap((e) => (e.require ?? []).map((f) => f.key))), type: 'textarea', label: {} }])}>
              {t('requests.process.addField')}</Button>
          </Group>
          {fields.length === 0 && <Text size="xs" c="dimmed">{t('requests.process.noFields')}</Text>}
          {fields.map((f, i) => (
            <FieldRow key={f.key} f={f} onChange={(x) => setFields(fields.map((y, j) => (j === i ? x : y)))} onRemove={() => setFields(fields.filter((_, j) => j !== i))} />
          ))}
        </Stack>
      )}
      <Stack gap="xs">
        <Group justify="space-between">
          <Text size="sm" fw={500}>{t('requests.process.conditions')}</Text>
          <Button size="compact-xs" variant="light" leftSection={<IconPlus size={12} />} onClick={() => setConds([...conds, { field: 'urgency', op: 'eq' }])}>
            {t('requests.process.addCondition')}</Button>
        </Group>
        <Text size="xs" c="dimmed">{conds.length ? t('requests.process.conditionsHint') : t('requests.process.noConditions')}</Text>
        {conds.map((c, i) => (
          <ConditionRow key={i} g={g} c={c} categories={categories} urgencies={urgencies}
            onChange={(x) => setConds(conds.map((y, j) => (j === i ? x : y)))} onRemove={() => setConds(conds.filter((_, j) => j !== i))} />
        ))}
      </Stack>
    </Stack>
  )
}
