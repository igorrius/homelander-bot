import { Alert, Badge, Button, Card, Code, Divider, Group, Input, Loader, NumberInput, Pagination, SegmentedControl, Stack, Switch, Table, Text } from '@mantine/core'
import { IconPhoneCall } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useAdminVehicleCalls, useSaveVehicleSettings, useVehicleSettings, type VehicleSettings } from '../../api/vehicles'
import { EmptyState } from '../../components/EmptyState'
import { LabelSelect } from '../../components/LabelPicker'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { PageLink } from '../../components/PageLink'

const pageSize = 50

/** Every call of the last 90 days: who called which car, why, and what the owners answered. */
export function VehicleCallLog() {
  const { t, i18n } = useTranslation()
  const [page, setPage] = useState(1)
  const list = useAdminVehicleCalls({ limit: pageSize, offset: (page - 1) * pageSize })
  const total = list.data?.total ?? 0
  if (list.isPending) return <Loader />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.items.length === 0) return <EmptyState icon={IconPhoneCall} title={t('admin.vehicles.calls.empty')} />
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('admin.vehicles.calls.hint')}</Text>
      <Card withBorder p={0}>
        <Table.ScrollContainer minWidth={760}>
          <Table striped verticalSpacing="xs">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('admin.vehicles.calls.when')}</Table.Th>
                <Table.Th>{t('vehicles.plate')}</Table.Th>
                <Table.Th>{t('admin.vehicles.calls.caller')}</Table.Th>
                <Table.Th>{t('vehicles.call.reason')}</Table.Th>
                <Table.Th>{t('admin.vehicles.calls.owners')}</Table.Th>
                <Table.Th>{t('admin.vehicles.calls.state')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {list.data.items.map((c) => (
                <Table.Tr key={c.id} data-testid={`admin-call-${c.id}`}>
                  <Table.Td>{formatDateTime(c.createdAt, i18n.language)}</Table.Td>
                  <Table.Td><Code fw={700}>{c.plate}</Code></Table.Td>
                  <Table.Td>
                    {c.caller?.outsider ? (
                      <Group gap={6}>
                        <Badge variant="light" color="grape">{t('admin.vehicles.calls.qr')}</Badge>
                        <Text size="sm">{c.caller.erased ? t('vehicles.calls.erased') : [c.caller.name, c.caller.phone].filter(Boolean).join(', ')}</Text>
                      </Group>
                    ) : c.caller ? <PageLink to={`/admin/users/${c.caller.id}`}>{c.caller.name || `#${c.caller.id}`}</PageLink>
                      : (c.module || t('vehicles.calls.unknown'))}
                    {c.caller?.premises && <Text size="xs" c="dimmed">{c.caller.premises}</Text>}
                  </Table.Td>
                  <Table.Td>
                    {t(`vehicles.call.reasons.${c.reason}`)}
                    {c.note && <Text size="xs" c="dimmed">{c.note}</Text>}
                  </Table.Td>
                  <Table.Td>
                    <Stack gap={2}>
                      {c.owners.map((o) => (
                        <Text key={o.id} size="sm">
                          <PageLink to={`/admin/users/${o.id}`}>{o.name || `#${o.id}`}</PageLink>
                          {o.answer && ` — ${t(`vehicles.calls.myAnswer.${o.answer}`)}`}
                        </Text>
                      ))}
                    </Stack>
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4}>
                      <Badge variant="light">{t(`admin.vehicles.calls.states.${c.state}`)}</Badge>
                      {c.escalated && <Badge variant="light" color="orange">{t('admin.vehicles.calls.escalated')}</Badge>}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>
      {total > pageSize && <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={setPage} />}
    </Stack>
  )
}

function SettingsForm({ initial }: { initial: VehicleSettings }) {
  const { t } = useTranslation()
  const save = useSaveVehicleSettings()
  const [v, setV] = useState(initial)
  const { message, fields } = useApiErrors(save.error)
  const num = (key: keyof VehicleSettings, min: number, max: number) => (
    <NumberInput label={t(`admin.vehicles.settings.${key}`)} description={t(`admin.vehicles.settings.${key}Hint`)} min={min} max={max}
      allowDecimal={false} value={v[key] as number} error={fields[key]} maw={360} data-testid={`setting-${key}`}
      onChange={(n) => setV((cur) => ({ ...cur, [key]: Number(n) || 0 }))} />
  )
  const dirty = JSON.stringify(v) !== JSON.stringify(save.data ?? initial)
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack gap="lg">
        <Text fw={600}>{t('admin.vehicles.settings.limits')}</Text>
        {num('callsPerHour', 0, 100)}
        {num('callsPerDay', 0, 1000)}
        {num('samePlateMinutes', 0, 1440)}
        {num('callMinutes', 5, 1440)}
        <Divider />
        <Input.Wrapper label={t('admin.vehicles.settings.escalateTo')} description={t('admin.vehicles.settings.escalateToHint')}
          inputWrapperOrder={['label', 'input', 'description']} error={fields.escalateTo}>
          <div>
            <SegmentedControl mt={4} mb={4} value={v.escalateTo} onChange={(x) => setV((cur) => ({ ...cur, escalateTo: x as VehicleSettings['escalateTo'] }))}
              data={(['admins', 'label', 'none'] as const).map((x) => ({ value: x, label: t(`admin.vehicles.settings.to.${x}`) }))} />
          </div>
        </Input.Wrapper>
        {v.escalateTo === 'label' && (
          <LabelSelect label={t('admin.vehicles.settings.label')} description={t('admin.vehicles.settings.labelHint')}
            value={v.escalateLabelId || null} onChange={(id) => setV((cur) => ({ ...cur, escalateLabelId: id ?? 0 }))} error={fields.escalateLabelId} />
        )}
        <LabelSelect label={t('admin.vehicles.settings.announce')} description={t('admin.vehicles.settings.announceHint')}
          clearable placeholder={t('admin.vehicles.settings.announceOff')}
          value={v.announceLabelId || null} onChange={(id) => setV((cur) => ({ ...cur, announceLabelId: id ?? 0 }))} error={fields.announceLabelId} />
        {(v.escalateTo !== 'none' || v.announceLabelId > 0) && num('escalateAfterMinutes', 1, 1440)}
        <Divider />
        <Switch label={t('admin.vehicles.settings.qrCalls')} description={t('admin.vehicles.settings.qrCallsHint')} checked={v.qrCalls}
          onChange={(e) => { const qrCalls = e.currentTarget.checked; setV((cur) => ({ ...cur, qrCalls })) }} data-testid="setting-qrCalls" />
        {v.qrCalls && num('qrCallerPerDay', 1, 100)}
        {v.qrCalls && num('qrCarPerDay', 1, 1000)}
        {message && <Alert color="red" p="xs">{message}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && !dirty && <Text size="sm" c="teal">{t('admin.vehicles.settings.saved')}</Text>}
          <Button loading={save.isPending} onClick={() => save.mutate(v)} data-testid="vehicle-settings-save">
            {t('admin.vehicles.settings.save')}
          </Button>
        </Group>
      </Stack>
    </Card>
  )
}

/** The module's settings: callers' limits, how long a call lasts and who hears about the unanswered ones. */
export function VehicleSettingsTab() {
  const { t } = useTranslation()
  const q = useVehicleSettings()
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  return <SettingsForm initial={q.data} />
}
