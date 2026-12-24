import { Alert, Badge, Button, Card, ColorSwatch, Group, Loader, Modal, MultiSelect, Radio, Select, Stack, Switch, Table, Text, TextInput, Title } from '@mantine/core'
import { IconPencil, IconPlus, IconRoute } from '@tabler/icons-react'
import { useNavigate } from 'react-router'
import { pickText } from '../../api/installedModules'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  useRequestSetup, useSaveCategory, useSaveUrgency, type CategoryInput, type RequestCategory, type RequestDistribution, type RequestSetup, type RequestUrgency, type UrgencyInput,
} from '../../api/requests'
import { useRoles } from '../../api/roles'
import { CategoryIcon, UrgencyBadge } from '../../components/requests/parts'
import { errorText, fieldErrors } from '../../lib/errors'
import { roleName, useCan } from '../../lib/permissions'
import { LabelSelect } from '../../components/LabelPicker'
import { NewProcessForm } from './NewProcessForm'
import { RequestDeadlines } from './RequestDeadlines'
import { RequestRules } from './RequestRules'


function CategoryForm({ setup, initial, onDone }: { setup: RequestSetup; initial: RequestCategory | null; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const roles = useRoles()
  const save = useSaveCategory()
  const canLabels = useCan('labels.manage')
  const [v, setV] = useState<CategoryInput>(initial ?? { name: '', icon: 'wrench', defaultUrgencyId: null, residentsMayFile: true, teamRoleIds: [], distribution: 'dispatcher', notifyLabelId: null, archived: false })
  const fields = fieldErrors(t, save.error)
  return (
    <Stack>
      <TextInput label={t('requests.setup.name')} required value={v.name} onChange={(e) => { const s = e.currentTarget.value; setV((x) => ({ ...x, name: s })) }} error={fields.name} />
      <Select label={t('requests.setup.icon')} value={v.icon} onChange={(s) => s && setV((x) => ({ ...x, icon: s }))} error={fields.icon} allowDeselect={false}
        data={setup.icons.map((i) => ({ value: i, label: t(`requests.icons.${i}`) }))}
        renderOption={({ option }) => <Group gap="xs"><CategoryIcon icon={option.value} />{option.label}</Group>}
        leftSection={<CategoryIcon icon={v.icon} size={16} />} />
      <Select label={t('requests.setup.defaultUrgency')} description={t('requests.setup.defaultUrgencyHint')} value={v.defaultUrgencyId ? String(v.defaultUrgencyId) : null}
        onChange={(s) => setV((x) => ({ ...x, defaultUrgencyId: s ? Number(s) : null }))} error={fields.defaultUrgencyId}
        data={setup.urgencies.filter((u) => !u.archived).map((u) => ({ value: String(u.id), label: u.name }))} />
      <Select label={t('requests.setup.processField')} description={t('requests.setup.processFieldHint')} value={v.process ?? initial?.process ?? 'basic'}
        allowDeselect={false} error={fields.process} onChange={(p) => p && setV((x) => ({ ...x, process: p }))} data-testid="category-process"
        data={setup.processes.filter((p) => p.published).map((p) => ({ value: p.key, label: pickText(p.name, i18n.language) || p.key }))} />
      <MultiSelect label={t('requests.setup.team')} description={t('requests.setup.teamHint')} value={v.teamRoleIds.map(String)} error={fields.teamRoleIds}
        onChange={(ids) => setV((x) => ({ ...x, teamRoleIds: ids.map(Number) }))} searchable
        data={(roles.data ?? []).filter((r) => !r.automatic).map((r) => ({ value: String(r.id), label: roleName(t, r) }))} />
      <Radio.Group label={t('requests.setup.distribution')} value={v.distribution} error={fields.distribution}
        onChange={(d) => setV((x) => ({ ...x, distribution: d as RequestDistribution }))}>
        <Stack gap={8} mt={6}>
          {(['dispatcher', 'team', 'both'] as const).map((d) => (
            <Radio key={d} value={d} label={t(`requests.setup.dist.${d}`)} description={t(`requests.setup.dist.${d}Hint`)} data-testid={`dist-${d}`} />
          ))}
        </Stack>
      </Radio.Group>
      {canLabels && (
        <LabelSelect label={t('requests.setup.notifyLabel')} description={t('requests.setup.notifyLabelHint')} value={v.notifyLabelId}
          onChange={(id) => setV((x) => ({ ...x, notifyLabelId: id }))} error={fields.notifyLabelId} />
      )}
      <Switch label={t('requests.setup.residents')} description={t('requests.setup.residentsHint')} checked={v.residentsMayFile}
        onChange={(e) => { const c = e.currentTarget.checked; setV((x) => ({ ...x, residentsMayFile: c })) }} />
      {initial && <Switch label={t('requests.setup.archived')} description={t('requests.setup.archivedHint')} checked={v.archived}
        onChange={(e) => { const c = e.currentTarget.checked; setV((x) => ({ ...x, archived: c })) }} />}
      {save.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, save.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button loading={save.isPending} onClick={() => save.mutate(v, { onSuccess: onDone })}>{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

function UrgencyForm({ setup, initial, onDone }: { setup: RequestSetup; initial: RequestUrgency | null; onDone(): void }) {
  const { t } = useTranslation()
  const save = useSaveUrgency()
  const [v, setV] = useState<UrgencyInput>(initial ?? { name: '', color: 'blue', archived: false })
  const fields = fieldErrors(t, save.error)
  return (
    <Stack>
      <TextInput label={t('requests.setup.name')} required value={v.name} onChange={(e) => { const s = e.currentTarget.value; setV((x) => ({ ...x, name: s })) }} error={fields.name} />
      <Stack gap={4}>
        <Text size="sm" fw={500}>{t('requests.setup.color')}</Text>
        <Group gap="xs">
          {setup.colors.map((c) => (
            <ColorSwatch key={c} component="button" type="button" color={`var(--mantine-color-${c}-filled)`} aria-label={c}
              onClick={() => setV((x) => ({ ...x, color: c }))} style={{ outline: v.color === c ? '2px solid var(--mantine-color-text)' : undefined, outlineOffset: 2 }} data-clickable />
          ))}
        </Group>
      </Stack>
      {initial && <Switch label={t('requests.setup.archived')} checked={v.archived} onChange={(e) => { const c = e.currentTarget.checked; setV((x) => ({ ...x, archived: c })) }} />}
      {save.error && Object.keys(fields).length === 0 && <Alert color="red">{errorText(t, save.error)}</Alert>}
      <Group justify="flex-end">
        <Button variant="default" onClick={onDone}>{t('common.cancel')}</Button>
        <Button loading={save.isPending} onClick={() => save.mutate(v, { onSuccess: onDone })}>{t('common.save')}</Button>
      </Group>
    </Stack>
  )
}

/** Categories with their teams, and urgency levels. */
export function RequestSetupTab() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const [newProc, setNewProc] = useState(false)
  const setup = useRequestSetup()
  const roles = useRoles()
  const [cat, setCat] = useState<RequestCategory | 'new' | null>(null)
  const [urg, setUrg] = useState<RequestUrgency | 'new' | null>(null)
  if (setup.isPending) return <Loader />
  if (setup.isError) return <Alert color="red">{errorText(t, setup.error)}</Alert>
  const s = setup.data
  const urgName = (id: number | null) => s.urgencies.find((u) => u.id === id)
  const team = (ids: number[]) => ids.map((id) => roles.data?.find((r) => r.id === id)).filter(Boolean).map((r) => roleName(t, r!))
  return (
    <Stack gap="xl">
      <Stack>
        <Group justify="space-between">
          <Stack gap={2}>
            <Title order={3} size="h4">{t('requests.setup.categories')}</Title>
            <Text size="sm" c="dimmed">{t('requests.setup.categoriesHint')}</Text>
          </Stack>
          <Button leftSection={<IconPlus size={16} />} onClick={() => setCat('new')}>{t('requests.setup.newCategory')}</Button>
        </Group>
        {s.categories.length === 0 ? <Text c="dimmed" size="sm">{t('requests.setup.noCategories')}</Text> : (
          <Card withBorder p={0}>
            <Table.ScrollContainer minWidth={640}>
              <Table>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('requests.setup.name')}</Table.Th>
                    <Table.Th>{t('requests.setup.team')}</Table.Th>
                    <Table.Th>{t('requests.setup.defaultUrgency')}</Table.Th>
                    <Table.Th>{t('requests.setup.who')}</Table.Th>
                    <Table.Th />
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {s.categories.map((c) => (
                    <Table.Tr key={c.id} opacity={c.archived ? 0.55 : 1} data-testid={`setup-category-${c.id}`}>
                      <Table.Td><Group gap="xs" wrap="nowrap"><CategoryIcon icon={c.icon} /><Text size="sm" fw={500}>{c.name}</Text>
                        {c.archived && <Badge size="xs" variant="default">{t('requests.setup.archivedBadge')}</Badge>}</Group></Table.Td>
                      <Table.Td><Text size="sm">{team(c.teamRoleIds).join(', ') || <Text span c="dimmed" size="sm">{t('requests.setup.dispatchersOnly')}</Text>}</Text>
                        <Text size="xs" c="dimmed">{t(`requests.setup.dist.${c.distribution}`)}</Text></Table.Td>
                      <Table.Td><UrgencyBadge u={urgName(c.defaultUrgencyId)} /></Table.Td>
                      <Table.Td><Text size="sm">{c.residentsMayFile ? t('requests.setup.whoResidents') : t('requests.setup.whoStaff')}</Text></Table.Td>
                      <Table.Td><Group justify="flex-end"><Button size="xs" variant="subtle" leftSection={<IconPencil size={14} />} onClick={() => setCat(c)}>{t('common.edit')}</Button></Group></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </Card>
        )}
      </Stack>
      <Stack>
        <Group justify="space-between">
          <Stack gap={2}>
            <Title order={3} size="h4">{t('requests.setup.urgencies')}</Title>
            <Text size="sm" c="dimmed">{t('requests.setup.urgenciesHint')}</Text>
          </Stack>
          <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setUrg('new')}>{t('requests.setup.newUrgency')}</Button>
        </Group>
        <Group gap="xs">
          {s.urgencies.map((u) => (
            <Button key={u.id} variant="default" size="xs" onClick={() => setUrg(u)} opacity={u.archived ? 0.55 : 1} rightSection={<IconPencil size={12} />}>
              <UrgencyBadge u={u} />
            </Button>
          ))}
          {s.urgencies.length === 0 && <Text c="dimmed" size="sm">{t('requests.setup.noUrgencies')}</Text>}
        </Group>
      </Stack>
      <Stack>
        <Group justify="space-between">
          <Stack gap={2}>
            <Title order={3} size="h4">{t('requests.setup.processes')}</Title>
            <Text size="sm" c="dimmed">{t('requests.setup.processesHint')}</Text>
          </Stack>
          <Button variant="light" leftSection={<IconPlus size={16} />} onClick={() => setNewProc(true)} data-testid="new-process">{t('requests.setup.newProcess')}</Button>
        </Group>
        <Card withBorder p={0}>
          <Table.ScrollContainer minWidth={560}>
            <Table highlightOnHover>
              <Table.Thead>
                <Table.Tr>
                  <Table.Th>{t('requests.setup.name')}</Table.Th>
                  <Table.Th>{t('requests.setup.version')}</Table.Th>
                  <Table.Th>{t('requests.setup.usedBy')}</Table.Th>
                  <Table.Th>{t('requests.setup.openRequests')}</Table.Th>
                  <Table.Th />
                </Table.Tr>
              </Table.Thead>
              <Table.Tbody>
                {s.processes.map((p) => (
                  <Table.Tr key={p.key} data-testid={`setup-process-${p.key}`}>
                    <Table.Td><Group gap="xs" wrap="nowrap"><IconRoute size={16} /><Text size="sm" fw={500}>{pickText(p.name, i18n.language) || p.key}</Text>
                      {p.draft && <Badge size="xs" color="yellow" variant="light">{t('requests.process.draft')}</Badge>}</Group></Table.Td>
                    <Table.Td><Text size="sm">{p.published ? `v${p.published.version}` : <Text span c="dimmed" size="sm">{t('requests.process.notPublished')}</Text>}</Text></Table.Td>
                    <Table.Td><Text size="sm">{p.categories.map((id) => s.categories.find((c) => c.id === id)?.name).filter(Boolean).join(', ') || '—'}</Text></Table.Td>
                    <Table.Td><Text size="sm">{p.open.reduce((a, o) => a + o.count, 0)}</Text></Table.Td>
                    <Table.Td><Group justify="flex-end"><Button size="xs" variant="subtle" leftSection={<IconPencil size={14} />}
                      onClick={() => void navigate(`/admin/requests/processes/${p.key}`)}>{t('requests.setup.openEditor')}</Button></Group></Table.Td>
                  </Table.Tr>
                ))}
              </Table.Tbody>
            </Table>
          </Table.ScrollContainer>
        </Card>
      </Stack>
      <RequestDeadlines setup={s} />
      <RequestRules setup={s} />
      <Modal opened={newProc} onClose={() => setNewProc(false)} title={t('requests.setup.newProcess')}>
        {newProc && <NewProcessForm processes={s.processes} onDone={(key) => { setNewProc(false); if (key) void navigate(`/admin/requests/processes/${key}`) }} />}
      </Modal>
      <Modal opened={cat !== null} onClose={() => setCat(null)} title={cat === 'new' ? t('requests.setup.newCategory') : t('requests.setup.editCategory')}>
        {cat !== null && <CategoryForm setup={s} initial={cat === 'new' ? null : cat} onDone={() => setCat(null)} />}
      </Modal>
      <Modal opened={urg !== null} onClose={() => setUrg(null)} title={urg === 'new' ? t('requests.setup.newUrgency') : t('requests.setup.editUrgency')}>
        {urg !== null && <UrgencyForm setup={s} initial={urg === 'new' ? null : urg} onDone={() => setUrg(null)} />}
      </Modal>
    </Stack>
  )
}
