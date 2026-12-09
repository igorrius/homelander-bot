import { Alert, Button, Group, Stack, TextInput } from '@mantine/core'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import type { VehicleInput } from '../../api/vehicles'
import { useApiErrors } from '../../lib/errors'

/** The name and plate of a car; onSubmit gets them trimmed. */
export function VehicleForm({ initial, error, pending, submitLabel, onSubmit }: {
  initial?: VehicleInput
  error: unknown
  pending: boolean
  submitLabel: string
  onSubmit(v: VehicleInput): void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(initial?.name ?? '')
  const [plate, setPlate] = useState(initial?.plate ?? '')
  const { message, fields } = useApiErrors(error)
  const submit = (e: FormEvent) => {
    e.preventDefault()
    onSubmit({ name: name.trim(), plate: plate.trim() })
  }
  return (
    <form onSubmit={submit}>
      <Stack>
        <TextInput label={t('vehicles.plate')} description={t('vehicles.plateHint')} value={plate} required data-autofocus
          maxLength={32} onChange={(e) => setPlate(e.currentTarget.value)} error={fields.plate} data-testid="vehicle-plate" />
        <TextInput label={t('vehicles.name')} description={t('vehicles.nameHint')} value={name} maxLength={40}
          onChange={(e) => setName(e.currentTarget.value)} error={fields.name} data-testid="vehicle-name" />
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button type="submit" loading={pending}>{submitLabel}</Button>
        </Group>
      </Stack>
    </form>
  )
}
