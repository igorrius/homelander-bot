import { Alert, Badge, Button, Card, Group, Loader, Modal, Select, Stack, Table, Text, TextInput } from '@mantine/core'
import { IconBuildingBank, IconPlus } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate } from 'react-router'
import { useCreateMeeting, useMeetings, type MeetingRow, type MeetingState } from '../../api/meetings'
import { formatDay } from '../../api/property'
import { EmptyState } from '../../components/EmptyState'
import { PageHeader } from '../../components/PageHeader'
import { PageLink } from '../../components/PageLink'
import { errorText, useApiErrors } from '../../lib/errors'
import { ModuleGate } from './ModuleOff'

const stateColor: Record<MeetingState, string> = { draft: 'gray', open: 'green', closed: 'blue', cancelled: 'red' }

export function MeetingStateBadge({ state }: { state: MeetingState }) {
  const { t } = useTranslation()
  return <Badge color={stateColor[state]} variant="light" style={{ flexShrink: 0 }}>{t(`meetings.state.${state}`)}</Badge>
}

/** Marks a rehearsal, so nobody takes it for a real voting. */
export function TrialBadge() {
  const { t } = useTranslation()
  return <Badge color="violet" variant="light" tt="none" style={{ flexShrink: 0 }}>{t('meetings.trial.badge')}</Badge>
}

function CreateForm({ meetings, onDone, onCancel }: { meetings: MeetingRow[]; onDone(id: number): void; onCancel(): void }) {
  const { t } = useTranslation()
  const create = useCreateMeeting()
  const { message, fields } = useApiErrors(create.error)
  const [title, setTitle] = useState('')
  // Next year's meeting starts from the last one.
  const [from, setFrom] = useState<string | null>(meetings[0] ? String(meetings[0].id) : null)
  return (
    <form onSubmit={(e) => {
      e.preventDefault()
      create.mutate({ title, from: Number(from ?? 0) }, { onSuccess: (m) => onDone(m.id) })
    }}>
      <Stack>
        <TextInput label={t('meetings.create.title')} placeholder={t('meetings.create.titlePlaceholder')} value={title} required maxLength={200} data-autofocus
          error={fields.title} onChange={(e) => setTitle(e.currentTarget.value)} />
        {meetings.length > 0 && (
          <Select label={t('meetings.create.from')} description={t('meetings.create.fromHint')} value={from} onChange={setFrom} clearable
            placeholder={t('meetings.create.fromNone')} data={meetings.map((m) => ({ value: String(m.id), label: m.title }))} />
        )}
        {message && <Alert color="red">{message}</Alert>}
        <Group justify="flex-end">
          <Button variant="default" onClick={onCancel}>{t('common.cancel')}</Button>
          <Button type="submit" loading={create.isPending} disabled={!title.trim()} data-testid="meeting-create">{t('meetings.create.submit')}</Button>
        </Group>
      </Stack>
    </form>
  )
}

/** General meetings in the panel: the list, newest first, and a new one (empty or a copy). */
export function MeetingsAdminPage() {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const meetings = useMeetings()
  const [creating, setCreating] = useState(false)
  const day = (d: string) => formatDay(d, i18n.language) || '—'
  return (
    <Stack>
      <PageHeader icon={IconBuildingBank} title={t('meetings.title')} description={t('meetings.description')}
        actions={<Button leftSection={<IconPlus size={16} />} onClick={() => setCreating(true)} disabled={!meetings.data} data-testid="meeting-new">{t('meetings.new')}</Button>} />
      <ModuleGate code="meetings">
        {meetings.isPending && <Loader />}
        {meetings.isError && <Alert color="red">{errorText(t, meetings.error)}</Alert>}
        {meetings.data?.length === 0 && <EmptyState icon={IconBuildingBank} title={t('meetings.empty')} hint={t('meetings.emptyHint')} />}
        {meetings.data && meetings.data.length > 0 && (
          <Card withBorder p={0} hiddenFrom="sm">
            <Stack gap={0}>
              {meetings.data.map((m, i) => (
                <Stack key={m.id} gap={4} px="md" py="sm" style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
                  <Group justify="space-between" wrap="nowrap" align="flex-start">
                    <PageLink to={`/admin/meetings/${m.id}`} fw={500}>{m.title}</PageLink>
                    <Group gap={4} justify="flex-end" style={{ flexShrink: 0 }}>{m.trial && <TrialBadge />}<MeetingStateBadge state={m.state} /></Group>
                  </Group>
                  <Text size="sm" c="dimmed">{t('meetings.col.heldOn')}: {day(m.heldOn)}</Text>
                  <Text size="sm" c="dimmed">{t('meetings.col.survey')}: {m.surveyFrom && m.surveyTo ? `${day(m.surveyFrom)} – ${day(m.surveyTo)}` : '—'}</Text>
                </Stack>
              ))}
            </Stack>
          </Card>
        )}
        {meetings.data && meetings.data.length > 0 && (
          <Card withBorder p={0} visibleFrom="sm">
            <Table.ScrollContainer minWidth={640}>
              <Table verticalSpacing="sm" highlightOnHover>
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('meetings.col.title')}</Table.Th>
                    <Table.Th>{t('meetings.col.state')}</Table.Th>
                    <Table.Th>{t('meetings.col.heldOn')}</Table.Th>
                    <Table.Th>{t('meetings.col.survey')}</Table.Th>
                    <Table.Th ta="right">{t('meetings.col.questions')}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {meetings.data.map((m) => (
                    <Table.Tr key={m.id} data-testid={`meeting-${m.id}`}>
                      <Table.Td><PageLink to={`/admin/meetings/${m.id}`} fw={500}>{m.title}</PageLink></Table.Td>
                      <Table.Td><Group gap={4} wrap="nowrap"><MeetingStateBadge state={m.state} />{m.trial && <TrialBadge />}</Group></Table.Td>
                      <Table.Td><Text size="sm">{day(m.heldOn)}</Text></Table.Td>
                      <Table.Td><Text size="sm" style={{ whiteSpace: 'nowrap' }}>{m.surveyFrom && m.surveyTo ? `${day(m.surveyFrom)} – ${day(m.surveyTo)}` : '—'}</Text></Table.Td>
                      <Table.Td ta="right"><Text size="sm">{m.questionCount}</Text></Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          </Card>
        )}
      </ModuleGate>
      <Modal opened={creating} onClose={() => setCreating(false)} title={t('meetings.create.heading')}>
        {creating && <CreateForm meetings={meetings.data ?? []} onCancel={() => setCreating(false)}
          onDone={(id) => { setCreating(false); void navigate(`/admin/meetings/${id}`) }} />}
      </Modal>
    </Stack>
  )
}
