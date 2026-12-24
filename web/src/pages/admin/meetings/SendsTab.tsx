import { Alert, Button, Card, Checkbox, Group, Loader, Modal, Select, SimpleGrid, Skeleton, Stack, Switch, Text, TextInput, Title } from '@mantine/core'
import { notifications } from '@mantine/notifications'
import { IconEye, IconPlus, IconSend, IconTrash } from '@tabler/icons-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  meetingMessagePicture, useMeetingMessages, useMeetingSections, useMeetingSends, useSaveMeetingSends, useSendMeetingNow,
  type MeetingReportPart, type MeetingSection, type MeetingSend,
} from '../../../api/meetingReports'
import type { Meeting } from '../../../api/meetings'
import { useReportPreview } from '../../../api/reports'
import { ConfirmButton } from '../../../components/ConfirmButton'
import { LabelMultiSelect } from '../../../components/LabelPicker'
import { errorText, useApiErrors } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'

const newRule = (report: MeetingReportPart): MeetingSend =>
  ({ id: 0, report, at: report === 'section' ? '20:00' : '10:00', onClose: true, active: true, labelIds: [], sections: [], lastAt: null, lastPlaces: 0, lastError: '' })

/** What a person changes, to compare. */
const print = (xs: MeetingSend[]) => JSON.stringify(xs.map((x) => [x.id, x.report, x.at, x.onClose, x.active, x.labelIds, x.sections.filter((s) => s.labelIds.length)]))

/** The messages a rule would send now, one at a time: the server draws one picture at a time. */
function PreviewModal({ id, send, onClose }: { id: number; send: number; onClose(): void }) {
  const { t } = useTranslation()
  const list = useMeetingMessages(id, send)
  const [n, setN] = useState(0)
  const m = list.data?.[n]
  return (
    <Modal opened onClose={onClose} title={t('meetings.sends.preview')} size="lg">
      {list.isPending ? <Loader /> : list.isError ? <Alert color="red">{errorText(t, list.error)}</Alert> : !m ? (
        <Alert color="orange" variant="light">{t('meetings.sends.error.no_sections')}</Alert>
      ) : (
        <Stack>
          {list.data.length > 1 && (
            <Select label={t('meetings.reports.section')} value={String(n)} allowDeselect={false} onChange={(v) => setN(Number(v))}
              data={list.data.map((x, i) => ({ value: String(i), label: x.section }))} />
          )}
          <div>
            <Text size="xs" c="dimmed">{t('meetings.sends.goesTo')}</Text>
            <Text size="sm" c={m.places.length + m.people ? undefined : 'orange'}>
              {m.places.length + m.people ? [...m.places, m.people > 0 && t('reports.post.people', { count: m.people })].filter(Boolean).join(', ') : t('meetings.sends.error.no_chats')}
            </Text>
          </div>
          <Picture path={meetingMessagePicture(id, send, n)} />
          <Text size="sm" style={{ whiteSpace: 'pre-line' }}>{m.text}</Text>
        </Stack>
      )}
    </Modal>
  )
}

function Picture({ path }: { path: string }) {
  const { t } = useTranslation()
  const p = useReportPreview([path], path)
  if (p.isError) return <Alert color="red">{errorText(t, p.error)}</Alert>
  if (!p.data) return <Skeleton w="100%" style={{ aspectRatio: '1 / 1' }} radius="md" />
  return <img src={p.data} alt={t('reports.preview')} style={{ width: '100%', aspectRatio: '1 / 1', border: '1px solid var(--mantine-color-default-border)', borderRadius: 8 }} />
}

function RuleCard({ m, x, n, sections, errors, saved, onChange, onDelete }: {
  m: Meeting; x: MeetingSend; n: number; sections: MeetingSection[]; errors: Record<string, string>; saved: boolean
  onChange(v: Partial<MeetingSend>): void; onDelete(): void
}) {
  const { t, i18n } = useTranslation()
  const [preview, setPreview] = useState(false)
  const send = useSendMeetingNow(m.id)
  const error = (k: string) => errors[`sends.${n}.${k}`]
  const code = send.error?.fields.labelIds
  const labelsOf = (key: string) => x.sections.find((s) => s.section === key)?.labelIds ?? []
  const setLabels = (key: string, labelIds: number[]) =>
    onChange({ sections: sections.map((s) => ({ section: s.key, labelIds: s.key === key ? labelIds : labelsOf(s.key) })).filter((s) => s.labelIds.length) })
  return (
    <Card withBorder data-testid={`send-${n + 1}`}>
      <Stack>
        <Group justify="space-between" align="center" wrap="nowrap">
          <Title order={3} size="h5">{t(`meetings.sends.report.${x.report}`)}</Title>
          <Switch checked={x.active} onChange={(e) => onChange({ active: e.currentTarget.checked })} label={t('meetings.sends.active')} labelPosition="left" />
        </Group>
        <Text size="sm" c="dimmed">{t(`meetings.reports.hint.${x.report}`)}</Text>
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          <TextInput type="time" label={t('meetings.sends.at')} description={t('meetings.sends.atHint')} value={x.at} error={error('at')}
            onChange={(e) => onChange({ at: e.currentTarget.value })} />
          {x.report !== 'section' && !m.trial && (
            <LabelMultiSelect label={t('reports.post.labels')} description={t('meetings.sends.labelsHint')} value={x.labelIds} error={error('labelIds')} reaching
              onChange={(labelIds) => onChange({ labelIds })} />
          )}
        </SimpleGrid>
        {x.report === 'section' && (
          <div>
            <Text size="sm" fw={500}>{t('meetings.sends.sections')}</Text>
            <Text size="xs" c="dimmed" mb="xs">{t('meetings.sends.sectionsHint')}</Text>
            <SimpleGrid cols={{ base: 1, sm: 2 }}>
              {sections.map((s) => <LabelMultiSelect key={s.key} label={s.name} value={labelsOf(s.key)} reaching onChange={(ids) => setLabels(s.key, ids)} />)}
            </SimpleGrid>
            {error('sections') && <Text size="xs" c="red" mt={4}>{error('sections')}</Text>}
          </div>
        )}
        <Checkbox checked={x.onClose} onChange={(e) => onChange({ onClose: e.currentTarget.checked })} label={t('meetings.sends.onClose')} />
        {x.lastAt && (
          <Text size="xs" c={x.lastError ? 'orange' : 'dimmed'}>
            {t('meetings.sends.last', { at: formatDateTime(x.lastAt, i18n.language) })} {x.lastError ? t(`meetings.sends.error.${x.lastError}`) : t('meetings.sends.reached', { count: x.lastPlaces })}
          </Text>
        )}
        {send.isError && <Alert color="red">{code ? t(`meetings.sends.error.${code}`) : errorText(t, send.error)}</Alert>}
        <SimpleGrid cols={{ base: 1, sm: 3 }} spacing="xs">
          <Button variant="default" leftSection={<IconEye size={16} />} disabled={!saved || m.state === 'draft'} onClick={() => setPreview(true)}>{t('meetings.sends.preview')}</Button>
          <ConfirmButton variant="light" leftSection={<IconSend size={16} />} disabled={!saved || m.state === 'draft'} loading={send.isPending} message={t('meetings.sends.nowConfirm')}
            onConfirm={() => send.mutate(x.id, { onSuccess: (r) => notifications.show({ message: t('meetings.sends.reached', { count: r.chats }), color: 'green' }) })}>
            {t('meetings.sends.now')}
          </ConfirmButton>
          <Button variant="light" color="red" leftSection={<IconTrash size={16} />} onClick={onDelete}>{t('meetings.sends.delete')}</Button>
        </SimpleGrid>
      </Stack>
      {preview && <PreviewModal id={m.id} send={x.id} onClose={() => setPreview(false)} />}
    </Card>
  )
}

/** Which reports go to which chats and when. edited lives in the page, so another tab doesn't lose it; null: as saved. */
export function SendsTab({ m, edited, onEdit }: { m: Meeting; edited: MeetingSend[] | null; onEdit(xs: MeetingSend[] | null): void }) {
  const { t } = useTranslation()
  const rules = useMeetingSends(m.id)
  const sections = useMeetingSections(m.id)
  const save = useSaveMeetingSends(m.id)
  const { message, fields } = useApiErrors(save.error)
  const dirty = edited !== null && print(edited) !== print(rules.data ?? [])
  useEffect(() => {
    if (!dirty) return
    const warn = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])
  if (rules.isPending || sections.isPending) return <Loader />
  if (rules.isError || sections.isError) return <Alert color="red">{errorText(t, rules.error ?? sections.error)}</Alert>
  const xs = dirty ? edited : rules.data
  const change = (next: MeetingSend[]) => { save.reset(); onEdit(next) }
  const kinds: MeetingReportPart[] = sections.data.length ? ['all', 'section', 'public'] : ['all', 'public']
  return (
    <Stack>
      <Text size="sm">{t(m.trial ? 'meetings.sends.trial' : 'meetings.sends.intro')}</Text>
      {m.state === 'draft' && <Text size="sm" c="dimmed">{t('meetings.sends.draft')}</Text>}
      {xs.map((x, n) => (
        <RuleCard key={x.id || `new-${n}`} m={m} x={x} n={n} sections={sections.data} errors={fields} saved={!dirty}
          onChange={(v) => change(xs.map((o, i) => (i === n ? { ...o, ...v } : o)))} onDelete={() => change(xs.filter((_, i) => i !== n))} />
      ))}
      <Card withBorder>
        <Stack gap="xs">
          <Text size="sm" fw={500}>{t('meetings.sends.add')}</Text>
          <SimpleGrid cols={{ base: 1, sm: kinds.length }}>
            {kinds.map((k) => (
              <Button key={k} variant="light" leftSection={<IconPlus size={16} />} onClick={() => change([...xs, newRule(k)])}>{t(`meetings.sends.report.${k}`)}</Button>
            ))}
          </SimpleGrid>
        </Stack>
      </Card>
      {dirty && (
        <Card withBorder shadow="md" p="sm" style={{ position: 'sticky', bottom: 12, zIndex: 3 }} data-testid="sends-bar">
          <Stack gap="xs">
            {save.isError && <Text size="sm" c="red">{message ?? t('meetings.formErrors')}</Text>}
            <Group justify="space-between">
              <Text size="sm">{t('meetings.unsaved')}</Text>
              <Group gap="xs">
                <Button variant="default" onClick={() => { save.reset(); onEdit(null) }}>{t('meetings.discard')}</Button>
                <Button loading={save.isPending} data-testid="sends-save"
                  onClick={() => save.mutate(xs, { onSuccess: () => { onEdit(null); notifications.show({ message: t('common.saved'), color: 'green' }) } })}>{t('common.save')}</Button>
              </Group>
            </Group>
          </Stack>
        </Card>
      )}
    </Stack>
  )
}
