import { Select } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useUsers } from '../../../api/admin'
import { useOwners, type Owner } from '../../../api/property'
import { fullName } from '../../../lib/format'

/** An owner party picked by searching their name (20 at a time); `known` keeps the current one listed. */
export function OwnerSelect({ value, onChange, known = [], label, error, limitTo }: {
  value: number | null
  onChange(id: number | null): void
  known?: Owner[]
  label: string
  error?: string
  /** Only these owners (a power of attorney comes from an owner of the premise). */
  limitTo?: Owner[]
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [q] = useDebouncedValue(search, 250)
  const found = useOwners(q, 1)
  const list = limitTo ?? [...known, ...(found.data?.items ?? []).filter((o) => !known.some((k) => k.id === o.id))]
  return (
    <Select label={label} placeholder={t('admin.property.pickOwner')} searchable={!limitTo} required error={error}
      data={list.map((o) => ({ value: String(o.id), label: o.name }))} value={value === null ? null : String(value)}
      onChange={(v) => onChange(v ? Number(v) : null)} onSearchChange={limitTo ? undefined : setSearch}
      nothingFoundMessage={t('admin.property.noResults')} comboboxProps={{ withinPortal: true }} />
  )
}

/** A user picked by searching their name or phone (10 at a time). */
export function UserSelect({ value, onChange, label, current, hideLabel = false }: {
  value: number | null
  onChange(id: number | null): void
  label: string
  /** The label for screen readers only, with a search placeholder. */
  hideLabel?: boolean
  /** The current user's name, listed before any search. */
  current?: { id: number; name: string } | null
}) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const [q] = useDebouncedValue(search, 250)
  const users = useUsers({ q, pageSize: 10 })
  const data = (users.data?.items ?? []).map((u) => ({ value: String(u.id), label: `${fullName(u)} · ${u.phone}` }))
  if (current && !data.some((d) => d.value === String(current.id))) data.unshift({ value: String(current.id), label: current.name })
  return (
    <Select label={hideLabel ? undefined : label} aria-label={label} placeholder={hideLabel ? t('admin.property.searchUser') : undefined}
      searchable clearable data={data} value={value === null ? null : String(value)}
      onChange={(v) => onChange(v ? Number(v) : null)} onSearchChange={setSearch} filter={({ options }) => options}
      nothingFoundMessage={t('admin.property.noResults')} comboboxProps={{ withinPortal: true }} />
  )
}
