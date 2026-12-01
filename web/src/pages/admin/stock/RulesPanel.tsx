import { ActionIcon, Alert, Button, Card, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Text, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconChevronUp, IconEye, IconPencil, IconPlus, IconTrash } from '@tabler/icons-react'
import { Fragment, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useApplyRules, type ApplyPlan } from '../../../api/stock'
import { premiseTypes, type Entrance, type House, type PremiseRule, type PremiseType } from '../../../api/types'
import { useApiErrors } from '../../../lib/errors'
import { entranceLabel, entranceRanges, hasProblems, ruleProblems, ruleSummary, type RuleProblems } from '../../../lib/premises'
import { ApplyPreview } from './ApplyPreview'
import { RuleExceptions, type ExceptionDraft } from './RuleExceptions'

type Draft = Omit<PremiseRule, 'floorFrom' | 'floorTo' | 'perFloor' | 'start' | 'entranceFrom' | 'entranceTo' | 'exceptions'> & {
  floorFrom: number | string
  floorTo: number | string
  perFloor: number | string
  start: number | string
  /** '' = the rule has no entrances. */
  entranceFrom: number | string
  entranceTo: number | string
  exceptions: ExceptionDraft[]
}

const num = (v: number | string) => (v === '' ? NaN : Number(v))
const orNull = (v: number | string) => (v === '' ? null : Number(v))

function toDraft(r: PremiseRule): Draft {
  return { ...r, entranceFrom: r.entranceFrom ?? '', entranceTo: r.entranceTo ?? '',
    exceptions: r.exceptions.map((x) => ({ entrance: x.entrance ?? '', floor: x.floor, count: x.count })) }
}

function clean(d: Draft): PremiseRule {
  const entrances = d.entranceFrom !== '' || d.entranceTo !== ''
  return {
    ...d, floorFrom: num(d.floorFrom), floorTo: num(d.floorTo), perFloor: num(d.perFloor), start: num(d.start), prefix: d.prefix.trim(),
    entranceFrom: orNull(d.entranceFrom), entranceTo: orNull(d.entranceTo),
    exceptions: d.exceptions.map((x) => ({ entrance: entrances ? orNull(x.entrance) : null, floor: num(x.floor), count: num(x.count) })),
  }
}

/** Every number filled in; entrances both or neither; exceptions complete. */
function complete(r: PremiseRule): boolean {
  const entrances = r.entranceFrom !== null || r.entranceTo !== null
  return [r.floorFrom, r.floorTo, r.perFloor, r.start].every(Number.isFinite) &&
    (r.entranceFrom === null) === (r.entranceTo === null) &&
    r.exceptions.every((x) => Number.isFinite(x.floor) && Number.isFinite(x.count) && (!entrances || x.entrance !== null))
}

/** The next rule continues where the last one ends: the floor above, the next number. */
function nextRule(rules: Draft[]): Draft {
  const last = rules[rules.length - 1]
  if (!last) return { id: 0, floorFrom: 1, floorTo: 9, perFloor: 4, type: 'apartment', prefix: '', start: 1, entranceFrom: '', entranceTo: '', exceptions: [] }
  const to = num(last.floorTo)
  const floors = to - num(last.floorFrom) + 1
  const from = Number.isFinite(to) ? to + 1 : 1
  return { id: 0, floorFrom: from, floorTo: from, perFloor: last.perFloor, type: 'apartment', prefix: '',
    start: last.prefix === '' && Number.isFinite(floors) ? num(last.start) + floors * num(last.perFloor) : 1,
    entranceFrom: last.entranceFrom, entranceTo: last.entranceTo, exceptions: [] }
}

const noProblems: RuleProblems = { exceptions: {} }

/** One line about a saved rule, for the folded panel. */
function RuleLine({ r }: { r: PremiseRule }) {
  const { t } = useTranslation()
  const where = r.entranceFrom !== null && r.entranceTo !== null ? t('admin.stock.ruleLineEntrances', { from: r.entranceFrom, to: r.entranceTo }) : ''
  const line = t('admin.stock.ruleLine', { where, from: r.floorFrom, to: r.floorTo, per: r.perFloor,
    type: t(`premise.types.${r.type}`).toLowerCase(), start: `${r.prefix}${r.start}` })
  const extra = r.exceptions.length > 0 ? ` · ${t('admin.stock.ruleLineExceptions', { count: r.exceptions.length })}` : ''
  return <Text size="sm" data-testid="rule-line">{line}{extra}</Text>
}

/**
 * A house's floor rules as rows of inputs, with a live summary. Nothing changes
 * until Apply: "Preview changes" shows what would be created, updated, removed and kept.
 * A house that has rules shows them folded, one line each, so the grid stays in view.
 */
export function RulesPanel({ house, rules, entrances = [] }: { house: House; rules: PremiseRule[]; entrances?: Entrance[] }) {
  const { t } = useTranslation()
  const [drafts, setDrafts] = useState<Draft[]>(() => rules.map(toDraft))
  const [plan, setPlan] = useState<ApplyPlan | null>(null)
  const [open, setOpen] = useState(rules.length === 0)
  const apply = useApplyRules(house.id)
  const { message, fields } = useApiErrors(apply.error)
  const set = (i: number, patch: Partial<Draft>) => setDrafts((ds) => ds.map((d, j) => (j === i ? { ...d, ...patch } : d)))
  const cleaned = drafts.map(clean)
  const ready = cleaned.every(complete)
  // Problems the server would report, shown on their rows as you type; and the one the server did.
  const problems = cleaned.map((r) => (complete(r) ? ruleProblems(r) : noProblems))
  const anyProblem = problems.some(hasProblems)
  const badRule = apply.error?.details?.rule ? Number(apply.error.details.rule) - 1 : -1
  const badException = apply.error?.details?.exception ? Number(apply.error.details.exception) - 1 : -1
  const exceptionErrors = (i: number) => {
    const out: Record<number, string> = Object.fromEntries(Object.entries(problems[i].exceptions).map(([k, v]) => [k, t(`admin.stock.${v}`)]))
    if (badRule === i && badException >= 0 && !out[badException]) out[badException] = fields.rules ?? message ?? ''
    return out
  }
  const ruleError = (i: number) =>
    problems[i].rule ? t(`admin.stock.${problems[i].rule}`) : badRule === i && badException < 0 ? (fields.rules ?? message) : undefined
  const where = badRule >= 0 ? `${t('admin.stock.ruleN', { n: badRule + 1 })}${badException >= 0 ? `, ${t('admin.stock.exceptionN', { n: badException + 1 })}` : ''}: ` : ''
  const summary = ruleSummary(cleaned)
  const parts = premiseTypes.filter((x) => summary[x] > 0).map((x) => `${t(`premise.types.${x}`)}: ${summary[x]}`)
  const names = new Map(entrances.map((e) => [e.number, e.name]))
  const ranges = entranceRanges(cleaned).map((r) =>
    t('admin.stock.rangeLine', { entrance: entranceLabel(t, { number: r.entrance, name: names.get(r.entrance) ?? '' }), ranges: r.ranges.join(', ') }))
  const overlap = apply.error?.fields.rules === 'overlap'
  const preview = () => apply.mutate({ rules: cleaned, dryRun: true }, { onSuccess: setPlan })
  const confirm = () =>
    apply.mutate({ rules: cleaned, dryRun: false }, {
      onSuccess: (p) => {
        setPlan(null)
        notifications.show({ color: 'green', message: t('admin.stock.applied', { create: p.create.length, update: p.update.length, remove: p.remove.length }) })
      },
    })
  if (!open) {
    return (
      <Card withBorder>
        <Stack gap="xs">
          <Group justify="space-between" gap="xs">
            <Title order={3} size="h4">{t('admin.stock.rules')}</Title>
            <Button variant="default" size="xs" leftSection={<IconPencil size={14} />} onClick={() => setOpen(true)} data-testid="rules-edit">
              {t('admin.stock.editRules')}
            </Button>
          </Group>
          {rules.map((r) => <RuleLine key={r.id} r={r} />)}
          {ranges.length > 0 && (
            <Text size="sm" c="dimmed" data-testid="entrance-ranges">{`${t('admin.stock.ranges')}: ${ranges.join(' · ')}`}</Text>
          )}
        </Stack>
      </Card>
    )
  }
  return (
    <Card withBorder>
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start" gap="xs">
          <div style={{ flex: 1, minWidth: 0 }}>
            <Title order={3} size="h4">{t('admin.stock.rules')}</Title>
            <Text size="sm" c="dimmed">{t('admin.stock.rulesHint')}</Text>
          </div>
          {rules.length > 0 && (
            <Button variant="subtle" size="xs" leftSection={<IconChevronUp size={14} />} onClick={() => setOpen(false)}>
              {t('admin.stock.collapseRules')}
            </Button>
          )}
        </Group>
        {drafts.length === 0 && <Text size="sm">{t('admin.stock.noRules')}</Text>}
        {drafts.map((d, i) => (
          <Paper key={i} withBorder p="xs" data-testid="rule-row" data-invalid={hasProblems(problems[i]) || badRule === i ? 'true' : undefined}
            style={hasProblems(problems[i]) || badRule === i ? { borderColor: 'var(--mantine-color-red-filled)' } : undefined}>
            <Group align="flex-start" gap="xs" wrap="nowrap">
              <Stack gap="xs" style={{ flex: 1, minWidth: 0 }}>
              <SimpleGrid cols={{ base: 2, xs: 4, lg: 8 }} spacing="xs" verticalSpacing="xs">
                <NumberInput size="xs" label={t('admin.stock.floorFrom')} value={d.floorFrom} onChange={(v) => set(i, { floorFrom: v })} allowDecimal={false} min={-200} max={200} />
                <NumberInput size="xs" label={t('admin.stock.floorTo')} value={d.floorTo} onChange={(v) => set(i, { floorTo: v })} allowDecimal={false} min={-200} max={200} />
                <NumberInput size="xs" label={t('admin.stock.perFloor')} value={d.perFloor} onChange={(v) => set(i, { perFloor: v })} allowDecimal={false} min={1} max={100} />
                <Select size="xs" label={t('admin.stock.type')} value={d.type} allowDeselect={false} onChange={(v) => v && set(i, { type: v as PremiseType })}
                  data={premiseTypes.map((x) => ({ value: x, label: t(`premise.type.${x}`) }))} />
                <TextInput size="xs" label={t('admin.stock.prefix')} value={d.prefix} onChange={(e) => set(i, { prefix: e.currentTarget.value })} maxLength={8} placeholder="—" />
                <NumberInput size="xs" label={t('admin.stock.start')} value={d.start} onChange={(v) => set(i, { start: v })} allowDecimal={false} min={0} />
                <NumberInput size="xs" label={t('admin.stock.entranceFrom')} value={d.entranceFrom} onChange={(v) => set(i, { entranceFrom: v })}
                  allowDecimal={false} allowNegative={false} min={1} max={50} placeholder="—" />
                <NumberInput size="xs" label={t('admin.stock.entranceTo')} value={d.entranceTo} onChange={(v) => set(i, { entranceTo: v })}
                  allowDecimal={false} allowNegative={false} min={1} max={50} placeholder="—" />
              </SimpleGrid>
              {ruleError(i) && <Text size="xs" c="red" role="alert">{ruleError(i)}</Text>}
              <RuleExceptions value={d.exceptions} onChange={(exceptions) => set(i, { exceptions })}
                withEntrances={d.entranceFrom !== '' || d.entranceTo !== ''} errors={exceptionErrors(i)}
                defaults={{ entrance: d.entranceFrom, floor: d.floorFrom,
                  count: Number.isFinite(num(d.perFloor)) ? Math.max(0, num(d.perFloor) - 1) : 0 }} />
              </Stack>
              <ActionIcon variant="subtle" color="red" aria-label={t('admin.stock.removeRule')} onClick={() => setDrafts((ds) => ds.filter((_, j) => j !== i))} mt={21}>
                <IconTrash size={16} />
              </ActionIcon>
            </Group>
          </Paper>
        ))}
        <Text size="sm" data-testid="rule-summary" c={anyProblem ? 'red' : undefined}>
          {anyProblem ? t('admin.stock.fixRows') : parts.length > 0 ? t('admin.stock.summary', { list: parts.join(' · ') }) : t('admin.stock.summaryEmpty')}
        </Text>
        {ranges.length > 0 && !anyProblem && (
          <Text size="sm" data-testid="entrance-ranges">
            <Text span size="sm" c="dimmed">{`${t('admin.stock.ranges')}: `}</Text>
            {ranges.map((r, i) => (
              <Fragment key={i}>
                {i > 0 && ' · '}
                <span style={{ whiteSpace: 'nowrap' }}>{r}</span>
              </Fragment>
            ))}
          </Text>
        )}
        {apply.error && !plan && (
          <Alert color="red" p="xs">
            {overlap ? `${t('validation.overlap')}: ${apply.error?.details.number ?? ''}` : `${where}${message ?? fields.rules ?? ''}`}
          </Alert>
        )}
        <Group gap="xs">
          <Button variant="default" size="sm" leftSection={<IconPlus size={16} />} onClick={() => setDrafts((ds) => [...ds, nextRule(ds)])}>
            {t('admin.stock.addRule')}
          </Button>
          <Button size="sm" leftSection={<IconEye size={16} />} onClick={preview} loading={apply.isPending && !plan} disabled={!ready || anyProblem}>
            {t('admin.stock.preview')}
          </Button>
        </Group>
      </Stack>
      <ApplyPreview plan={plan} busy={apply.isPending} error={plan ? apply.error : null} onClose={() => setPlan(null)} onApply={confirm} />
    </Card>
  )
}
