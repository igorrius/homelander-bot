import { ActionIcon, Button, Group, NumberInput, SimpleGrid, Stack, Text } from '@mantine/core'
import { IconPlus, IconTrash } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'

/** An exception as typed: '' while a field is empty (entrance '' for a rule without entrances). */
export interface ExceptionDraft {
  entrance: number | string
  floor: number | string
  count: number | string
}

/**
 * A rule's exceptions, "entrance · floor · N premises" (N may be 0), as rows of small inputs under
 * the rule. The entrance input shows only when the rule numbers entrances.
 */
export function RuleExceptions({ value, onChange, withEntrances, defaults, errors = {} }: {
  value: ExceptionDraft[]
  onChange(v: ExceptionDraft[]): void
  withEntrances: boolean
  /** A new exception: the rule's first entrance and floor, one premise fewer. */
  defaults: ExceptionDraft
  /** What is wrong with an exception, by index, already translated. */
  errors?: Record<number, string>
}) {
  const { t } = useTranslation()
  const set = (i: number, patch: Partial<ExceptionDraft>) => onChange(value.map((x, j) => (j === i ? { ...x, ...patch } : x)))
  return (
    <Stack gap={6}>
      {value.length > 0 && (
        <div>
          <Text size="sm" fw={600}>{t('admin.stock.exceptions')}</Text>
          <Text size="xs" c="dimmed">{t('admin.stock.exceptionsHint')}</Text>
        </div>
      )}
      {value.map((x, i) => (
        <div key={i}>
        <Group align="flex-end" gap="xs" wrap="nowrap" data-testid="rule-exception" data-invalid={errors[i] ? 'true' : undefined}>
          <SimpleGrid cols={withEntrances ? 3 : 2} spacing="xs" style={{ flex: 1, minWidth: 0 }} maw={withEntrances ? 330 : 220}>
            {withEntrances && (
              <NumberInput size="xs" label={i === 0 ? t('admin.stock.entrance') : undefined} aria-label={t('admin.stock.entrance')} value={x.entrance} onChange={(v) => set(i, { entrance: v })}
                allowDecimal={false} allowNegative={false} min={1} max={50} error={!!errors[i]} />
            )}
            <NumberInput size="xs" label={i === 0 ? t('admin.stock.floor') : undefined} aria-label={t('admin.stock.floor')} value={x.floor} onChange={(v) => set(i, { floor: v })} allowDecimal={false} min={-200} max={200} error={!!errors[i]} />
            <NumberInput size="xs" label={i === 0 ? t('admin.stock.exceptionCount') : undefined} aria-label={t('admin.stock.exceptionCount')} value={x.count} onChange={(v) => set(i, { count: v })}
              allowDecimal={false} allowNegative={false} min={0} max={100} error={!!errors[i]} />
          </SimpleGrid>
          <ActionIcon variant="subtle" color="red" aria-label={t('admin.stock.removeException')} mb={2}
            onClick={() => onChange(value.filter((_, j) => j !== i))}>
            <IconTrash size={16} />
          </ActionIcon>
        </Group>
        {errors[i] && <Text size="xs" c="red" mt={2} role="alert">{errors[i]}</Text>}
        </div>
      ))}
      <div>
        <Button variant="subtle" size="compact-xs" leftSection={<IconPlus size={14} />} onClick={() => onChange([...value, defaults])}>
          {t('admin.stock.addException')}
        </Button>
      </div>
    </Stack>
  )
}
