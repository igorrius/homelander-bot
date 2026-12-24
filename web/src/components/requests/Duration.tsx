import { Group, NumberInput, Select } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { splitMinutes, units, type Unit } from '../../lib/deadlines'

/** A length of time as a number and a unit; days are left out where a working day is meant. */
export function Duration({ label, minutes, onChange, days = true, error, testId }: {
  label: string; minutes: number; onChange(min: number): void; days?: boolean; error?: string; testId?: string
}) {
  const { t } = useTranslation()
  const [unit, setUnit] = useState<Unit>(() => splitMinutes(minutes, days).unit)
  const u: Unit = unit === 'd' && !days ? 'h' : unit
  return (
    <Group gap={6} align="flex-end" wrap="nowrap">
      <NumberInput label={label} styles={{ label: { whiteSpace: 'nowrap' } }} value={minutes / units[u]} min={0} decimalScale={2} w={110} error={error} data-testid={testId}
        onChange={(n) => onChange(Math.round(Number(n || 0) * units[u]))} />
      <Select aria-label={t('requests.deadlines.unit')} value={u} allowDeselect={false} w={110} mb={error ? 20 : 0}
        data={(['m', 'h', ...(days ? ['d'] : [])] as Unit[]).map((x) => ({ value: x, label: t(`requests.deadlines.units.${x}`) }))}
        onChange={(x) => { if (x) { setUnit(x as Unit); onChange(Math.round((minutes / units[u]) * units[x as Unit])) } }} />
    </Group>
  )
}
