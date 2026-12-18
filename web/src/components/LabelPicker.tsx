import { MultiSelect, Select, Stack, Text, type ComboboxItem, type ComboboxLikeRenderOptionInput } from '@mantine/core'
import type { CSSProperties, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { useChats, useLabels } from '../api/chats'
import type { Chat, Label } from '../api/types'
import { keptLabel, reachesSomeone } from '../lib/chats'

/**
 * The one way to choose labels: LabelSelect for one, LabelMultiSelect for several. A message sent to a label reaches
 * every accepted chat and topic carrying it and, privately, every person with it; the list says how many of each a
 * label reaches when the admin's chat list is at hand.
 */

/** A label to offer: the admin list's labels, or just id and name where the user is not an admin (projects). */
export type LabelOption = Pick<Label, 'id' | 'name'> & Partial<Pick<Label, 'description' | 'targets' | 'users' | 'statusId' | 'roleId'>>

interface PickerBase {
  label?: ReactNode
  description?: ReactNode
  placeholder?: string
  error?: ReactNode
  disabled?: boolean
  required?: boolean
  name?: string
  style?: CSSProperties
  maw?: number | string
  'data-testid'?: string
  /** The labels to offer; by default the admin panel's list. */
  labels?: LabelOption[]
  /** Offer only labels that reach someone now (a chosen one stays, so it can be removed). Admin list only. */
  reaching?: boolean
  /**
   * Offer only labels whose people an admin hangs by hand, not those kept for a role or a residency status (a chosen
   * one stays, so it can be removed): for backups and the system's notices, which whoever gives the role or changes
   * the residency must not steer.
   */
  ordinary?: boolean
}

export interface LabelMultiSelectProps extends PickerBase {
  value: number[]
  onChange(ids: number[]): void
}

export interface LabelSelectProps extends PickerBase {
  value: number | null
  onChange(id: number | null): void
  /** Whether the choice can be emptied (default true). */
  clearable?: boolean
}

interface Reach {
  chats: number
  people: number
}

function reachOf(l: LabelOption, chats: Chat[]): Reach | null {
  if (!l.targets || !l.users) return null
  let n = 0
  for (const tg of l.targets) {
    if (tg.type === 'chat' && chats.some((c) => c.id === tg.id && c.state === 'accepted' && !c.muted)) n++
    if (tg.type === 'chat_topic' && chats.some((c) => c.state === 'accepted' && !c.muted && c.topics.some((tp) => tp.id === tg.id && !tp.gone))) n++
  }
  return { chats: n, people: l.users.filter((u) => u.reachable).length }
}

/** The labels to offer and what each reaches; given labels are used as they are, without asking the admin API. */
function useOptions(given: LabelOption[] | undefined, reaching: boolean, chosen: number[], ordinary = false) {
  const admin = given === undefined
  const labels = useLabels(admin)
  const all: LabelOption[] = given ?? labels.data ?? []
  // Given admin labels (with targets) still get their reach; a non-admin's labels never ask for chats.
  const chats = useChats(admin || all.some((l) => l.targets !== undefined))
  const chatList = chats.data
  const allowed = ordinary ? all.filter((l) => !keptLabel(l) || chosen.includes(l.id)) : all
  const offered = reaching && chatList ? allowed.filter((l) => !l.targets || reachesSomeone(l as Label, chatList) || chosen.includes(l.id)) : allowed
  const reach = new Map<string, Reach | null>()
  for (const l of offered) reach.set(String(l.id), chatList ? reachOf(l, chatList) : null)
  const data: ComboboxItem[] = offered.map((l) => ({ value: String(l.id), label: l.name }))
  // A chosen label that is gone (deleted) still shows by its id until it is removed.
  for (const id of chosen) if (!data.some((d) => d.value === String(id))) data.push({ value: String(id), label: `#${id}` })
  const descriptions = new Map(offered.map((l) => [String(l.id), l.description ?? '']))
  return { data, reach, descriptions, loading: admin && labels.isPending }
}

function useRenderOption(reach: Map<string, Reach | null>, descriptions: Map<string, string>) {
  const { t } = useTranslation()
  return ({ option }: ComboboxLikeRenderOptionInput<ComboboxItem>) => {
    const r = reach.get(option.value)
    const desc = descriptions.get(option.value)
    // The option's name stays the label's own; what it reaches is shown under it.
    return (
      <Stack gap={0}>
        <Text size="sm">{option.label}</Text>
        {r && (
          <Text size="xs" c={r.chats + r.people === 0 ? 'orange' : 'dimmed'} aria-hidden>
            {r.chats + r.people === 0 ? t('labelPicker.nobody') : t('labelPicker.reach', { chats: r.chats, people: r.people })}
          </Text>
        )}
        {desc && <Text size="xs" c="dimmed" lineClamp={1} aria-hidden>{desc}</Text>}
      </Stack>
    )
  }
}

function common(p: PickerBase) {
  return {
    label: p.label, description: p.description, placeholder: p.placeholder, error: p.error, disabled: p.disabled,
    required: p.required, name: p.name, style: p.style, maw: p.maw, 'data-testid': p['data-testid'],
    searchable: true, comboboxProps: { withinPortal: true },
  }
}

/** Several labels. */
export function LabelMultiSelect(p: LabelMultiSelectProps) {
  const { t } = useTranslation()
  const o = useOptions(p.labels, !!p.reaching, p.value, p.ordinary)
  const renderOption = useRenderOption(o.reach, o.descriptions)
  return (
    <MultiSelect {...common(p)} clearable={!p.disabled} data={o.data} value={p.value.map(String)} renderOption={renderOption}
      nothingFoundMessage={o.data.length === 0 ? t('labelPicker.none') : t('labelPicker.nothingFound')}
      onChange={(v) => p.onChange(v.map(Number))} />
  )
}

/** One label, or none when clearable. */
export function LabelSelect(p: LabelSelectProps) {
  const { t } = useTranslation()
  const o = useOptions(p.labels, !!p.reaching, p.value === null ? [] : [p.value], p.ordinary)
  const renderOption = useRenderOption(o.reach, o.descriptions)
  const clearable = p.clearable ?? true
  return (
    <Select {...common(p)} clearable={clearable && !p.disabled} allowDeselect={clearable} data={o.data}
      value={p.value === null ? null : String(p.value)} renderOption={renderOption}
      nothingFoundMessage={o.data.length === 0 ? t('labelPicker.none') : t('labelPicker.nothingFound')}
      onChange={(v) => p.onChange(v === null ? null : Number(v))} />
  )
}
