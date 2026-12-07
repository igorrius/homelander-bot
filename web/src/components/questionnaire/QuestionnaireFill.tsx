import { Alert, Button, Card, Checkbox, Group, NumberInput, Progress, Radio, SegmentedControl, Select, Stack, Text, Textarea, TextInput, Title } from '@mantine/core'
import { IconArrowLeft, IconArrowRight, IconSend } from '@tabler/icons-react'
import { useMemo, useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import type { QAnswer, QAnswers, QQuestion, QSchema } from '../../api/questionnaires'
import { missingOnPage, visible } from '../../lib/questionnaire'
import { DayInput } from '../DayInput'

export interface QuestionnaireFillProps {
  schema: QSchema
  answers: QAnswers
  onChange(next: QAnswers): void
  /** What the premise question shows (number, entrance, floor); null: none known. */
  premise?: string | null
  /** Draws a files question's field; without it the field is shown but cannot take files. */
  files?(q: QQuestion, a: QAnswer | undefined, set: (a: QAnswer) => void): ReactNode
  /** Called on the last page's Submit once every shown required question is answered; none: no button. */
  onSubmit?(): void
  submitting?: boolean
  submitLabel?: string
  /** Server errors by field ("answers.<id>"). */
  errors?: Record<string, string>
  disabled?: boolean
  /** More buttons beside Back and Next, such as "Save draft". */
  actions?: ReactNode
}

/** A questionnaire as respondents fill it in: one page at a time with Back and Next, conditions applied live. */
export function QuestionnaireFill(p: QuestionnaireFillProps) {
  const { t } = useTranslation()
  const [at, setAt] = useState(0)
  const [tried, setTried] = useState<Set<string>>(new Set())
  const shown = useMemo(() => visible(p.schema, p.answers), [p.schema, p.answers])
  const pages = p.schema.pages.filter((x) => shown.pages.has(x.id))
  const index = Math.min(at, Math.max(pages.length - 1, 0))
  const page = pages[index]
  if (!page) return <Alert color="gray">{t('questionnaire.fill.empty')}</Alert>
  const last = index === pages.length - 1
  const missing = missingOnPage(page, shown.questions, p.answers)
  const set = (id: string, a: QAnswer) => p.onChange({ ...p.answers, [id]: a })
  const next = () => {
    if (missing.length > 0) {
      setTried(new Set([...tried, page.id]))
      return
    }
    if (last) p.onSubmit?.()
    else setAt(index + 1)
  }
  const error = (q: QQuestion) =>
    p.errors?.[`answers.${q.id}`] ?? (tried.has(page.id) && missing.includes(q.id) ? t('validation.required') : undefined)

  return (
    <Stack>
      {pages.length > 1 && (
        <Stack gap={4}>
          <Text size="xs" c="dimmed">{t('questionnaire.fill.pageOf', { n: index + 1, total: pages.length })}</Text>
          <Progress value={((index + 1) / pages.length) * 100} size="sm" />
        </Stack>
      )}
      {(page.title || page.description) && (
        <Card withBorder bg="var(--mantine-color-teal-light)">
          {page.title && <Title order={3} size="h4">{page.title}</Title>}
          {page.description && <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{page.description}</Text>}
        </Card>
      )}
      {page.questions.filter((q) => shown.questions.has(q.id)).map((q) => (
        <Card key={q.id} withBorder data-testid={`q-${q.id}`}>
          <Field q={q} a={p.answers[q.id]} set={(a) => set(q.id, a)} error={error(q)} premise={p.premise ?? null}
            files={p.files} disabled={p.disabled} />
        </Card>
      ))}
      <Group justify="space-between">
        <Button variant="default" leftSection={<IconArrowLeft size={16} />} disabled={index === 0} onClick={() => setAt(index - 1)}>
          {t('questionnaire.fill.back')}
        </Button>
        {p.actions}
        {(!last || p.onSubmit) && (
          <Button rightSection={last ? <IconSend size={16} /> : <IconArrowRight size={16} />} loading={last && p.submitting}
            disabled={p.disabled} onClick={next}>
            {last ? (p.submitLabel ?? t('questionnaire.fill.submit')) : t('questionnaire.fill.next')}
          </Button>
        )}
      </Group>
    </Stack>
  )
}

function Field({ q, a, set, error, premise, files, disabled }: {
  q: QQuestion
  a: QAnswer | undefined
  set(a: QAnswer): void
  error?: string
  premise: string | null
  files?: QuestionnaireFillProps['files']
  disabled?: boolean
}) {
  const { t } = useTranslation()
  const label = q.title
  const common = { label, description: q.help, required: q.required, error, disabled }
  const choices = a?.choices ?? []
  const opts = (q.options ?? []).map((o) => ({ value: o.id, label: o.text || '—' }))
  const other = q.other ? [{ value: 'other', label: t('questionnaire.fill.other') }] : []
  const otherText = choices.includes('other') && (
    <TextInput aria-label={t('questionnaire.fill.otherText')} placeholder={t('questionnaire.fill.otherText')} mt="xs" value={a?.other ?? ''}
      disabled={disabled} onChange={(e) => set({ ...a, other: e.currentTarget.value })} />
  )
  switch (q.type) {
    case 'info':
      return (
        <Stack gap={4}>
          {q.title && <Text fw={500}>{q.title}</Text>}
          {q.help && <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{q.help}</Text>}
        </Stack>
      )
    case 'premise':
      return (
        <Stack gap={4}>
          <Text fw={500}>{q.title || t('questionnaire.fill.premise')}</Text>
          <Text size="sm" c={premise ? undefined : 'dimmed'}>{premise ?? t('questionnaire.fill.premiseAuto')}</Text>
        </Stack>
      )
    case 'short_text':
      return <TextInput {...common} value={a?.text ?? ''} maxLength={500} onChange={(e) => set({ text: e.currentTarget.value })} />
    case 'long_text':
      return <Textarea {...common} value={a?.text ?? ''} autosize minRows={3} maxLength={5000} onChange={(e) => set({ text: e.currentTarget.value })} />
    case 'phone':
      return <TextInput {...common} type="tel" inputMode="tel" autoComplete="tel" value={a?.text ?? ''} onChange={(e) => set({ text: e.currentTarget.value })} />
    case 'email':
      return <TextInput {...common} type="email" autoComplete="email" value={a?.text ?? ''} onChange={(e) => set({ text: e.currentTarget.value })} />
    case 'date':
      return <DayInput {...common} value={a?.text ?? ''} onChange={(v) => set({ text: v })} />
    case 'number':
      return (
        <NumberInput {...common} value={a?.number ?? ''} min={q.min} max={q.max} suffix={q.unit ? ` ${q.unit}` : undefined} maw={260}
          onChange={(v) => set(v === '' ? {} : { number: Number(v) })} />
      )
    case 'yes_no':
      return (
        <Radio.Group {...common} value={choices[0] ?? null} onChange={(v) => set({ choices: [v] })}>
          <Stack gap="xs" mt="xs">
            <Radio value="yes" label={t('questionnaire.fill.yes')} disabled={disabled} />
            <Radio value="no" label={t('questionnaire.fill.no')} disabled={disabled} />
          </Stack>
        </Radio.Group>
      )
    case 'single':
      return (
        <Radio.Group {...common} value={choices[0] ?? null} onChange={(v) => set({ choices: [v], other: a?.other })}>
          <Stack gap="xs" mt="xs">
            {[...opts, ...other].map((o) => <Radio key={o.value} value={o.value} label={o.label} disabled={disabled} />)}
          </Stack>
          {otherText}
        </Radio.Group>
      )
    case 'dropdown':
      return (
        <>
          <Select {...common} data={[...opts, ...other]} value={choices[0] ?? null} maw={420} clearable
            onChange={(v) => set(v ? { choices: [v], other: a?.other } : {})} />
          {otherText}
        </>
      )
    case 'multiple':
      return (
        <Checkbox.Group {...common} value={choices} onChange={(v) => set({ choices: v, other: a?.other })}
          description={[q.help, q.max ? t('questionnaire.fill.atMost', { n: q.max }) : ''].filter(Boolean).join(' · ') || undefined}>
          <Stack gap="xs" mt="xs">
            {[...opts, ...other].map((o) => <Checkbox key={o.value} value={o.value} label={o.label} disabled={disabled} />)}
          </Stack>
          {otherText}
        </Checkbox.Group>
      )
    case 'scale': {
      const lo = q.min ?? 1
      const hi = q.max ?? 5
      const steps = Array.from({ length: hi - lo + 1 }, (_, i) => String(lo + i))
      return (
        <Stack gap={4}>
          <Text size="sm" fw={500}>{label}{q.required && <Text span c="red"> *</Text>}</Text>
          {q.help && <Text size="xs" c="dimmed">{q.help}</Text>}
          <SegmentedControl data={steps} value={a?.number !== undefined ? String(a.number) : ''} disabled={disabled}
            onChange={(v) => set({ number: Number(v) })} aria-label={label} />
          {(q.minLabel || q.maxLabel) && (
            <Group justify="space-between"><Text size="xs" c="dimmed">{q.minLabel}</Text><Text size="xs" c="dimmed">{q.maxLabel}</Text></Group>
          )}
          {error && <Text size="xs" c="red">{error}</Text>}
        </Stack>
      )
    }
    case 'files':
      return (
        <Stack gap={4}>
          <Text size="sm" fw={500}>{label}{q.required && <Text span c="red"> *</Text>}</Text>
          {q.help && <Text size="xs" c="dimmed">{q.help}</Text>}
          {files ? files(q, a, set) : <Text size="sm" c="dimmed">{t('questionnaire.fill.filesPreview', { n: q.max ?? 5 })}</Text>}
          {error && <Text size="xs" c="red">{error}</Text>}
        </Stack>
      )
    case 'consent':
      return (
        <Stack gap={4}>
          {q.help && <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{q.help}</Text>}
          <Checkbox label={label} checked={!!a?.checked} required={q.required} error={error} disabled={disabled}
            onChange={(e) => set(e.currentTarget.checked ? { checked: true } : {})} />
        </Stack>
      )
  }
}
