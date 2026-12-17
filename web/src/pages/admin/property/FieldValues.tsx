import { Alert, Button, Group, Modal, MultiSelect, NumberInput, Select, Stack, Text, TextInput } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconPencil } from '@tabler/icons-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { fieldText, useSetOwnershipFields, type FieldDef } from '../../../api/fields'
import type { Ownership } from '../../../api/property'
import { DayInput } from '../../../components/DayInput'
import { useApiErrors } from '../../../lib/errors'
import { useLocalized } from '../../../lib/localized'

/**
 * The fields marked "shown in lists" (listColumn) of an ownership record, on one line: "Name: value · Name: —".
 * An empty one shows a dash, so a missing number is seen at once.
 */
export function FieldColumns({ rec, defs }: { rec: Pick<Ownership, 'id' | 'fields'>; defs: FieldDef[] }) {
  const { t } = useTranslation()
  const label = useLocalized()
  const shown = defs.filter((d) => d.listColumn)
  if (shown.length === 0) return null
  const text = shown
    .map((d) => `${label(d.names)}: ${fieldText(d, rec.fields?.[d.code], label, t('common.yes'), t('common.no')) || '—'}`)
    .join(' · ')
  return <Text size="xs" style={{ overflowWrap: 'anywhere' }} data-testid={`columns-${rec.id}`}>{text}</Text>
}

/** An ownership record's other filled values (not shown in lists), one "Name: value" line each. */
export function FieldValuesLines({ rec, defs }: { rec: Ownership; defs: FieldDef[] }) {
  const { t } = useTranslation()
  const label = useLocalized()
  const lines = defs
    .filter((d) => !d.listColumn)
    .map((d) => [label(d.names), fieldText(d, rec.fields?.[d.code], label, t('common.yes'), t('common.no'))] as const)
    .filter(([, v]) => v !== '')
  if (lines.length === 0) return null
  return (
    <Stack gap={0} data-testid={`fields-${rec.id}`}>
      {lines.map(([n, v]) => <Text key={n} size="xs" style={{ overflowWrap: 'anywhere' }}>{`${n}: ${v}`}</Text>)}
    </Stack>
  )
}

type Draft = Record<string, unknown>

/** One input of the type of a field. */
function FieldInput({ d, value, onChange, error }: { d: FieldDef; value: unknown; onChange(v: unknown): void; error?: string }) {
  const { t } = useTranslation()
  const label = useLocalized()
  const common = { label: label(d.names), description: label(d.hint) || undefined, error, required: d.rules.required }
  const opts = d.options.map((o) => ({ value: o.id, label: label(o.names) || o.id }))
  switch (d.type) {
    case 'number':
      return <NumberInput {...common} value={(value as number | string | undefined) ?? ''} onChange={onChange} decimalSeparator="." />
    case 'date':
      return <DayInput {...common} value={(value as string | undefined) ?? ''} onChange={onChange} />
    case 'yes_no':
      return (
        <Select {...common} value={value === true ? 'yes' : value === false ? 'no' : null} clearable
          data={[{ value: 'yes', label: t('common.yes') }, { value: 'no', label: t('common.no') }]}
          onChange={(v) => onChange(v === 'yes' ? true : v === 'no' ? false : null)} />
      )
    case 'single':
      return <Select {...common} data={opts} value={(value as string | undefined) ?? null} clearable onChange={(v) => onChange(v)} />
    case 'multiple':
      return <MultiSelect {...common} data={opts} value={(value as string[] | undefined) ?? []} onChange={(v) => onChange(v)} />
  }
  return (
    <TextInput {...common} value={(value as string | undefined) ?? ''} onChange={(e) => onChange(e.currentTarget.value)}
      inputMode={d.type === 'phone' ? 'tel' : undefined} type={d.type === 'email' ? 'email' : d.type === 'url' ? 'url' : 'text'} />
  )
}

const empty = (v: unknown) => v === null || v === undefined || v === '' || (Array.isArray(v) && v.length === 0)

/** Fills or changes an ownership record's additional fields; only changed values are sent, emptied ones are cleared. */
export function FieldValuesModal({ rec, defs, onClose }: { rec: Ownership; defs: FieldDef[]; onClose(): void }) {
  const { t } = useTranslation()
  const set = useSetOwnershipFields()
  const [draft, setDraft] = useState<Draft>({ ...(rec.fields ?? {}) })
  const { message, fields } = useApiErrors(set.error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    const out: Draft = {}
    for (const d of defs) {
      const before = rec.fields?.[d.code]
      const after = draft[d.code]
      if (JSON.stringify(empty(before) ? null : before) !== JSON.stringify(empty(after) ? null : after)) {
        out[d.code] = empty(after) ? null : after
      }
    }
    if (Object.keys(out).length === 0) {
      onClose()
      return
    }
    set.mutate({ id: rec.id, fields: out }, {
      onSuccess: () => {
        notifications.show({ message: t('admin.property.saved'), color: 'green' })
        onClose()
      },
    })
  }
  return (
    <Modal opened onClose={onClose} title={t('admin.fields.values')} centered>
      <form onSubmit={submit} data-testid="field-values-modal">
        <Stack>
          {defs.map((d) => (
            <FieldInput key={d.code} d={d} value={draft[d.code]} error={fields[`fields.${d.code}`]}
              onChange={(v) => setDraft({ ...draft, [d.code]: v })} />
          ))}
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
            <Button type="submit" loading={set.isPending}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </form>
    </Modal>
  )
}

/** A button that opens an ownership record's additional fields, next to where they are shown; none when no field is defined. */
export function FieldsEdit({ rec, defs }: { rec: Ownership; defs: FieldDef[] }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  if (defs.length === 0) return null
  return (
    <>
      <Button size="compact-xs" variant="subtle" leftSection={<IconPencil size={12} />} onClick={() => setOpen(true)}
        style={{ alignSelf: 'flex-start' }} data-testid={`edit-fields-${rec.id}`}>{t('admin.fields.values')}</Button>
      {open && <FieldValuesModal rec={rec} defs={defs} onClose={() => setOpen(false)} />}
    </>
  )
}
