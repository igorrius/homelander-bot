import { Alert, Button, Card, CloseButton, Code, Group, Loader, Modal, Pagination, Stack, Table, Tabs, Text, TextInput } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconCar, IconDownload, IconPencil, IconPhoneCall, IconSearch, IconSettings } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { useAdminRemoveVehicle, useAdminUpdateVehicle, useAdminVehicles, type AdminVehicle } from '../../api/vehicles'
import { ConfirmButton } from '../../components/ConfirmButton'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { VehicleForm } from '../../components/vehicles/VehicleForm'
import { errorText } from '../../lib/errors'
import { formatDate } from '../../lib/format'
import { ModuleGate } from './ModuleOff'
import { VehicleCallLog, VehicleSettingsTab } from './VehicleCallsAdmin'
import { useCan } from '../../lib/permissions'
import { PageLink } from '../../components/PageLink'

const pageSize = 50

/** Cars with their owners; with userId, only that person's (the person card). */
export function VehicleList({ userId }: { userId?: number }) {
  const { t, i18n } = useTranslation()
  const [typed, setTyped] = useState('')
  const [q] = useDebouncedValue(typed.trim(), 250)
  const [page, setPage] = useState(1)
  const list = useAdminVehicles({ q, userId, limit: pageSize, offset: (page - 1) * pageSize })
  const update = useAdminUpdateVehicle()
  const remove = useAdminRemoveVehicle()
  const [editing, setEditing] = useState<AdminVehicle | null>(null)
  const mayExport = useCan('privacy.manage') // GET /admin/vehicles/export.csv
  const total = list.data?.total ?? 0
  return (
    <Stack>
      {!userId && (
        <Group justify="space-between" wrap="wrap">
          <TextInput leftSection={<IconSearch size={16} />} placeholder={t('admin.vehicles.search')} value={typed} maw={420} style={{ flex: 1 }}
            onChange={(e) => { setTyped(e.currentTarget.value); setPage(1) }}
            rightSection={typed && <CloseButton size="sm" aria-label={t('common.close')} onClick={() => setTyped('')} />} />
          {mayExport && (
            <Button component="a" href={`/api/v1/admin/vehicles/export.csv?lang=${i18n.language}`} download variant="light"
              leftSection={<IconDownload size={16} />}>{t('admin.vehicles.export')}</Button>
          )}
        </Group>
      )}
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {remove.error && <Alert color="red">{errorText(t, remove.error)}</Alert>}
      {list.data && list.data.items.length === 0 && (
        userId ? <Text c="dimmed" size="sm">{t('admin.vehicles.noneForPerson')}</Text>
          : <EmptyState icon={IconCar} title={q ? t('admin.vehicles.noMatch') : t('admin.vehicles.empty')} />
      )}
      {list.data && list.data.items.length > 0 && (
        <Card withBorder p={0}>
          <Table.ScrollContainer minWidth={600}>
            <Table striped>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('vehicles.plate')}</Table.Th>
                  <Table.Th>{t('vehicles.name')}</Table.Th>
                  {!userId && <Table.Th>{t('admin.vehicles.owner')}</Table.Th>}
                  <Table.Th>{t('admin.vehicles.added')}</Table.Th>
                  <Table.Th />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {list.data.items.map((v) => (
                  <Table.Tr key={v.id} data-testid={`admin-vehicle-${v.id}`}>
                    <Table.Td><Code fw={700} style={{ whiteSpace: 'nowrap' }}>{v.plate}</Code></Table.Td>
                    <Table.Td>{v.name}</Table.Td>
                    {!userId && (
                      <Table.Td>
                        <PageLink to={`/admin/users/${v.owner.id}`}>
                          {[v.owner.firstName, v.owner.lastName].filter(Boolean).join(' ') || `#${v.owner.id}`}
                        </PageLink>
                      </Table.Td>
                    )}
                    <Table.Td>{formatDate(v.createdAt, i18n.language)}</Table.Td>
                    <Table.Td>
                      <Group gap="xs" justify="flex-end" wrap="nowrap">
                        <Button size="xs" variant="subtle" leftSection={<IconPencil size={14} />}
                          onClick={() => { update.reset(); setEditing(v) }}>{t('vehicles.edit')}</Button>
                        <ConfirmButton size="xs" color="red" variant="subtle" message={t('vehicles.removeConfirm', { plate: v.plate })}
                          onConfirm={() => remove.mutate(v.id)}>{t('vehicles.remove')}</ConfirmButton>
                      </Group>
                    </Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      )}
      {total > pageSize && <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={setPage} />}
      <Modal opened={editing !== null} onClose={() => setEditing(null)} title={t('vehicles.edit')}>
        {editing && <VehicleForm initial={editing} error={update.error} pending={update.isPending} submitLabel={t('vehicles.save')}
          onSubmit={(v) => update.mutate({ id: editing.id, ...v }, { onSuccess: () => setEditing(null) })} />}
      </Modal>
    </Stack>
  )
}

const tabs = ['cars', 'calls', 'settings'] as const
type Tab = (typeof tabs)[number]

/** Everyone's cars, the log of "call the owner" and the module's settings. */
export function VehiclesAdminPage() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const raw = params.get('tab')
  const maySettings = useCan('vehicles.manage') // GET/PUT /admin/vehicles/settings
  const tab: Tab = tabs.find((x) => x === raw && (maySettings || x !== 'settings')) ?? 'cars'
  return (
    <Stack>
      <PageHeader icon={IconCar} title={t('admin.vehicles.title')} description={t('admin.vehicles.description')} />
      <ModuleGate code="vehicles">
        <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'cars' }, { replace: true })} keepMounted={false}>
          <Tabs.List mb="lg">
            <Tabs.Tab value="cars" leftSection={<IconCar size={16} />}>{t('admin.vehicles.tabs.cars')}</Tabs.Tab>
            <Tabs.Tab value="calls" leftSection={<IconPhoneCall size={16} />}>{t('admin.vehicles.tabs.calls')}</Tabs.Tab>
            {maySettings && <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.vehicles.tabs.settings')}</Tabs.Tab>}
          </Tabs.List>
          <Tabs.Panel value="cars"><VehicleList /></Tabs.Panel>
          <Tabs.Panel value="calls"><VehicleCallLog /></Tabs.Panel>
          <Tabs.Panel value="settings"><VehicleSettingsTab /></Tabs.Panel>
        </Tabs>
      </ModuleGate>
    </Stack>
  )
}
