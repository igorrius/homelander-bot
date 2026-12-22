import { ActionIcon, Alert, Button, Card, Checkbox, ColorInput, Group, MultiSelect, NumberInput, PasswordInput, SegmentedControl, Select, Stack, Switch, Text, Textarea, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { useContext, useState } from 'react'
import { IconPlus, IconTrash } from '@tabler/icons-react'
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
import { FormFilesContext, initial, payload, PeopleContext, type FormFileRef, type Period, type Values } from './settingsValues'
import { FilesPicker } from '../../components/FilesPicker'
import { acceptFor, type FileKind } from '../../lib/files'

type PickerProps = { common: { label: string; description?: string; error?: string; required?: boolean }; value: unknown; onChange(v: unknown): void }
const idOf = (v: unknown) => (typeof v === 'number' ? String(v) : null)
const toId = (v: string | null) => (v ? Number(v) : null)

/** A form's files field (#499): photos or PDFs uploaded at once; the module gets their ids. */
function FilesField({ f, common, value, onChange }: PickerProps & { f: SettingField }) {
  const { t } = useTranslation()
  const ctx = useContext(FormFilesContext)
  const [files, setFiles] = useState<FormFileRef[]>(() =>
    (Array.isArray(value) ? (value as number[]) : []).map((id) => ctx.known[String(id)] ?? { id, name: `#${id}`, kind: 'image', type: '', size: 0 }))
  const max = f.max ?? 10
  const kinds: FileKind[] = f.accept?.length ? f.accept : ['image', 'pdf']
  const upload = ctx.upload
  return (
    <Stack gap={4}>
      <Text size="sm" fw={500}>{common.label}{common.required && <Text span c="red"> *</Text>}</Text>
      {common.description && <Text size="xs" c="dimmed">{common.description}</Text>}
      {upload ? (
        <FilesPicker files={files.map((x) => ({ ...x, contentType: x.type }))} max={max} accept={acceptFor(kinds)} error={common.error}
          label={t('modulePage.attach')} hint={t('modulePage.attachHint', { max, kinds: kinds.map((k) => t(`modulePage.kind.${k}`)).join(', ') })}
          upload={(file) => upload(f.key, file).then((r) => ({ ...r, contentType: r.type }))}
          onChange={(next) => {
            const refs = next.map((r): FormFileRef => ({ id: r.id, name: r.name, kind: r.kind, type: r.type, size: r.size, url: r.url }))
            setFiles(refs)
            onChange(refs.map((r) => r.id))
          }} />
      ) : (
        <Text size="sm" c="dimmed">{t('modulePage.noUpload')}</Text>
      )}
    </Stack>
  )
}

/** The places a destination may name: every accepted chat, and each forum topic of one. */
function useDestinations() {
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
  return data
}

function DestinationSelect({ common, value, onChange }: PickerProps) {
  const { t } = useTranslation()
  const data = useDestinations()
  return <Select {...common} searchable clearable data={data} value={typeof value === 'string' ? value : null} onChange={onChange} nothingFoundMessage={t('admin.installed.noChats')} />
}

function DestinationsSelect({ common, value, onChange }: PickerProps) {
  const { t } = useTranslation()
  const data = useDestinations()
  return <MultiSelect {...common} searchable clearable data={data} value={Array.isArray(value) ? (value as string[]) : []} onChange={onChange} nothingFoundMessage={t('admin.installed.noChats')} />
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

/** A person: one of the holders of the field's module permission. */
function PersonSelect({ f, common, value, onChange }: PickerProps & { f: SettingField }) {
  const people = useContext(PeopleContext)[f.permission ?? ''] ?? []
  return (
    <Select {...common} clearable searchable data={people.map((p) => ({ value: String(p.id), label: p.name }))}
      value={idOf(value)} onChange={(v) => onChange(toId(v))} nothingFoundMessage="—" />
  )
}

/** A list: rows of the field's sub-fields, added and removed by the person within min and max. */
function ListInput({ f, common, value, onChange, error }: PickerProps & { f: SettingField; error?: string }) {
  const { t } = useTranslation()
  const rows = Array.isArray(value) ? (value as Values[]) : []
  const sub = f.fields ?? []
  const max = f.max ?? 100
  const set = (i: number, row: Values) => onChange(rows.map((r, j) => (j === i ? row : r)))
  return (
    <Stack gap={6}>
      <Text size="sm" fw={500}>{common.label}{common.required && <Text span c="red"> *</Text>}</Text>
      {common.description && <Text size="xs" c="dimmed">{common.description}</Text>}
      {rows.map((row, i) => (
        <Card key={i} withBorder padding="sm" data-testid="list-row">
          <Group align="flex-start" wrap="nowrap" gap="xs">
            <Stack gap="xs" style={{ flex: 1 }}>
              {sub.map((c) => (
                <FieldInput key={c.key} f={c} value={row?.[c.key]} secretSet={false} onChange={(v) => set(i, { ...row, [c.key]: v })} />
              ))}
            </Stack>
            <ActionIcon variant="subtle" color="red" aria-label={t('admin.settings.list.remove')} onClick={() => onChange(rows.filter((_, j) => j !== i))}>
              <IconTrash size={16} />
            </ActionIcon>
          </Group>
        </Card>
      ))}
      {rows.length < max && (
        <Button variant="light" size="xs" w="fit-content" leftSection={<IconPlus size={14} />}
          onClick={() => onChange([...rows, initial(sub, {})])}>
          {t('admin.settings.list.add')}
        </Button>
      )}
      {error && <Text size="xs" c="red">{error}</Text>}
    </Stack>
  )
}

export function FieldInput({ f, value, onChange, error, secretSet }: { f: SettingField; value: unknown; onChange(v: unknown): void; error?: string; secretSet: boolean }) {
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
    case 'datetime':
      return <TextInput {...common} type="datetime-local" value={str} onChange={(e) => onChange(e.currentTarget.value.slice(0, 16) || null)} />
    case 'person':
      return <PersonSelect f={f} {...picker} />
    case 'files':
      return <FilesField f={f} {...picker} />
    case 'list':
      return <ListInput f={f} {...picker} error={error} />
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
    case 'destinations':
      return <DestinationsSelect {...picker} />
    case 'label':
      return <LabelSetting {...picker} />
    case 'labels':
      return <LabelsSetting {...picker} />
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
  /** Who person fields may name. */
  people?: Record<string, { id: number; name: string }[]>
  /** The saved values (secrets never come back). */
  saved: Record<string, unknown>
  secretsSet?: string[]
  pending: boolean
  error: ApiError | null
  /** Saves what the form sends; onDone gets the values saved. */
  onSave(values: Values, onDone: (saved: Record<string, unknown>) => void): void
}

/** Settings as a form drawn from a schema: a module's, or the site's own. */
export function SettingsForm({ fields, people = {}, saved, secretsSet = [], pending, error, onSave }: SettingsFormProps) {
  const { t } = useTranslation()
  const [values, setValues] = useState<Values>(() => initial(fields, saved))
  const { message, fields: errs } = useApiErrors(error)
  return (
    <PeopleContext.Provider value={people}>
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
    </PeopleContext.Provider>
  )
}

/** A module's settings as a form drawn from its manifest's schema. */
export function ModuleSettingsForm({ view }: { view: InstalledModuleView }) {
  const { t } = useTranslation()
  const fields = view.manifest.settings.fields ?? []
  const save = useSaveModuleSettings(view.module.code)
  if (fields.length === 0) return <Text c="dimmed">{t('admin.installed.noSettings')}</Text>
  return (
    <SettingsForm fields={fields} people={view.people} saved={view.settings} secretsSet={view.secretsSet} pending={save.isPending} error={save.error}
      onSave={(settings, done) => save.mutate({ settings }, { onSuccess: (v) => done(v.settings) })} />
  )
}
