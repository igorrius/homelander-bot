import { Alert, Button, Card, Code, Group, Loader, Modal, Stack, Text, Title } from '@mantine/core'
import { IconCar, IconPencil, IconPhoneCall, IconPlus, IconQrcode } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { consentRequired } from '../../api/consents'
import { useAddMyVehicle, useMyVehicleCalls, useMyVehicles, useRemoveMyVehicle, useUpdateMyVehicle, type MyVehicle, type Vehicle, type VehicleInput } from '../../api/vehicles'
import { ConfirmButton } from '../../components/ConfirmButton'
import { ConsentDialog } from '../../components/consent/ConsentDialog'
import { CallOwnerForm } from '../../components/vehicles/CallOwnerForm'
import { VehicleCallLists } from '../../components/vehicles/VehicleCalls'
import { VehicleForm } from '../../components/vehicles/VehicleForm'
import { VehicleQr } from '../../components/vehicles/VehicleQr'
import { errorText } from '../../lib/errors'

function VehicleCard({ v, onEdit, onQr }: { v: MyVehicle; onEdit(): void; onQr(): void }) {
  const { t } = useTranslation()
  const remove = useRemoveMyVehicle()
  return (
    <Card withBorder data-testid={`vehicle-${v.id}`}>
      {/* On a narrow phone the buttons go under the plate; the plate itself never breaks. */}
      <Group justify="space-between" align="flex-start" gap="xs">
        <Stack gap={2} style={{ minWidth: 0 }}>
          <Code fz="lg" fw={700} style={{ whiteSpace: 'nowrap' }}>{v.plate}</Code>
          {v.name && <Text size="sm">{v.name}</Text>}
          {remove.error && <Text size="sm" c="red">{errorText(t, remove.error)}</Text>}
        </Stack>
        <Group gap="xs">
          {v.qrOn && <Button size="xs" variant="light" leftSection={<IconQrcode size={14} />} onClick={onQr} data-testid={`vehicle-qr-${v.id}`}>{t('vehicles.qr.button')}</Button>}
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
  const [qrFor, setQrFor] = useState<number | null>(null)
  const [consentFor, setConsentFor] = useState<string | null>(null)
  const [pending, setPending] = useState<VehicleInput | null>(null)
  const [calling, setCalling] = useState(false)
  const calls = useMyVehicleCalls()

  const doAdd = (v: VehicleInput) => {
    setPending(v)
    add.mutate(v, {
      onSuccess: () => { setAdding(false); setPending(null) },
      onError: (err) => { const p = consentRequired(err); if (p) setConsentFor(p) },
    })
  }
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  const qrCar = q.data.find((v) => v.id === qrFor)
  return (
    <Stack gap="lg">
      <Group justify="space-between">
        <Group gap="sm">
          <IconCar size={26} stroke={1.6} color="var(--mantine-color-teal-filled)" />
          <Title order={1} size="h2">{t('vehicles.title')}</Title>
        </Group>
        <Group gap="xs">
          <Button variant="light" leftSection={<IconPhoneCall size={16} />} onClick={() => setCalling(true)} data-testid="call-owner">
            {t('vehicles.call.button')}
          </Button>
          <Button leftSection={<IconPlus size={16} />} onClick={() => { add.reset(); setAdding(true) }}>{t('vehicles.add')}</Button>
        </Group>
      </Group>
      <Text c="dimmed">{t('vehicles.intro')}</Text>
      {q.data.length === 0 ? (
        <Text>{t('vehicles.empty')}</Text>
      ) : (
        <Stack gap="sm">{q.data.map((v) => <VehicleCard key={v.id} v={v} onEdit={() => { update.reset(); setEditing(v) }} onQr={() => setQrFor(v.id)} />)}</Stack>
      )}
      {calls.data && calls.data.incoming.length + calls.data.outgoing.length > 0 && (
        <Stack gap="sm">
          <Title order={2} size="h4">{t('vehicles.calls.title')}</Title>
          <VehicleCallLists incoming={calls.data.incoming} outgoing={calls.data.outgoing} />
        </Stack>
      )}
      <Modal opened={calling} onClose={() => setCalling(false)} title={t('vehicles.call.title')}>
        {calling && <CallOwnerForm onDone={() => setCalling(false)} />}
      </Modal>
      <Modal opened={adding} onClose={() => setAdding(false)} title={t('vehicles.add')}>
        {adding && <VehicleForm error={consentRequired(add.error) ? null : add.error} pending={add.isPending}
          submitLabel={t('vehicles.save')} initial={pending ?? undefined} onSubmit={doAdd} />}
      </Modal>
      <Modal opened={qrCar !== undefined} onClose={() => setQrFor(null)} title={t('vehicles.qr.title', { plate: qrCar?.plate })}>
        {qrCar && <VehicleQr v={qrCar} />}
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
