import { NumberInput, type NumberInputProps } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

const parse = (raw: number | string): number | '' => {
  const n = typeof raw === 'number' ? raw : Number.parseFloat(raw)
  return Number.isFinite(n) ? n : ''
}

/**
 * A quantity or an amount with decimals, as a number or ''. Both "." and "," separate the decimals. Half-typed text
 * ("2.") stays in the field: dropping it would turn "2.5" into "5".
 */
export function DecimalInput({ value, onChange, ...props }: Omit<NumberInputProps, 'value' | 'onChange'> & { value: number | ''; onChange(v: number | ''): void }) {
  const { i18n } = useTranslation()
  const [raw, setRaw] = useState<number | string>(value)
  return (
    <NumberInput min={0} decimalScale={2} thousandSeparator=" " allowedDecimalSeparators={['.', ',']}
      decimalSeparator={(1.5).toLocaleString(i18n.language).charAt(1)} {...props} value={parse(raw) === value ? raw : value}
      onChange={(v) => {
        setRaw(v)
        onChange(parse(v))
      }} />
  )
}
