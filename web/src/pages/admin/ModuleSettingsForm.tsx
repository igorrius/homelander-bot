import { Alert, Button, Group, MultiSelect, NumberInput, PasswordInput, Select, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useHouses } from '../../api/admin'
import { useChats, useLabels } from '../../api/chats'
import { useDataItems } from '../../api/data'
import { pickText, useSaveModuleSettings, type InstalledModuleView, type SettingField } from '../../api/installedModules'
import { useEntrances } from '../../api/stock'
import type { LocalizedText } from '../../api/types'
import { LocalizedTextInputs } from '../../components/LocalizedTextInputs'
import { useApiErrors } from '../../lib/errors'

type Values = Record<string, unknown>

/** The form's starting values: what is saved, else the default; secrets start empty. */
function initial(v: InstalledModuleView): Values {
  const out: Values = {}
  for (const f of v.manifest.settings.fields ?? []) {
    if (f.type === 'secret') out[f.key] = ''
    else out[f.key] = v.settings[f.key] ?? f.default ?? null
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

function LabelSelect({ common, value, onChange }: PickerProps) {
  const labels = useLabels()
  return <Select {...common} searchable clearable data={(labels.data ?? []).map((l) => ({ value: String(l.id), label: l.name }))} value={idOf(value)} onChange={(v) => onChange(toId(v))} />
}

function LabelsSelect({ common, value, onChange }: PickerProps) {
  const labels = useLabels()
  const ids = Array.isArray(value) ? (value as number[]).map(String) : []
  return <MultiSelect {...common} searchable clearable data={(labels.data ?? []).map((l) => ({ value: String(l.id), label: l.name }))} value={ids} onChange={(v) => onChange(v.map(Number))} />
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
      return <LabelSelect {...picker} />
    case 'labels':
      return <LabelsSelect {...picker} />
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

/** A module's settings as a form drawn from its manifest's schema. */
export function ModuleSettingsForm({ view }: { view: InstalledModuleView }) {
  const { t } = useTranslation()
  const fields = view.manifest.settings.fields ?? []
  const [values, setValues] = useState<Values>(() => initial(view))
  const save = useSaveModuleSettings(view.module.code)
  const { message, fields: errs } = useApiErrors(save.error)
  if (fields.length === 0) return <Text c="dimmed">{t('admin.installed.noSettings')}</Text>
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate({ settings: payload(fields, values) }, {
          onSuccess: (v) => {
            setValues(initial(v))
            notifications.show({ message: t('common.saved'), color: 'green' })
          },
        })
      }}
    >
      <Stack maw={640}>
        {message && <Alert color="red">{message}</Alert>}
        {fields.map((f) => (
          <FieldInput key={f.key} f={f} value={values[f.key]} error={errs[f.key]} secretSet={view.secretsSet.includes(f.key)}
            onChange={(v) => setValues((s) => ({ ...s, [f.key]: v }))} />
        ))}
        <Group>
          <Button type="submit" loading={save.isPending}>{t('common.save')}</Button>
        </Group>
      </Stack>
    </form>
  )
}
