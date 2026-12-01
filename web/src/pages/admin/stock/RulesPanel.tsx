import { ActionIcon, Alert, Button, Card, Group, NumberInput, Paper, Select, SimpleGrid, Stack, Text, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconEye, IconPlus, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useApplyRules, type ApplyPlan } from '../../../api/stock'
import { premiseTypes, type House, type PremiseRule, type PremiseType } from '../../../api/types'
import { useApiErrors } from '../../../lib/errors'
import { ruleSummary } from '../../../lib/premises'
import { ApplyPreview } from './ApplyPreview'

type Draft = Omit<PremiseRule, 'floorFrom' | 'floorTo' | 'perFloor' | 'start'> & {
  floorFrom: number | string
  floorTo: number | string
  perFloor: number | string
  start: number | string
}

const num = (v: number | string) => (v === '' ? NaN : Number(v))

/** The next rule continues where the last one ends: the floor above, the next number. */
function nextRule(rules: Draft[]): Draft {
  const last = rules[rules.length - 1]
  if (!last) return { id: 0, floorFrom: 1, floorTo: 9, perFloor: 4, type: 'apartment', prefix: '', start: 1 }
  const to = num(last.floorTo)
  const floors = to - num(last.floorFrom) + 1
  const from = Number.isFinite(to) ? (to + 1 === 0 ? 1 : to + 1) : 1
  return { id: 0, floorFrom: from, floorTo: from, perFloor: last.perFloor, type: 'apartment', prefix: '',
    start: last.prefix === '' && Number.isFinite(floors) ? num(last.start) + floors * num(last.perFloor) : 1 }
}

/**
 * A house's floor rules as rows of inputs, with a live summary. Nothing changes
 * until Apply: "Preview changes" shows what would be created, updated, removed and kept.
 */
export function RulesPanel({ house, rules }: { house: House; rules: PremiseRule[] }) {
  const { t } = useTranslation()
  const [drafts, setDrafts] = useState<Draft[]>(rules)
  const [plan, setPlan] = useState<ApplyPlan | null>(null)
  const apply = useApplyRules(house.id)
  const { message, fields } = useApiErrors(apply.error)
  const set = (i: number, patch: Partial<Draft>) => setDrafts((ds) => ds.map((d, j) => (j === i ? { ...d, ...patch } : d)))
  const clean: PremiseRule[] = drafts.map((d) => ({ ...d, floorFrom: num(d.floorFrom), floorTo: num(d.floorTo), perFloor: num(d.perFloor), start: num(d.start), prefix: d.prefix.trim() }))
  const complete = clean.every((r) => [r.floorFrom, r.floorTo, r.perFloor, r.start].every(Number.isFinite))
  const summary = ruleSummary(clean)
  const parts = premiseTypes.filter((x) => summary[x] > 0).map((x) => `${t(`premise.types.${x}`)}: ${summary[x]}`)
  const overlap = apply.error?.fields.rules === 'overlap'
  const preview = () => apply.mutate({ rules: clean, dryRun: true }, { onSuccess: setPlan })
  const confirm = () =>
    apply.mutate({ rules: clean, dryRun: false }, {
      onSuccess: (p) => {
        setPlan(null)
        notifications.show({ color: 'green', message: t('admin.stock.applied', { create: p.create.length, update: p.update.length, remove: p.remove.length }) })
      },
    })
  return (
    <Card withBorder>
      <Stack gap="sm">
        <div>
          <Title order={3} size="h4">{t('admin.stock.rules')}</Title>
          <Text size="sm" c="dimmed">{t('admin.stock.rulesHint')}</Text>
        </div>
        {drafts.length === 0 && <Text size="sm">{t('admin.stock.noRules')}</Text>}
        {drafts.map((d, i) => (
          <Paper key={i} withBorder p="xs" data-testid="rule-row">
            <Group align="flex-end" gap="xs" wrap="nowrap">
              <SimpleGrid cols={{ base: 2, xs: 3, md: 6 }} spacing="xs" verticalSpacing="xs" style={{ flex: 1, minWidth: 0 }}>
                <NumberInput size="xs" label={t('admin.stock.floorFrom')} value={d.floorFrom} onChange={(v) => set(i, { floorFrom: v })} allowDecimal={false} min={-200} max={200} />
                <NumberInput size="xs" label={t('admin.stock.floorTo')} value={d.floorTo} onChange={(v) => set(i, { floorTo: v })} allowDecimal={false} min={-200} max={200} />
                <NumberInput size="xs" label={t('admin.stock.perFloor')} value={d.perFloor} onChange={(v) => set(i, { perFloor: v })} allowDecimal={false} min={1} max={100} />
                <Select size="xs" label={t('admin.stock.type')} value={d.type} allowDeselect={false} onChange={(v) => v && set(i, { type: v as PremiseType })}
                  data={premiseTypes.map((x) => ({ value: x, label: t(`premise.type.${x}`) }))} />
                <TextInput size="xs" label={t('admin.stock.prefix')} value={d.prefix} onChange={(e) => set(i, { prefix: e.currentTarget.value })} maxLength={8} placeholder="—" />
                <NumberInput size="xs" label={t('admin.stock.start')} value={d.start} onChange={(v) => set(i, { start: v })} allowDecimal={false} min={0} />
              </SimpleGrid>
              <ActionIcon variant="subtle" color="red" aria-label={t('admin.stock.removeRule')} onClick={() => setDrafts((ds) => ds.filter((_, j) => j !== i))} mb={2}>
                <IconTrash size={16} />
              </ActionIcon>
            </Group>
          </Paper>
        ))}
        <Text size="sm" data-testid="rule-summary">
          {parts.length > 0 ? t('admin.stock.summary', { list: parts.join(' · ') }) : t('admin.stock.summaryEmpty')}
        </Text>
        {apply.error && !plan && (
          <Alert color="red" p="xs">
            {overlap ? `${t('validation.overlap')}: ${apply.error?.details.number ?? ''}` : (message ?? fields.rules)}
          </Alert>
        )}
        <Group gap="xs">
          <Button variant="default" size="sm" leftSection={<IconPlus size={16} />} onClick={() => setDrafts((ds) => [...ds, nextRule(ds)])}>
            {t('admin.stock.addRule')}
          </Button>
          <Button size="sm" leftSection={<IconEye size={16} />} onClick={preview} loading={apply.isPending && !plan} disabled={!complete}>
            {t('admin.stock.preview')}
          </Button>
        </Group>
      </Stack>
      <ApplyPreview plan={plan} busy={apply.isPending} error={plan ? apply.error : null} onClose={() => setPlan(null)} onApply={confirm} />
    </Card>
  )
}
