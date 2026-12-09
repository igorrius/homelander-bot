import { Alert, Button, Card, Code, Group, Loader, Modal, Stack, Text, Title } from '@mantine/core'
import { IconCar, IconPencil, IconPlus } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { consentRequired } from '../../api/consents'
import { useAddMyVehicle, useMyVehicles, useRemoveMyVehicle, useUpdateMyVehicle, type Vehicle, type VehicleInput } from '../../api/vehicles'
import { ConfirmButton } from '../../components/ConfirmButton'
import { ConsentDialog } from '../../components/consent/ConsentDialog'
import { VehicleForm } from '../../components/vehicles/VehicleForm'
import { errorText } from '../../lib/errors'

function VehicleCard({ v, onEdit }: { v: Vehicle; onEdit(): void }) {
  const { t } = useTranslation()
  const remove = useRemoveMyVehicle()
  return (
    <Card withBorder data-testid={`vehicle-${v.id}`}>
      <Group justify="space-between" wrap="nowrap" align="flex-start">
        <Stack gap={2} style={{ minWidth: 0 }}>
          <Code fz="lg" fw={700}>{v.plate}</Code>
          {v.name && <Text size="sm">{v.name}</Text>}
          {remove.error && <Text size="sm" c="red">{errorText(t, remove.error)}</Text>}
        </Stack>
        <Group gap="xs" wrap="nowrap">
          <Button size="xs" variant="light" leftSection={<IconPencil size={14} />} onClick={onEdit}>{t('vehicles.edit')}</Button>
          <ConfirmButton size="xs" color="red" variant="light" message={t('vehicles.removeConfirm', { plate: v.plate })}
            onConfirm={() => remove.mutate(v.id)}>{t('vehicles.remove')}</ConfirmButton>
        </Group>
      </Group>
    </Card>
  )
}

/** The resident's own cars: neighbours and admins can reach them by the plate. */
export function MyVehiclesPage() {
  const { t } = useTranslation()
  const q = useMyVehicles()
  const add = useAddMyVehicle()
  const update = useUpdateMyVehicle()
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Vehicle | null>(null)
  const [consentFor, setConsentFor] = useState<string | null>(null)
  const [pending, setPending] = useState<VehicleInput | null>(null)

  const doAdd = (v: VehicleInput) => {
    setPending(v)
    add.mutate(v, {
      onSuccess: () => { setAdding(false); setPending(null) },
      onError: (err) => { const p = consentRequired(err); if (p) setConsentFor(p) },
    })
  }
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  return (
    <Stack gap="lg">
      <Group justify="space-between">
        <Group gap="sm">
          <IconCar size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
          <Title order={1} size="h2">{t('vehicles.title')}</Title>
        </Group>
        <Button leftSection={<IconPlus size={16} />} onClick={() => { add.reset(); setAdding(true) }}>{t('vehicles.add')}</Button>
      </Group>
      <Text c="dimmed">{t('vehicles.intro')}</Text>
      {q.data.length === 0 ? (
        <Text>{t('vehicles.empty')}</Text>
      ) : (
        <Stack gap="sm">{q.data.map((v) => <VehicleCard key={v.id} v={v} onEdit={() => { update.reset(); setEditing(v) }} />)}</Stack>
      )}
      <Modal opened={adding} onClose={() => setAdding(false)} title={t('vehicles.add')}>
        {adding && <VehicleForm error={consentRequired(add.error) ? null : add.error} pending={add.isPending}
          submitLabel={t('vehicles.save')} initial={pending ?? undefined} onSubmit={doAdd} />}
      </Modal>
      <Modal opened={editing !== null} onClose={() => setEditing(null)} title={t('vehicles.edit')}>
        {editing && <VehicleForm initial={editing} error={update.error} pending={update.isPending} submitLabel={t('vehicles.save')}
          onSubmit={(v) => update.mutate({ id: editing.id, ...v }, { onSuccess: () => setEditing(null) })} />}
      </Modal>
      {consentFor && <ConsentDialog purpose={consentFor} onClose={() => setConsentFor(null)}
        onAgreed={() => pending && doAdd(pending)} />}
    </Stack>
  )
}
