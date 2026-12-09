import { Anchor, Button, Card, Group, Modal, Stack, Text, Title } from '@mantine/core'
import { IconArrowRight, IconCar } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'
import { useMyModules } from '../../api/modules'
import { useMyVehicleCalls } from '../../api/vehicles'
import { CallOwnerForm } from '../../components/vehicles/CallOwnerForm'
import { VehicleCallLists } from '../../components/vehicles/VehicleCalls'

const recent = 60 * 60 * 1000

/** "Call the owner" on the cabinet home, with the calls that need an answer or happened within the hour. */
export function VehicleCallsCard() {
  const { t } = useTranslation()
  const on = useMyModules().data?.some((m) => m.code === 'vehicles') ?? false
  const q = useMyVehicleCalls(on)
  const [calling, setCalling] = useState(false)
  const now = q.dataUpdatedAt
  if (!on) return null
  const fresh = (iso: string) => now - new Date(iso).getTime() < recent
  const incoming = (q.data?.incoming ?? []).filter((c) => c.answers.length > 0 || fresh(c.createdAt))
  const outgoing = (q.data?.outgoing ?? []).filter((c) => c.live || fresh(c.createdAt))
  return (
    <Card data-testid="cabinet-vehicle-calls">
      <Stack gap="sm">
        <Group justify="space-between" align="center" wrap="nowrap">
          <Group gap="xs" wrap="nowrap">
            <IconCar size={20} stroke={1.7} color="var(--mantine-color-teal-filled)" aria-hidden />
            <Title order={2} size="h4">{t('vehicles.call.title')}</Title>
          </Group>
          <Anchor component={Link} to="/my/vehicles" size="sm" fw={500} style={{ display: 'inline-flex', alignItems: 'center', gap: 4, flex: 'none' }}>
            {t('vehicles.call.myCars')}
            <IconArrowRight size={15} stroke={1.8} aria-hidden />
          </Anchor>
        </Group>
        {incoming.length + outgoing.length === 0 && <Text size="sm" c="dimmed">{t('vehicles.call.intro')}</Text>}
        <VehicleCallLists incoming={incoming} outgoing={outgoing} />
        <Group>
          <Button variant="light" onClick={() => setCalling(true)} data-testid="call-owner">{t('vehicles.call.button')}</Button>
        </Group>
      </Stack>
      <Modal opened={calling} onClose={() => setCalling(false)} title={t('vehicles.call.title')}>
        {calling && <CallOwnerForm onDone={() => setCalling(false)} />}
      </Modal>
    </Card>
  )
}
