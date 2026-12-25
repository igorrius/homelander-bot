import { Alert, Button, Card, Group, Modal, SimpleGrid, Stack, Text, TextInput } from '@mantine/core'
import { useMediaQuery } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconFileText, IconListDetails, IconSignature } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { protocolURL, useSaveProtocol, useSendProtocol, voteListURL, type Meeting, type MeetingProtocol } from '../../../api/meetings'
import { DayInput } from '../../../components/DayInput'
import { PageLink } from '../../../components/PageLink'
import { useApiErrors } from '../../../lib/errors'
import { useModuleOn } from '../../../lib/modules'
import { useCan } from '../../../lib/permissions'
import { PeopleMultiSelect } from '../SignaturesAdminPage'
import { MarkdownArea } from './MarkdownArea'

function SendForm({ m, onDone }: { m: Meeting; onDone(): void }) {
  const { t, i18n } = useTranslation()
  const send = useSendProtocol(m.id)
  const { message, fields } = useApiErrors(send.error)
  const [people, setPeople] = useState<{ id: number; name: string }[]>([])
  return (
    <Stack>
      <Text size="sm">{t('meetings.protocol.sendHint')}</Text>
      <PeopleMultiSelect label={t('meetings.protocol.who')} value={people} onChange={setPeople} error={fields.userIds ?? fields.signers} />
      {message && <Alert color="red">{message}</Alert>}
      <Group justify="flex-end">
        <Button disabled={people.length === 0} loading={send.isPending} data-testid="protocol-send"
          onClick={() => send.mutate({ userIds: people.map((p) => p.id), lang: i18n.language }, { onSuccess: () => { notifications.show({ message: t('meetings.protocol.sent'), color: 'green' }); onDone() } })}>
          {t('meetings.protocol.send')}</Button>
      </Group>
    </Stack>
  )
}

/** The protocol: what the board adds to it, the PDF with the list of who voted how, and sending it for signature. */
export function ProtocolTab({ m, edited, onEdit }: { m: Meeting; edited: MeetingProtocol | null; onEdit(p: MeetingProtocol | null): void }) {
  const { t, i18n } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const seesVotes = useCan('meetings.votes')
  const signs = useCan('signatures.manage')
  const signingOn = useModuleOn('signatures')
  const save = useSaveProtocol(m.id)
  const { message, fields } = useApiErrors(save.error)
  const [sending, setSending] = useState(false)
  const p = edited ?? m.protocol
  const dirty = edited !== null && JSON.stringify({ ...edited, documentId: 0 }) !== JSON.stringify({ ...m.protocol, documentId: 0 })
  const set = (v: Partial<MeetingProtocol>) => onEdit({ ...p, ...v })
  const maySend = m.state === 'closed' && signs && signingOn
  return (
    <Stack>
      <Card withBorder>
        <Stack>
          <Text size="sm">{t('meetings.protocol.hint')} {t('meetings.protocol.emptyHint')}</Text>
          <SimpleGrid cols={{ base: 1, sm: 2 }}>
            <TextInput label={t('meetings.protocol.number')} value={p.number} maxLength={30} error={fields.number} onChange={(e) => set({ number: e.currentTarget.value })} />
            <DayInput label={t('meetings.protocol.date')} value={p.date} error={fields.date} onChange={(v) => set({ date: v })} />
            <TextInput label={t('meetings.protocol.chair')} value={p.chair} maxLength={200} error={fields.chair} onChange={(e) => set({ chair: e.currentTarget.value })} />
            <TextInput label={t('meetings.protocol.secretary')} value={p.secretary} maxLength={200} error={fields.secretary} onChange={(e) => set({ secretary: e.currentTarget.value })} />
          </SimpleGrid>
          <MarkdownArea label={t('meetings.protocol.course')} description={t('meetings.protocol.courseHint')} value={p.course} minRows={4} maxRows={20} maxLength={20000}
            error={fields.course} onChange={(v) => set({ course: v })} />
          {message && <Alert color="red">{message}</Alert>}
          <Group justify="flex-end">
            {dirty && <Button variant="default" onClick={() => { onEdit(null); save.reset() }}>{t('meetings.discard')}</Button>}
            <Button disabled={!dirty} loading={save.isPending} data-testid="protocol-save"
              onClick={() => save.mutate(p, { onSuccess: () => { onEdit(null); notifications.show({ message: t('common.saved'), color: 'green' }) } })}>{t('common.save')}</Button>
          </Group>
        </Stack>
      </Card>
      <Card withBorder>
        <Stack gap="sm">
          {m.state === 'open' && <Text size="sm">{t('meetings.protocol.draft')}</Text>}
          {dirty && <Text size="sm" c="orange">{t('meetings.protocol.unsaved')}</Text>}
          <SimpleGrid cols={{ base: 1, sm: maySend ? 3 : 2 }}>
            <Button component="a" href={protocolURL(m.id, i18n.language)} target="_blank" rel="noopener" leftSection={<IconFileText size={16} />} data-testid="protocol-pdf">{t('meetings.protocol.pdf')}</Button>
            {seesVotes && <Button component="a" href={voteListURL(m.id, i18n.language)} target="_blank" rel="noopener" variant="light" leftSection={<IconListDetails size={16} />}
              data-testid="vote-list">{t('meetings.protocol.list')}</Button>}
            {maySend && <Button variant="light" disabled={dirty} leftSection={<IconSignature size={16} />} onClick={() => setSending(true)} data-testid="protocol-send-open">
              {t(m.protocol.documentId ? 'meetings.protocol.again' : 'meetings.protocol.send')}</Button>}
          </SimpleGrid>
          {seesVotes && <Text size="sm" c="dimmed">{t('meetings.protocol.listNote')}</Text>}
          {m.protocol.documentId > 0 && (
            <Alert color="green" variant="light">{t('meetings.protocol.sent')}{' '}
              {signs && <PageLink to={`/admin/signatures/${m.protocol.documentId}`} size="sm">{t('meetings.protocol.open')}</PageLink>}</Alert>
          )}
        </Stack>
      </Card>
      <Modal opened={sending} onClose={() => setSending(false)} title={t('meetings.protocol.send')} size="lg" fullScreen={phone}>
        {sending && <SendForm m={m} onDone={() => setSending(false)} />}
      </Modal>
    </Stack>
  )
}
