import { Loader, Select } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import type { PremiseHit } from '../api/types'
import { premisePlace } from '../lib/premises'

/**
 * A premise by its number, typed: the server is asked for what was typed (at
 * least one character) and answers at most 20 matches with house, number and
 * type. The chosen premise stays shown while the person keeps typing.
 */
export function PremisePicker({ label, description, placeholder, value, initial, onChange, search, error, w }: {
  label: string
  description?: string
  placeholder?: string
  value: number | null
  /** The premise already chosen (when editing), so its label shows before any search. */
  initial?: PremiseHit
  onChange(id: number | null, hit: PremiseHit | null): void
  search(q: string): Promise<PremiseHit[]>
  error?: string
  w?: number | string
}) {
  const { t } = useTranslation()
  const [typed, setTyped] = useState('')
  const [chosen, setChosen] = useState<PremiseHit | null>(initial ?? null)
  const [q] = useDebouncedValue(typed.trim(), 250)
  const found = useQuery({ queryKey: ['premise-search', search, q], queryFn: () => search(q), enabled: q !== '', staleTime: 30_000 })
  const hits = [...(chosen ? [chosen] : []), ...(found.data ?? []).filter((h) => h.id !== chosen?.id)]
  const data = hits.map((h) => ({ value: String(h.id), label: premisePlace(t, h) }))
  // While the field shows the chosen label, it is not a search.
  const searching = q !== '' && (!chosen || typed !== premisePlace(t, chosen))
  return (
    <Select label={label} description={description} placeholder={placeholder} searchable value={value === null ? null : String(value)}
      data={data} searchValue={typed} onSearchChange={setTyped} filter={({ options }) => options} error={error} w={w}
      nothingFoundMessage={searching && !found.isFetching ? t('register.noApartment') : undefined}
      rightSection={found.isFetching ? <Loader size="xs" /> : undefined}
      onChange={(v) => {
        const hit = hits.find((h) => String(h.id) === v) ?? null
        setChosen(hit)
        onChange(hit ? hit.id : null, hit)
      }}
      allowDeselect={false} />
  )
}
