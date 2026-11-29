import { Chip, Group, Input, Stack, TextInput } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import { durationLabel, validDuration } from '../../lib/durations'

/**
 * Picks a duration: the quick choices from the module settings, "forever",
 * or a typed one. value is the duration text ('1d', 'forever').
 */
export function DurationPicker({ quick, value, onChange, error, label }: {
  quick: string[]
  value: string
  onChange: (v: string) => void
  error?: string
  label: string
}) {
  const { t } = useTranslation()
  const chips = [...quick, 'forever']
  const custom = chips.includes(value) ? '' : value
  const badTyped = custom !== '' && !validDuration(custom)
  return (
    <Input.Wrapper label={label} error={error ?? (badTyped ? t('admin.penalties.duration.invalid') : undefined)}>
      <Stack gap="xs" mt={6}>
        <Chip.Group multiple={false} value={chips.includes(value) ? value : null} onChange={(v) => v && onChange(v)}>
          <Group gap="xs">
            {chips.map((c) => (
              <Chip key={c} value={c} size="sm" variant="outline">
                {durationLabel(t, c)}
              </Chip>
            ))}
          </Group>
        </Chip.Group>
        <TextInput size="sm" maw={220} value={custom} placeholder={t('admin.penalties.duration.customPlaceholder')}
          aria-label={t('admin.penalties.duration.custom')} onChange={(e) => onChange(e.currentTarget.value.trim())} />
      </Stack>
    </Input.Wrapper>
  )
}
