import { Alert, Button, Checkbox, ColorInput, Group, MultiSelect, NumberInput, PasswordInput, SegmentedControl, Select, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useHouses } from '../../api/admin'
import { useChats } from '../../api/chats'
import { useDataItems } from '../../api/data'
import { pickText, useSaveModuleSettings, type InstalledModuleView, type SettingField } from '../../api/installedModules'
import { useEntrances } from '../../api/stock'
import type { LocalizedText } from '../../api/types'
import { LabelMultiSelect, LabelSelect } from '../../components/LabelPicker'
import { LocalizedTextInputs } from '../../components/LocalizedTextInputs'
import type { ApiError } from '../../api/client'
import { useApiErrors } from '../../lib/errors'

type Values = Record<string, unknown>

/** The form's starting values: what is saved, else the default; secrets start empty. */
function initial(fields: SettingField[], saved: Record<string, unknown>): Values {
  const out: Values = {}
  for (const f of fields) {
    if (f.type === 'secret') out[f.key] = ''
    else out[f.key] = saved[f.key] ?? f.default ?? null
  }
  return out
}

/** What is sent: empty inputs are left out (the default applies, a secret keeps its value). */
function payload(fields: SettingField[], values: Values): Values {
  const out: Values = {}
  for (const f of fields) {
    let x = values[f.key]
    if (f.type === 'localized_text' && x && typeof x === 'object') {
      const m = Object.fromEntries(Object.entries(x as LocalizedText).filter(([, s]) => (s ?? '').trim() !== ''))
      x = Object.keys(m).length ? m : null
    }
    if (f.type === 'period' && x && typeof x === 'object' && !(x as Period).mode) x = null
    if (f.type === 'time_range' && x && typeof x === 'object') {
      const r = x as { from?: string; to?: string }
      x = r.from || r.to ? r : null
    }
    if (x === null || x === undefined || x === '' || (Array.isArray(x) && x.length === 0)) continue
    out[f.key] = x
  }
  return out
}

type PickerProps = { common: { label: string; description?: string; error?: string; required?: boolean }; value: unknown; onChange(v: unknown): void }
const idOf = (v: unknown) => (typeof v === 'number' ? String(v) : null)
const toId = (v: string | null) => (v ? Number(v) : null)

/** Destinations: every accepted chat, and each forum topic of one. */
function DestinationSelect({ common, value, onChange }: PickerProps) {
  const { t } = useTranslation()
  const chats = useChats()
  const data: { value: string; label: string }[] = []
  for (const c of chats.data ?? []) {
    if (c.state !== 'accepted') continue
    data.push({ value: `chat:${c.id}`, label: c.title })
    for (const tp of c.topics) {
      if (!tp.gone) data.push({ value: `chat:${c.id}:${tp.id}`, label: `${c.title} / ${tp.title || t('admin.installed.topic', { id: tp.id })}` })
    }
  }
  return <Select {...common} searchable clearable data={data} value={typeof value === 'string' ? value : null} onChange={onChange} nothingFoundMessage={t('admin.installed.noChats')} />
}

function LabelSetting({ common, value, onChange }: PickerProps) {
  return <LabelSelect {...common} value={typeof value === 'number' ? value : null} onChange={onChange} />
}

function LabelsSetting({ common, value, onChange }: PickerProps) {
  return <LabelMultiSelect {...common} value={Array.isArray(value) ? (value as number[]) : []} onChange={onChange} />
}

function DataKeySelect({ common, value, onChange }: PickerProps) {
  const items = useDataItems()
  return <Select {...common} searchable clearable data={(items.data ?? []).map((d) => d.key)} value={typeof value === 'string' ? value : null} onChange={onChange} />
}

function HouseSelect({ common, value, onChange }: PickerProps) {
  const houses = useHouses()
  return <Select {...common} searchable clearable data={(houses.data ?? []).map((h) => ({ value: String(h.id), label: h.name }))} value={idOf(value)} onChange={(v) => onChange(toId(v))} />
}

function EntranceSelect({ common, value, onChange }: PickerProps) {
  const { t } = useTranslation()
  const entrances = useEntrances()
  return (
    <Select {...common} searchable clearable value={idOf(value)} onChange={(v) => onChange(toId(v))}
      data={(entrances.data ?? []).map((e) => ({ value: String(e.id), label: `${e.houseName ?? ''} · ${e.name || t('admin.installed.entrance', { n: e.number })}` }))} />
  )
}

type Period = { mode?: 'off' | 'on' | 'dates'; from?: string; to?: string; yearly?: boolean }

/** A period: off, on, or between two dates (every year: by day and month, may wrap over the new year). */
function PeriodInput({ common, value, onChange }: PickerProps & { value: Period | null }) {
  const { t } = useTranslation()
  const p: Period = value ?? {}
  // Every year the dates are "MM-DD"; a date input works with a full date, so a fixed year stands in.
  const toInput = (d?: string) => (d ? (p.yearly ? `2000-${d}` : d) : '')
  const fromInput = (d: string, yearly = p.yearly) => (d ? (yearly ? d.slice(5) : d) : undefined)
  const setYearly = (yearly: boolean) => onChange({ ...p, yearly, from: fromInput(toInput(p.from), yearly), to: fromInput(toInput(p.to), yearly) })
  return (
    <Stack gap={6} align="flex-start">
      <Text size="sm" fw={500}>{common.label}</Text>
      {common.description && <Text size="xs" c="dimmed">{common.description}</Text>}
      <SegmentedControl value={p.mode ?? ''} onChange={(mode) => onChange({ ...p, mode })} aria-label={common.label}
        data={[
          { value: 'off', label: t('admin.settings.period.off') },
          { value: 'on', label: t('admin.settings.period.on') },
          { value: 'dates', label: t('admin.settings.period.dates') },
        ]} />
      {p.mode === 'dates' && (
        <>
          <Group grow align="flex-start">
            <TextInput label={t('admin.installed.from')} type="date" value={toInput(p.from)} onChange={(e) => onChange({ ...p, from: fromInput(e.currentTarget.value) })} />
            <TextInput label={t('admin.installed.to')} type="date" value={toInput(p.to)} onChange={(e) => onChange({ ...p, to: fromInput(e.currentTarget.value) })} />
          </Group>
          <Checkbox label={t('admin.settings.period.yearly')} checked={p.yearly === true} onChange={(e) => setYearly(e.currentTarget.checked)} />
        </>
      )}
      {common.error && <Text size="xs" c="red">{common.error}</Text>}
    </Stack>
  )
}

function FieldInput({ f, value, onChange, error, secretSet }: { f: SettingField; value: unknown; onChange(v: unknown): void; error?: string; secretSet: boolean }) {
  const { t, i18n } = useTranslation()
  const label = pickText(f.label, i18n.language) || f.key
  const description = pickText(f.help, i18n.language) || undefined
  const common = { label, description, error, required: f.required }
  const str = typeof value === 'string' ? value : ''
  const picker = { common, value, onChange }
  switch (f.type) {
    case 'textarea':
    case 'template':
      return (
        <Textarea {...common} autosize minRows={3} value={str} onChange={(e) => onChange(e.currentTarget.value)}
          description={f.vars?.length ? `${description ?? ''} ${t('admin.installed.vars', { vars: f.vars.map((v) => `{{${v}}}`).join(', ') })}`.trim() : description} />
      )
    case 'localized_text':
      return <LocalizedTextInputs label={label} value={(value as LocalizedText | null) ?? {}} onChange={onChange} error={error} />
    case 'number':
      return <NumberInput {...common} min={f.min} max={f.max} value={typeof value === 'number' ? value : ''} onChange={(v) => onChange(v === '' ? null : Number(v))} />
    case 'bool':
      return <Switch label={label} description={description} error={error} checked={value === true} onChange={(e) => onChange(e.currentTarget.checked)} />
    case 'select':
      return <Select {...common} clearable data={(f.options ?? []).map((o) => ({ value: o.value, label: pickText(o.label, i18n.language) || o.value }))} value={str || null} onChange={onChange} />
    case 'multiselect':
      return <MultiSelect {...common} data={(f.options ?? []).map((o) => ({ value: o.value, label: pickText(o.label, i18n.language) || o.value }))} value={Array.isArray(value) ? (value as string[]) : []} onChange={onChange} />
    case 'time':
      return <TextInput {...common} type="time" value={str} onChange={(e) => onChange(e.currentTarget.value)} />
    case 'time_range': {
      const r = (value as { from?: string; to?: string } | null) ?? {}
      return (
        <Group grow align="flex-start">
          <TextInput label={`${label}: ${t('admin.installed.from')}`} description={description} error={error} required={f.required} type="time" value={r.from ?? ''} onChange={(e) => onChange({ ...r, from: e.currentTarget.value })} />
          <TextInput label={t('admin.installed.to')} type="time" value={r.to ?? ''} onChange={(e) => onChange({ ...r, to: e.currentTarget.value })} />
        </Group>
      )
    }
    case 'date':
      return <TextInput {...common} type="date" value={str} onChange={(e) => onChange(e.currentTarget.value || null)} />
    case 'color':
      return <ColorInput {...common} format="hex" value={str} onChange={(v) => onChange(v || null)} />
    case 'period':
      return <PeriodInput common={common} value={value as Period | null} onChange={onChange} />
    case 'schedule':
      return <TextInput {...common} ff="monospace" placeholder="0 8 * * 1-5" description={description ?? t('admin.installed.cron')} value={str} onChange={(e) => onChange(e.currentTarget.value)} />
    case 'secret':
      return (
        <PasswordInput {...common} autoComplete="new-password" value={str} onChange={(e) => onChange(e.currentTarget.value)}
          placeholder={secretSet ? t('admin.installed.secretSet') : undefined} description={description ?? (secretSet ? t('admin.installed.secretKeep') : undefined)} />
      )
    case 'destination':
      return <DestinationSelect {...picker} />
    case 'label':
      return <LabelSetting {...picker} />
    case 'labels':
      return <LabelsSetting {...picker} />
    case 'access':
      return <LabelsSetting {...picker} common={{ ...common, description: [description, t('admin.installed.accessHint')].filter(Boolean).join(' ') }} />
    case 'data_key':
      return <DataKeySelect {...picker} />
    case 'house':
      return <HouseSelect {...picker} />
    case 'entrance':
      return <EntranceSelect {...picker} />
    default:
      return <TextInput {...common} value={str} onChange={(e) => onChange(e.currentTarget.value)} />
  }
}

export interface SettingsFormProps {
  fields: SettingField[]
  /** The saved values (secrets never come back). */
  saved: Record<string, unknown>
  secretsSet?: string[]
  pending: boolean
  error: ApiError | null
  /** Saves what the form sends; onDone gets the values saved. */
  onSave(values: Values, onDone: (saved: Record<string, unknown>) => void): void
}

/** Settings as a form drawn from a schema: a module's, or the site's own. */
export function SettingsForm({ fields, saved, secretsSet = [], pending, error, onSave }: SettingsFormProps) {
  const { t } = useTranslation()
  const [values, setValues] = useState<Values>(() => initial(fields, saved))
  const { message, fields: errs } = useApiErrors(error)
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        onSave(payload(fields, values), (next) => {
          setValues(initial(fields, next))
          notifications.show({ message: t('common.saved'), color: 'green' })
        })
      }}
    >
      <Stack maw={640}>
        {message && <Alert color="red">{message}</Alert>}
        {fields.map((f) => (
          <FieldInput key={f.key} f={f} value={values[f.key]} error={errs[f.key]} secretSet={secretsSet.includes(f.key)}
            onChange={(v) => setValues((s) => ({ ...s, [f.key]: v }))} />
        ))}
        <Group>
          <Button type="submit" loading={pending}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/** A module's settings as a form drawn from its manifest's schema. */
export function ModuleSettingsForm({ view }: { view: InstalledModuleView }) {
  const { t } = useTranslation()
  const fields = view.manifest.settings.fields ?? []
  const save = useSaveModuleSettings(view.module.code)
  if (fields.length === 0) return <Text c="dimmed">{t('admin.installed.noSettings')}</Text>
  return (
    <SettingsForm fields={fields} saved={view.settings} secretsSet={view.secretsSet} pending={save.isPending} error={save.error}
      onSave={(settings, done) => save.mutate({ settings }, { onSuccess: (v) => done(v.settings) })} />
  )
}
