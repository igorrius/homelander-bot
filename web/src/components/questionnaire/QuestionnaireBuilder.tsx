import { ActionIcon, Badge, Button, Card, Group, Menu, MultiSelect, NumberInput, Select, Stack, Switch, Text, Textarea, TextInput, Tooltip } from '@mantine/core'
import { IconArrowDown, IconArrowUp, IconCopy, IconFilePlus, IconPlus, IconTrash, IconX } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { qTypes, type QCondition, type QOp, type QPage, type QQuestion, type QSchema, type QType } from '../../api/questionnaires'
import { allQuestions, earlierQuestions, newQuestion, nextId, pruneConditions, unanswered, withOptions } from '../../lib/questionnaire'

export interface QuestionnaireBuilderProps {
  schema: QSchema
  onChange(s: QSchema): void
  /** An open questionnaire: only texts change. */
  frozen?: boolean
  /** Server errors by field path ("pages.0.questions.1.title"). */
  errors?: Record<string, string>
}

const ops: QOp[] = ['equals', 'not_equals', 'any_of', 'answered', 'not_answered']

function move<T>(list: T[], from: number, to: number): T[] {
  if (to < 0 || to >= list.length) return list
  const out = [...list]
  const [x] = out.splice(from, 1)
  out.splice(to, 0, x)
  return out
}

/** The form builder: pages of questions, added from a palette, with per-type settings and conditions. */
export function QuestionnaireBuilder({ schema, onChange, frozen, errors = {} }: QuestionnaireBuilderProps) {
  const { t } = useTranslation()
  const taken = () => allQuestions(schema).map((q) => q.id)
  const emit = (s: QSchema) => onChange(pruneConditions(s))
  const setPage = (pi: number, page: QPage) => emit({ pages: schema.pages.map((p, i) => (i === pi ? page : p)) })
  const setQuestion = (pi: number, qi: number, q: QQuestion) =>
    setPage(pi, { ...schema.pages[pi], questions: schema.pages[pi].questions.map((x, i) => (i === qi ? q : x)) })
  const addPage = () => emit({ pages: [...schema.pages, { id: nextId('p', schema.pages.map((p) => p.id)), title: '', questions: [] }] })
  const addQuestion = (pi: number, type: QType) =>
    setPage(pi, { ...schema.pages[pi], questions: [...schema.pages[pi].questions, newQuestion(type, taken())] })

  return (
    <Stack>
      {schema.pages.length === 0 && <Text c="dimmed">{t('questionnaire.builder.noPages')}</Text>}
      {schema.pages.map((page, pi) => {
        const pp = `pages.${pi}`
        return (
          <Card key={page.id} withBorder data-testid={`page-${page.id}`} bg="var(--mantine-color-gray-light)">
            <Stack>
              <Group justify="space-between">
                <Badge variant="light">{t('questionnaire.builder.page', { n: pi + 1 })}</Badge>
                {!frozen && (
                  <Group gap={4}>
                    <ActionIcon variant="subtle" color="gray" disabled={pi === 0} aria-label={t('questionnaire.builder.pageUp')}
                      onClick={() => emit({ pages: move(schema.pages, pi, pi - 1) })}><IconArrowUp size={16} /></ActionIcon>
                    <ActionIcon variant="subtle" color="gray" disabled={pi === schema.pages.length - 1} aria-label={t('questionnaire.builder.pageDown')}
                      onClick={() => emit({ pages: move(schema.pages, pi, pi + 1) })}><IconArrowDown size={16} /></ActionIcon>
                    <ActionIcon variant="subtle" color="red" aria-label={t('questionnaire.builder.deletePage')}
                      onClick={() => emit({ pages: schema.pages.filter((_, i) => i !== pi) })}><IconTrash size={16} /></ActionIcon>
                  </Group>
                )}
              </Group>
              <TextInput label={t('questionnaire.builder.pageTitle')} value={page.title ?? ''} maxLength={300} error={errors[`${pp}.title`]}
                onChange={(e) => setPage(pi, { ...page, title: e.currentTarget.value })} />
              <Textarea label={t('questionnaire.builder.pageDescription')} value={page.description ?? ''} autosize minRows={1}
                error={errors[`${pp}.description`]} onChange={(e) => setPage(pi, { ...page, description: e.currentTarget.value })} />
              {pi > 0 && (
                <ConditionEditor schema={schema} pi={pi} qi={0} value={page.show} disabled={frozen} errors={errors} path={`${pp}.show`}
                  label={t('questionnaire.builder.showPage')} onChange={(show) => setPage(pi, { ...page, show })} />
              )}
              {errors[`${pp}.questions`] && <Text size="xs" c="red">{t('questionnaire.builder.pageEmpty')}</Text>}
              {page.questions.map((q, qi) => (
                <QuestionEditor key={q.id} schema={schema} pi={pi} qi={qi} q={q} frozen={frozen} errors={errors}
                  onChange={(x) => setQuestion(pi, qi, x)}
                  onMove={(d) => setPage(pi, { ...page, questions: move(page.questions, qi, qi + d) })}
                  onCopy={() => setPage(pi, { ...page, questions: [...page.questions.slice(0, qi + 1),
                    { ...q, id: nextId('q', taken()) }, ...page.questions.slice(qi + 1)] })}
                  onDelete={() => setPage(pi, { ...page, questions: page.questions.filter((_, i) => i !== qi) })} />
              ))}
              {!frozen && (
                <Menu position="bottom-start" withinPortal>
                  <Menu.Target>
                    <Button variant="light" leftSection={<IconPlus size={16} />} w="fit-content">{t('questionnaire.builder.addQuestion')}</Button>
                  </Menu.Target>
                  <Menu.Dropdown>
                    {qTypes.map((x) => (
                      <Menu.Item key={x} onClick={() => addQuestion(pi, x)}>{t(`questionnaire.types.${x}`)}</Menu.Item>
                    ))}
                  </Menu.Dropdown>
                </Menu>
              )}
            </Stack>
          </Card>
        )
      })}
      {errors.pages && <Text size="sm" c="red">{errors.pages}</Text>}
      {!frozen && (
        <Button variant="default" leftSection={<IconFilePlus size={16} />} w="fit-content" onClick={addPage}>
          {t('questionnaire.builder.addPage')}
        </Button>
      )}
    </Stack>
  )
}

function QuestionEditor({ schema, pi, qi, q, frozen, errors, onChange, onMove, onCopy, onDelete }: {
  schema: QSchema
  pi: number
  qi: number
  q: QQuestion
  frozen?: boolean
  errors: Record<string, string>
  onChange(q: QQuestion): void
  onMove(d: number): void
  onCopy(): void
  onDelete(): void
}) {
  const { t } = useTranslation()
  const qp = `pages.${pi}.questions.${qi}`
  const err = (f: string) => errors[`${qp}.${f}`]
  const opts = q.options ?? []
  const setOpt = (i: number, text: string) => onChange({ ...q, options: opts.map((o, j) => (j === i ? { ...o, text } : o)) })
  const num = (v: string | number) => (v === '' ? undefined : Number(v))
  return (
    <Card withBorder data-testid={`question-${q.id}`}>
      <Stack gap="sm">
        <Group justify="space-between" wrap="nowrap">
          <Badge variant="outline" color="gray">{t(`questionnaire.types.${q.type}`)}</Badge>
          {!frozen && (
            <Group gap={4} wrap="nowrap">
              <ActionIcon variant="subtle" color="gray" aria-label={t('questionnaire.builder.up')} onClick={() => onMove(-1)}><IconArrowUp size={16} /></ActionIcon>
              <ActionIcon variant="subtle" color="gray" aria-label={t('questionnaire.builder.down')} onClick={() => onMove(1)}><IconArrowDown size={16} /></ActionIcon>
              <Tooltip label={t('questionnaire.builder.copy')}>
                <ActionIcon variant="subtle" color="gray" aria-label={t('questionnaire.builder.copy')} onClick={onCopy}><IconCopy size={16} /></ActionIcon>
              </Tooltip>
              <ActionIcon variant="subtle" color="red" aria-label={t('questionnaire.builder.delete')} onClick={onDelete}><IconTrash size={16} /></ActionIcon>
            </Group>
          )}
        </Group>
        <TextInput label={q.type === 'info' ? t('questionnaire.builder.heading') : t('questionnaire.builder.question')} value={q.title}
          maxLength={300} error={err('title')} placeholder={q.type === 'premise' ? t('questionnaire.fill.premise') : undefined}
          onChange={(e) => onChange({ ...q, title: e.currentTarget.value })} />
        <Textarea label={q.type === 'info' ? t('questionnaire.builder.text') : t('questionnaire.builder.help')} value={q.help ?? ''} autosize
          minRows={1} error={err('help')} onChange={(e) => onChange({ ...q, help: e.currentTarget.value })} />
        {q.type === 'premise' && <Text size="xs" c="dimmed">{t('questionnaire.builder.premiseHint')}</Text>}
        {withOptions(q.type) && (
          <Stack gap="xs">
            <Text size="sm" fw={500}>{t('questionnaire.builder.options')}</Text>
            {opts.map((o, i) => (
              <Group key={o.id} gap="xs" wrap="nowrap">
                <TextInput aria-label={t('questionnaire.builder.option', { n: i + 1 })} placeholder={t('questionnaire.builder.option', { n: i + 1 })}
                  value={o.text} maxLength={300} style={{ flex: 1 }} error={err(`options.${i}.text`)} onChange={(e) => setOpt(i, e.currentTarget.value)} />
                {!frozen && (
                  <ActionIcon variant="subtle" color="gray" aria-label={t('questionnaire.builder.removeOption')}
                    onClick={() => onChange({ ...q, options: opts.filter((_, j) => j !== i) })}><IconX size={16} /></ActionIcon>
                )}
              </Group>
            ))}
            {err('options') && <Text size="xs" c="red">{err('options')}</Text>}
            {!frozen && (
              <Group>
                <Button variant="subtle" size="xs" leftSection={<IconPlus size={14} />} disabled={opts.length >= 50}
                  onClick={() => onChange({ ...q, options: [...opts, { id: nextId('o', opts.map((x) => x.id)), text: '' }] })}>
                  {t('questionnaire.builder.addOption')}
                </Button>
                <Switch size="xs" label={t('questionnaire.builder.other')} checked={!!q.other}
                  onChange={(e) => onChange({ ...q, other: e.currentTarget.checked || undefined })} />
              </Group>
            )}
          </Stack>
        )}
        {q.type === 'multiple' && (
          <Group gap="sm">
            <NumberInput label={t('questionnaire.builder.minChoices')} value={q.min ?? ''} min={0} maw={160} disabled={frozen}
              onChange={(v) => onChange({ ...q, min: num(v) })} />
            <NumberInput label={t('questionnaire.builder.maxChoices')} value={q.max ?? ''} min={1} maw={160} disabled={frozen} error={err('max')}
              onChange={(v) => onChange({ ...q, max: num(v) })} />
          </Group>
        )}
        {q.type === 'number' && (
          <Group gap="sm">
            <NumberInput label={t('questionnaire.builder.min')} value={q.min ?? ''} maw={140} disabled={frozen} onChange={(v) => onChange({ ...q, min: num(v) })} />
            <NumberInput label={t('questionnaire.builder.max')} value={q.max ?? ''} maw={140} disabled={frozen} error={err('max')}
              onChange={(v) => onChange({ ...q, max: num(v) })} />
            <TextInput label={t('questionnaire.builder.unit')} value={q.unit ?? ''} maw={140} maxLength={30}
              onChange={(e) => onChange({ ...q, unit: e.currentTarget.value || undefined })} />
          </Group>
        )}
        {q.type === 'scale' && (
          <Group gap="sm" align="flex-start">
            <NumberInput label={t('questionnaire.builder.from')} value={q.min ?? 1} min={0} max={1} maw={100} disabled={frozen}
              onChange={(v) => onChange({ ...q, min: num(v) })} />
            <NumberInput label={t('questionnaire.builder.to')} value={q.max ?? 5} min={2} max={10} maw={100} disabled={frozen} error={err('max')}
              onChange={(v) => onChange({ ...q, max: num(v) })} />
            <TextInput label={t('questionnaire.builder.minLabel')} value={q.minLabel ?? ''} maw={180}
              onChange={(e) => onChange({ ...q, minLabel: e.currentTarget.value || undefined })} />
            <TextInput label={t('questionnaire.builder.maxLabel')} value={q.maxLabel ?? ''} maw={180}
              onChange={(e) => onChange({ ...q, maxLabel: e.currentTarget.value || undefined })} />
          </Group>
        )}
        {q.type === 'files' && (
          <NumberInput label={t('questionnaire.builder.maxFiles')} value={q.max ?? 5} min={1} max={10} maw={180} disabled={frozen} error={err('max')}
            onChange={(v) => onChange({ ...q, max: num(v) })} />
        )}
        {!unanswered(q.type) && (
          <Switch label={t('questionnaire.builder.required')} checked={!!q.required} disabled={frozen}
            onChange={(e) => onChange({ ...q, required: e.currentTarget.checked || undefined })} />
        )}
        <ConditionEditor schema={schema} pi={pi} qi={qi} value={q.show} disabled={frozen} errors={errors} path={`${qp}.show`}
          label={t('questionnaire.builder.showQuestion')} onChange={(show) => onChange({ ...q, show })} />
      </Stack>
    </Card>
  )
}

function ConditionEditor({ schema, pi, qi, value, onChange, disabled, label, errors, path }: {
  schema: QSchema
  pi: number
  qi: number
  value?: QCondition
  onChange(c?: QCondition): void
  disabled?: boolean
  label: string
  errors: Record<string, string>
  path: string
}) {
  const { t } = useTranslation()
  const earlier = earlierQuestions(schema, pi, qi)
  if (earlier.length === 0) return null
  if (!value) {
    return disabled ? null : (
      <Button variant="subtle" size="xs" w="fit-content" onClick={() => onChange({ question: earlier[earlier.length - 1].id, op: 'answered' })}>
        {label}
      </Button>
    )
  }
  const target = earlier.find((q) => q.id === value.question)
  const choiceValues = target && (withOptions(target.type) || target.type === 'yes_no')
    ? target.type === 'yes_no'
      ? [{ value: 'yes', label: t('questionnaire.fill.yes') }, { value: 'no', label: t('questionnaire.fill.no') }]
      : [...(target.options ?? []).map((o) => ({ value: o.id, label: o.text || o.id })),
        ...(target.other ? [{ value: 'other', label: t('questionnaire.fill.other') }] : [])]
    : null
  const needsValue = value.op !== 'answered' && value.op !== 'not_answered'
  const err = errors[`${path}.question`] ?? errors[`${path}.values`] ?? errors[`${path}.op`]
  return (
    <Card withBorder p="xs" bg="var(--mantine-color-blue-light)">
      <Stack gap="xs">
        <Group justify="space-between">
          <Text size="sm" fw={500}>{label}</Text>
          {!disabled && (
            <ActionIcon variant="subtle" color="gray" aria-label={t('questionnaire.builder.removeCondition')} onClick={() => onChange(undefined)}>
              <IconX size={16} />
            </ActionIcon>
          )}
        </Group>
        <Group gap="xs" align="flex-end">
          <Select aria-label={t('questionnaire.builder.conditionQuestion')} disabled={disabled} allowDeselect={false} miw={200}
            data={earlier.map((q) => ({ value: q.id, label: q.title || t(`questionnaire.types.${q.type}`) }))} value={value.question}
            onChange={(v) => v && onChange({ question: v, op: value.op, values: [] })} />
          <Select aria-label={t('questionnaire.builder.conditionOp')} disabled={disabled} allowDeselect={false} maw={200}
            data={ops.filter((o) => o !== 'any_of' || choiceValues).map((o) => ({ value: o, label: t(`questionnaire.ops.${o}`) }))}
            value={value.op} onChange={(v) => v && onChange({ ...value, op: v as QOp, values: v === 'answered' || v === 'not_answered' ? undefined : (value.values ?? []).slice(0, v === 'any_of' ? undefined : 1) })} />
          {needsValue && choiceValues && value.op === 'any_of' && (
            <MultiSelect aria-label={t('questionnaire.builder.conditionValue')} disabled={disabled} data={choiceValues} value={value.values ?? []} miw={200}
              onChange={(v) => onChange({ ...value, values: v })} />
          )}
          {needsValue && choiceValues && value.op !== 'any_of' && (
            <Select aria-label={t('questionnaire.builder.conditionValue')} disabled={disabled} data={choiceValues} value={value.values?.[0] ?? null} miw={160}
              onChange={(v) => onChange({ ...value, values: v ? [v] : [] })} />
          )}
          {needsValue && !choiceValues && (
            <TextInput aria-label={t('questionnaire.builder.conditionValue')} disabled={disabled} value={value.values?.[0] ?? ''} maw={200}
              onChange={(e) => onChange({ ...value, values: [e.currentTarget.value] })} />
          )}
        </Group>
        {err && <Text size="xs" c="red">{err}</Text>}
      </Stack>
    </Card>
  )
}
