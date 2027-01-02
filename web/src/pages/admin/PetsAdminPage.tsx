import { Alert, Badge, Button, Card, CloseButton, Group, Image, Loader, NumberInput, Pagination, Stack, Switch, Table, Tabs, Text, TextInput } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { IconDownload, IconPaw, IconPhoneCall, IconSearch, IconSettings } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { useAdminPetCalls, useAdminPets, useAdminRemovePet, usePetSettings, useSavePetSettings, type AdminPetCall, type PetSettings } from '../../api/pets'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { EmptyState } from '../../components/EmptyState'
import { LabelSelect } from '../../components/LabelPicker'
import { PageHeader } from '../../components/PageHeader'
import { PageLink } from '../../components/PageLink'
import { PetPicture } from '../../components/pets/PetPicture'
import { smallPhoto } from '../../lib/files'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDate, formatDateTime } from '../../lib/format'
import { useCan } from '../../lib/permissions'
import { ModuleGate } from './ModuleOff'

const pageSize = 50

/** Pets with their owners; with userId, only that person's (the person card). */
export function PetList({ userId }: { userId?: number }) {
  const { t, i18n } = useTranslation()
  const [typed, setTyped] = useState('')
  const [q] = useDebouncedValue(typed.trim(), 250)
  const [page, setPage] = useState(1)
  const list = useAdminPets({ q, userId, limit: pageSize, offset: (page - 1) * pageSize })
  const remove = useAdminRemovePet()
  const mayExport = useCan('privacy.manage') // GET /admin/pets/export.csv
  const total = list.data?.total ?? 0
  return (
    <Stack>
      {!userId && (
        <Group justify="space-between" wrap="wrap">
          <TextInput leftSection={<IconSearch size={16} />} placeholder={t('admin.pets.search')} value={typed} maw={420} style={{ flex: 1 }}
            onChange={(e) => { setTyped(e.currentTarget.value); setPage(1) }}
            rightSection={typed && <CloseButton size="sm" aria-label={t('common.close')} onClick={() => setTyped('')} />} />
          {mayExport && (
            <Button component="a" href={`/api/v1/admin/pets/export.csv?lang=${i18n.language}`} download variant="light"
              leftSection={<IconDownload size={16} />}>{t('admin.pets.export')}</Button>
          )}
        </Group>
      )}
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {remove.error && <Alert color="red">{errorText(t, remove.error)}</Alert>}
      {list.data && list.data.items.length === 0 && (
        userId ? <Text c="dimmed" size="sm">{t('admin.pets.noneForPerson')}</Text>
          : <EmptyState icon={IconPaw} title={q ? t('admin.pets.noMatch') : t('admin.pets.empty')} />
      )}
      {list.data && list.data.items.length > 0 && (
        <Card withBorder p={0}>
          <Table.ScrollContainer minWidth={640}>
            <Table striped>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('pets.about')}</Table.Th>
                  <Table.Th>{t('admin.pets.codes')}</Table.Th>
                  {!userId && <Table.Th>{t('admin.pets.owner')}</Table.Th>}
                  <Table.Th>{t('admin.pets.added')}</Table.Th>
                  <Table.Th />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {list.data.items.map((p) => (
                  <Table.Tr key={p.id} data-testid={`admin-pet-${p.id}`}>
                    <Table.Td>
                      <Group gap="sm" wrap="nowrap">
                        <PetPicture p={p} size={44} />
                        <div>
                          <Text size="sm" style={{ overflowWrap: 'anywhere' }}>{p.about}</Text>
                          <Text size="xs" c="dimmed">{t(`pets.kinds.${p.kind}`)}</Text>
                        </div>
                      </Group>
                    </Table.Td>
                    <Table.Td>
                      <Group gap={6}>
                        {p.hasQr && <Badge variant="light">QR</Badge>}
                        {p.tag && <Badge variant="light" color="gray" tt="none">{p.tag}</Badge>}
                      </Group>
                    </Table.Td>
                    {!userId && (
                      <Table.Td>
                        <PageLink to={`/admin/users/${p.owner.id}`}>{[p.owner.firstName, p.owner.lastName].filter(Boolean).join(' ') || `#${p.owner.id}`}</PageLink>
                      </Table.Td>
                    )}
                    <Table.Td>{formatDate(p.createdAt, i18n.language)}</Table.Td>
                    <Table.Td>
                      <Group justify="flex-end">
                        <ConfirmButton size="xs" color="red" variant="subtle" message={t('pets.removeConfirm', { pet: p.about })}
                          onConfirm={() => remove.mutate(p.id)}>{t('pets.remove')}</ConfirmButton>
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
    </Stack>
  )
}

function CallRow({ c }: { c: AdminPetCall }) {
  const { t, i18n } = useTranslation()
  const f = c.finder
  return (
    <Table.Tr data-testid={`admin-pet-call-${c.id}`}>
      <Table.Td>{formatDateTime(c.createdAt, i18n.language)}</Table.Td>
      <Table.Td>
        <Group gap="sm" wrap="nowrap">
          {c.photoUrl && <Image src={smallPhoto(c.photoUrl)} alt={t('pets.photo')} w={56} h={56} radius="sm" />}
          <div>
            <Text size="sm">{t(`pets.kinds.${c.kind}`)}</Text>
            <Text size="xs" c="dimmed">{t(`admin.pets.calls.via.${c.via}`)}</Text>
          </div>
        </Group>
      </Table.Td>
      <Table.Td>
        {f?.outsider ? (f.erased ? t('pets.calls.erased') : [f.name, f.phone].filter(Boolean).join(', '))
          : f ? <PageLink to={`/admin/users/${f.id}`}>{f.name || `#${f.id}`}</PageLink> : t('pets.calls.noName')}
        {f?.premises && <Text size="xs" c="dimmed">{f.premises}</Text>}
      </Table.Td>
      <Table.Td style={{ overflowWrap: 'anywhere' }}>{c.note}</Table.Td>
      <Table.Td>
        <Stack gap={2}>
          {c.owners.map((o) => (
            <Text key={o.id} size="sm">
              <PageLink to={`/admin/users/${o.id}`}>{o.name || `#${o.id}`}</PageLink>
              {o.answer && ` — ${t(`admin.pets.calls.answers.${o.answer === 'coming' && c.via === 'photo' ? 'mine' : o.answer}`)}`}
            </Text>
          ))}
        </Stack>
      </Table.Td>
      <Table.Td>
        <Group gap={4}>
          <Badge variant="light">{t(`admin.pets.calls.states.${c.state}`)}</Badge>
          {c.announced && <Badge variant="light" color="orange">{t('admin.pets.calls.announced')}</Badge>}
        </Group>
      </Table.Td>
    </Table.Tr>
  )
}

/** Every found animal of the last 90 days: who found it, where, and what the owners answered. */
function PetCallLog() {
  const { t } = useTranslation()
  const [page, setPage] = useState(1)
  const list = useAdminPetCalls({ limit: pageSize, offset: (page - 1) * pageSize })
  const total = list.data?.total ?? 0
  if (list.isPending) return <Loader />
  if (list.isError) return <Alert color="red">{errorText(t, list.error)}</Alert>
  if (list.data.items.length === 0) return <EmptyState icon={IconPhoneCall} title={t('admin.pets.calls.empty')} />
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('admin.pets.calls.hint')}</Text>
      <Card withBorder p={0}>
        <Table.ScrollContainer minWidth={820}>
          <Table striped verticalSpacing="xs">
            <Table.Thead>
              <Table.Tr>
                {(['when', 'animal', 'finder', 'place', 'owners', 'state'] as const).map((k) => <Table.Th key={k}>{t(`admin.pets.calls.${k}`)}</Table.Th>)}
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>{list.data.items.map((c) => <CallRow key={c.id} c={c} />)}</Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Card>
      {total > pageSize && <Pagination total={Math.ceil(total / pageSize)} value={page} onChange={setPage} />}
    </Stack>
  )
}

function SettingsForm({ initial }: { initial: PetSettings }) {
  const { t } = useTranslation()
  const save = useSavePetSettings()
  const [v, setV] = useState(initial)
  const { message, fields } = useApiErrors(save.error)
  const num = (key: 'personPerDay' | 'waitMinutes' | 'callHours', max: number) => (
    <NumberInput label={t(`admin.pets.settings.${key}`)} description={t(`admin.pets.settings.${key}Hint`)} min={1} max={max}
      allowDecimal={false} value={v[key]} error={fields[key]} maw={360} data-testid={`setting-${key}`}
      onChange={(n) => setV((cur) => ({ ...cur, [key]: Number(n) || 0 }))} />
  )
  const dirty = JSON.stringify(v) !== JSON.stringify(save.data ?? initial)
  return (
    <Card withBorder padding="lg" maw={720}>
      <Stack gap="lg">
        <Switch label={t('admin.pets.settings.qrCalls')} description={t('admin.pets.settings.qrCallsHint')} checked={v.qrCalls}
          onChange={(e) => { const qrCalls = e.currentTarget.checked; setV((cur) => ({ ...cur, qrCalls })) }} data-testid="setting-qrCalls" />
        {num('callHours', 72)}
        {num('personPerDay', 100)}
        {num('waitMinutes', 1440)}
        <LabelSelect label={t('admin.pets.settings.announce')} description={t('admin.pets.settings.announceHint')}
          clearable placeholder={t('admin.pets.settings.announceOff')}
          value={v.announceLabelId || null} onChange={(id) => setV((cur) => ({ ...cur, announceLabelId: id ?? 0 }))} error={fields.announceLabelId} />
        {message && <Alert color="red" p="xs">{message}</Alert>}
        <Group justify="flex-end" gap="sm">
          {save.isSuccess && !dirty && <Text size="sm" c="teal">{t('admin.pets.settings.saved')}</Text>}
          <Button loading={save.isPending} onClick={() => save.mutate(v)} data-testid="pet-settings-save">{t('admin.pets.settings.save')}</Button>
        </Group>
      </Stack>
    </Card>
  )
}

function PetSettingsTab() {
  const { t } = useTranslation()
  const q = usePetSettings()
  if (q.isPending) return <Loader />
  if (q.isError) return <Alert color="red">{errorText(t, q.error)}</Alert>
  return <SettingsForm initial={q.data} />
}

const tabs = ['pets', 'calls', 'settings'] as const
type Tab = (typeof tabs)[number]

function PetTabs() {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const tab: Tab = tabs.find((x) => x === params.get('tab')) ?? 'pets'
  const count = useAdminPets({ limit: 1 }).data?.total
  return (
    <Tabs value={tab} onChange={(v) => setParams({ tab: v ?? 'pets' }, { replace: true })} keepMounted={false}>
      <Tabs.List mb="lg">
        <Tabs.Tab value="pets" leftSection={<IconPaw size={16} />} rightSection={count ? <CountBadge n={count} size="sm" variant="light" /> : undefined}>{t('admin.pets.tabs.pets')}</Tabs.Tab>
        <Tabs.Tab value="calls" leftSection={<IconPhoneCall size={16} />}>{t('admin.pets.tabs.calls')}</Tabs.Tab>
        <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />}>{t('admin.pets.tabs.settings')}</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="pets"><PetList /></Tabs.Panel>
      <Tabs.Panel value="calls"><PetCallLog /></Tabs.Panel>
      <Tabs.Panel value="settings"><PetSettingsTab /></Tabs.Panel>
    </Tabs>
  )
}

/** Everyone's pets, the log of found animals and the module's settings. */
export function PetsAdminPage() {
  const { t } = useTranslation()
  return (
    <Stack>
      <PageHeader icon={IconPaw} title={t('admin.pets.title')} description={t('admin.pets.description')} />
      <ModuleGate code="pets"><PetTabs /></ModuleGate>
    </Stack>
  )
}
