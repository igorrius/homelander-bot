import { Alert, Anchor, Button, Card, Group, List, Loader, Modal, SimpleGrid, Stack, Tabs, Text, Textarea, TextInput, Title } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconCircleCheck, IconFileText, IconBuildingBank, IconListNumbers, IconPlayerPlay, IconSettings, IconTrash, IconUsers, IconX } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useNavigate, useParams } from 'react-router'
import {
  useCancelMeeting, useDeleteMeeting, useMeeting, useSaveMeeting, useStartMeeting, type Meeting, type MeetingDraft, type MeetingIssue,
} from '../../api/meetings'
import { BackLink } from '../../components/BackLink'
import { ConfirmButton } from '../../components/ConfirmButton'
import { CountBadge } from '../../components/CountBadge'
import { DayInput } from '../../components/DayInput'
import { PageHeader } from '../../components/PageHeader'
import { formatArea } from '../../lib/area'
import { errorText, useApiErrors } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { MarkdownArea } from './meetings/MarkdownArea'
import { withKey, type EditedQuestion } from './meetings/editedQuestion'
import { QuestionsTab } from './meetings/QuestionsTab'
import { SettingsTab } from './meetings/SettingsTab'
import { SheetTab } from './meetings/SheetTab'
import { VotersTab } from './meetings/VotersTab'
import { MeetingStateBadge } from './MeetingsAdminPage'
import { ModuleGate } from './ModuleOff'

type Tab = 'meeting' | 'questions' | 'settings' | 'sheet' | 'voters'
type Edited = Omit<MeetingDraft, 'questions'> & { questions: EditedQuestion[] }

const edited = (m: Meeting): Edited => ({
  title: m.title, organisation: m.organisation, heldOn: m.heldOn, heldAt: m.heldAt, place: m.place, surveyFrom: m.surveyFrom, surveyTo: m.surveyTo,
  intro: m.intro, surveyor: m.surveyor, settings: m.settings, questions: m.questions.map(withKey),
})

const draftOf = (e: Edited): MeetingDraft => ({ ...e, questions: e.questions.map(({ key: _key, ...q }) => q) })

/** What the draft says, to compare: links to files are signed anew each time. */
const print = (d: MeetingDraft) => JSON.stringify({ ...d, questions: d.questions.map((q) => ({ ...q, files: q.files.map((f) => f.id) })) })

/** Where an issue is fixed. */
const issueTab = (i: MeetingIssue): Tab | '/admin/property' | '/admin/stock' => {
  if (i.question > 0 || i.code === 'no_questions') return 'questions'
  if (i.code === 'no_premises') return 'settings'
  if (i.code === 'no_area') return '/admin/stock'
  if (['unconfirmed', 'pending', 'shares_over', 'property_off'].includes(i.code)) return '/admin/property'
  return 'meeting'
}

function Readiness({ m, dirty, onGo }: { m: Meeting; dirty: boolean; onGo(i: MeetingIssue): void }) {
  const { t } = useTranslation()
  const start = useStartMeeting(m.id)
  const blocks = m.issues.filter((i) => i.blocks)
  const notes = m.issues.filter((i) => !i.blocks)
  const list = (items: MeetingIssue[]) => (
    <List size="sm" spacing={4}>
      {items.map((i) => (
        <List.Item key={`${i.code}-${i.question}`}>
          <Anchor component="button" type="button" size="sm" ta="left" style={{ verticalAlign: 'top' }} onClick={() => onGo(i)}>
            {i.question > 0 && `${t('meetings.issues.question', { n: i.question })}: `}
            {t(`meetings.issue.${i.code}`, { count: i.count, names: i.names.join(', ') + (i.count > i.names.length ? '…' : '') })}
          </Anchor>
        </List.Item>
      ))}
    </List>
  )
  return (
    <Card withBorder data-testid="readiness">
      <Stack gap="sm">
        <Group justify="space-between" align="center">
          <Group gap="xs">
            {m.ready && <IconCircleCheck size={20} color="var(--mantine-color-green-6)" />}
            <Title order={3} size="h5">{t(m.ready ? 'meetings.issues.ready' : 'meetings.issues.title', { count: blocks.length })}</Title>
          </Group>
          <ConfirmButton leftSection={<IconPlayerPlay size={16} />} disabled={!m.ready || dirty} loading={start.isPending} message={
            <Stack gap="xs" mb="lg">
              <Text>{t('meetings.start.confirm')}</Text>
              <Text>{t('meetings.start.confirmVotes', { votes: m.roll.votes, premises: m.roll.premises })}</Text>
            </Stack>
          } onConfirm={() => start.mutate(m.rev, { onSuccess: () => notifications.show({ message: t('meetings.start.done'), color: 'green' }) })}>
            {t('meetings.start.button')}
          </ConfirmButton>
        </Group>
        {blocks.length > 0 && list(blocks)}
        {notes.length > 0 && (
          <Stack gap={4}>
            <Text size="sm" c="dimmed">{t('meetings.issues.notes')}</Text>
            {list(notes)}
          </Stack>
        )}
        {m.ready && dirty && <Text size="sm" c="dimmed">{t('meetings.start.saveFirst')}</Text>}
        {start.isError && <Alert color="red">{start.error.code === 'conflict' ? t('meetings.conflict') : errorText(t, start.error)}</Alert>}
      </Stack>
    </Card>
  )
}

function Stats({ m }: { m: Meeting }) {
  const { t, i18n } = useTranslation()
  const r = m.roll
  const pct = r.area > 0 ? new Intl.NumberFormat(i18n.language, { maximumFractionDigits: 1 }).format((r.weight * 100) / r.area) : '0'
  const cells: [string, string, string][] = [
    ['premises', String(r.premises), t('meetings.stats.premisesNote')],
    ['area', formatArea(r.area, i18n.language), t('meetings.stats.areaNote')],
    ['confirmed', String(r.confirmed), t('meetings.stats.confirmedNote', { of: r.premises })],
    ['weight', `${pct} %`, formatArea(r.weight, i18n.language)],
  ]
  return (
    <SimpleGrid cols={{ base: 2, md: 4 }}>
      {cells.map(([k, v, note]) => (
        <Card key={k} withBorder>
          <Text size="xs" c="dimmed">{t(`meetings.stats.${k}`)}</Text>
          <Text fw={700} size="xl">{v}</Text>
          <Text size="xs" c="dimmed">{note}</Text>
        </Card>
      ))}
    </SimpleGrid>
  )
}

function Editor({ m }: { m: Meeting }) {
  const { t, i18n } = useTranslation()
  const navigate = useNavigate()
  const save = useSaveMeeting(m.id)
  const cancel = useCancelMeeting(m.id)
  const del = useDeleteMeeting()
  const [d, setD] = useState<Edited>(() => edited(m))
  const [tab, setTab] = useState<Tab>(m.state === 'draft' ? 'meeting' : 'voters')
  const [opened, setOpened] = useState<string | null>(null)
  const [cancelling, cancelModal] = useDisclosure(false)
  const [reason, setReason] = useState('')
  const { message, fields } = useApiErrors(save.error)
  const readOnly = m.state !== 'draft'
  const dirty = !readOnly && print(draftOf(d)) !== print(draftOf(edited(m)))
  const set = (v: Partial<Edited>) => setD((x) => ({ ...x, ...v }))
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const submit = () => save.mutate({ rev: m.rev, draft: draftOf(d) }, {
    onSuccess: (x) => {
      const at = d.questions.findIndex((q) => q.key === opened)
      const next = edited(x)
      setD(next)
      if (at >= 0) setOpened(next.questions[at]?.key ?? null)
      notifications.show({ message: t('common.saved'), color: 'green' })
    },
  })
  const go = (i: MeetingIssue) => {
    const to = issueTab(i)
    if (to.startsWith('/')) return void navigate(to)
    setTab(to as Tab)
    if (i.question > 0) setOpened(d.questions[i.question - 1]?.key ?? null)
  }
  const wrong = (tb: Tab) => Object.keys(fields).some((k) =>
    tb === (k.startsWith('questions') ? 'questions' : k.startsWith('settings') ? 'settings' : 'meeting'))
  const text = (k: 'title' | 'organisation' | 'place' | 'surveyor', hint?: string, required = false) => (
    <TextInput label={t(`meetings.form.${k}`)} description={hint} value={d[k]} maxLength={200} required={required} disabled={readOnly} error={fields[k]}
      onChange={(e) => set({ [k]: e.currentTarget.value })} />
  )

  return (
    <Stack>
      <PageHeader icon={IconBuildingBank} title={m.title} description={<Group gap="xs" component="span"><MeetingStateBadge state={m.state} />
        {m.startedAt && <span>{t('meetings.startedAt', { at: formatDateTime(m.startedAt, i18n.language) })}</span>}</Group>}
        actions={
          m.state === 'draft' ? (
            <ConfirmButton color="red" variant="light" leftSection={<IconTrash size={16} />} message={t('meetings.deleteConfirm')} loading={del.isPending}
              onConfirm={() => del.mutate(m.id, { onSuccess: () => navigate('/admin/meetings') })}>{t('meetings.delete')}</ConfirmButton>
          ) : m.state === 'open' ? (
            <Button color="red" variant="light" leftSection={<IconX size={16} />} onClick={cancelModal.open}>{t('meetings.cancel.button')}</Button>
          ) : undefined
        } />
      {m.state === 'cancelled' && <Alert color="red" variant="light">{t('meetings.cancel.because', { reason: m.cancelReason })}</Alert>}
      {m.state === 'open' && <Alert color="green" variant="light">{t('meetings.openNote')}</Alert>}
      {del.isError && <Alert color="red">{errorText(t, del.error)}</Alert>}
      <Stats m={m} />
      {m.state === 'draft' && <Readiness m={m} dirty={dirty} onGo={go} />}
      <Tabs value={tab} onChange={(v) => setTab(v as Tab)} keepMounted={false}>
        <Tabs.List mb="md" style={{ overflowX: 'auto', overflowY: 'hidden', flexWrap: 'nowrap' }}>
          <Tabs.Tab value="meeting" leftSection={<IconFileText size={16} />} color={wrong('meeting') ? 'red' : undefined}>{t('meetings.tabs.meeting')}</Tabs.Tab>
          <Tabs.Tab value="questions" leftSection={<IconListNumbers size={16} />} color={wrong('questions') ? 'red' : undefined}
            rightSection={d.questions.length > 0 && <CountBadge n={d.questions.length} variant="light" />}>{t('meetings.tabs.questions')}</Tabs.Tab>
          <Tabs.Tab value="settings" leftSection={<IconSettings size={16} />} color={wrong('settings') ? 'red' : undefined}>{t('meetings.tabs.settings')}</Tabs.Tab>
          <Tabs.Tab value="sheet" leftSection={<IconFileText size={16} />}>{t('meetings.tabs.sheet')}</Tabs.Tab>
          <Tabs.Tab value="voters" leftSection={<IconUsers size={16} />}
            rightSection={m.roll.votes > 0 && <CountBadge n={m.roll.votes} variant="light" />}>{t('meetings.tabs.voters')}</Tabs.Tab>
        </Tabs.List>
        <Tabs.Panel value="meeting">
          <Card withBorder>
            <Stack>
              {text('title', t('meetings.form.titleHint'), true)}
              {text('organisation', t('meetings.form.organisationHint'))}
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <DayInput label={t('meetings.form.heldOn')} value={d.heldOn} disabled={readOnly} error={fields.heldOn} onChange={(v) => set({ heldOn: v })} />
                <TextInput type="time" label={t('meetings.form.heldAt')} value={d.heldAt} disabled={readOnly} error={fields.heldAt}
                  onChange={(e) => set({ heldAt: e.currentTarget.value })} />
                {text('place')}
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, sm: 3 }}>
                <DayInput label={t('meetings.form.surveyFrom')} value={d.surveyFrom} disabled={readOnly} error={fields.surveyFrom} onChange={(v) => set({ surveyFrom: v })} />
                <DayInput label={t('meetings.form.surveyTo')} value={d.surveyTo} disabled={readOnly} error={fields.surveyTo} onChange={(v) => set({ surveyTo: v })} />
                {text('surveyor')}
              </SimpleGrid>
              <Text size="xs" c="dimmed">{t('meetings.form.surveyHint')}</Text>
              <MarkdownArea label={t('meetings.form.intro')} description={t('meetings.form.introHint')} value={d.intro} minRows={3} maxRows={16} maxLength={4000}
                disabled={readOnly} error={fields.intro} onChange={(v) => set({ intro: v })} />
            </Stack>
          </Card>
        </Tabs.Panel>
        <Tabs.Panel value="questions">
          <QuestionsTab questions={d.questions} onChange={(questions) => set({ questions })} opened={opened} onOpened={setOpened} errors={fields} readOnly={readOnly} />
        </Tabs.Panel>
        <Tabs.Panel value="settings"><SettingsTab value={d.settings} onChange={(settings) => set({ settings })} errors={fields} readOnly={readOnly} /></Tabs.Panel>
        <Tabs.Panel value="sheet"><SheetTab m={m} dirty={dirty} /></Tabs.Panel>
        <Tabs.Panel value="voters"><VotersTab m={m} /></Tabs.Panel>
      </Tabs>
      {(dirty || save.isError) && (
        <Card withBorder shadow="md" p="sm" style={{ position: 'sticky', bottom: 12, zIndex: 3 }} data-testid="save-bar">
          <Stack gap="xs">
            {save.isError && (
              <Text size="sm" c="red">{save.error.code === 'conflict' ? t('meetings.conflict') : (message ?? t('meetings.formErrors'))}</Text>
            )}
            <Group justify="space-between">
              <Text size="sm">{t('meetings.unsaved')}</Text>
              <Group gap="xs">
                <Button variant="default" onClick={() => { setD(edited(m)); save.reset() }}>{t('meetings.discard')}</Button>
                <Button onClick={submit} loading={save.isPending} disabled={!d.title.trim()} data-testid="meeting-save">{t('common.save')}</Button>
              </Group>
            </Group>
          </Stack>
        </Card>
      )}
      <Modal opened={cancelling} onClose={cancelModal.close} title={t('meetings.cancel.button')}>
        <Stack>
          <Text size="sm">{t('meetings.cancel.hint')}</Text>
          <Textarea label={t('meetings.cancel.reason')} value={reason} maxLength={500} autosize minRows={2} required onChange={(e) => setReason(e.currentTarget.value)} />
          {cancel.isError && <Alert color="red">{errorText(t, cancel.error)}</Alert>}
          <Group justify="flex-end">
            <Button color="red" disabled={!reason.trim()} loading={cancel.isPending} onClick={() => cancel.mutate(reason, { onSuccess: cancelModal.close })}>{t('meetings.cancel.button')}</Button>
          </Group>
        </Stack>
      </Modal>
    </Stack>
  )
}

/** A general meeting: its agenda, the voting's settings, the sheet and who votes. */
export function MeetingPage() {
  const { t } = useTranslation()
  const id = Number(useParams().id)
  const m = useMeeting(id)
  return (
    <Stack>
      <BackLink to="/admin/meetings">{t('meetings.title')}</BackLink>
      <ModuleGate code="meetings">
        {m.isPending && <Loader />}
        {m.isError && <Alert color="red">{errorText(t, m.error)}</Alert>}
        {m.data && <Editor key={`${m.data.id}-${m.data.state}`} m={m.data} />}
      </ModuleGate>
    </Stack>
  )
}
