import { Chip, Group, Input, Stack, TextInput } from '@mantine/core'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'

/** A duration as the bot and the API read it: 30m, 2h, 7d; at least 5 minutes. */
export const durationPattern = /^(\d+)([mhd])$/

/** Whether a typed duration is one the server accepts (forever aside). */
export function validDuration(s: string): boolean {
  const m = durationPattern.exec(s.trim())
  if (!m) return false
  const minutes = Number(m[1]) * { m: 1, h: 60, d: 1440 }[m[2] as 'm' | 'h' | 'd']
  return minutes >= 5
}

/** A duration for people: "1 год", "7 д", or the text as typed when it is not one. */
export function durationLabel(t: TFunction, s: string): string {
  if (s === 'forever') return t('admin.penalties.forever')
  const m = durationPattern.exec(s)
  return m ? t(`admin.penalties.duration.unit.${m[2]}`, { n: Number(m[1]) }) : s
}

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
