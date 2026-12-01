import { Group, Input, NumberInput, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'

/** Two whole numbers, "num / den", with the share's limits. */
export function ShareInput({ num, den, onNum, onDen, error, label, description }: {
  num: number | string; den: number | string; onNum(v: number | string): void; onDen(v: number | string): void; error?: string
  label?: string; description?: string
}) {
  const { t } = useTranslation()
  return (
    <Input.Wrapper label={label ?? t('admin.property.share')} description={description} required error={error}>
      <Group gap="xs" wrap="nowrap" align="center">
        <NumberInput aria-label={`${t('admin.property.share')} 1`} value={num} onChange={onNum} min={1} max={10000} allowDecimal={false}
          allowNegative={false} hideControls w={90} error={!!error} />
        <Text size="lg" c="dimmed">/</Text>
        <NumberInput aria-label={`${t('admin.property.share')} 2`} value={den} onChange={onDen} min={1} max={10000} allowDecimal={false}
          allowNegative={false} hideControls w={90} error={!!error} />
      </Group>
    </Input.Wrapper>
  )
}
