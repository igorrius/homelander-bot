import { Alert, Anchor, Badge, Button, Card, Group, Loader, Modal, Pagination, Select, SimpleGrid, Stack, Text, Textarea, TextInput } from '@mantine/core'
import { useDebouncedValue, useMediaQuery } from '@mantine/hooks'
import { IconDownload, IconFile, IconPlus, IconSearch } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { ballotBundleURL, ballotCopyURL, uploadScan, useAddScans, useAnnulBallot, useBallots, votersPage, type Ballot, type Meeting, type MeetingFile } from '../../../api/meetings'
import { formatDay } from '../../../api/property'
import { FilesPicker } from '../../../components/FilesPicker'
import { formatArea } from '../../../lib/area'
import { errorText } from '../../../lib/errors'
import { formatDateTime } from '../../../lib/format'
import { premiseLabel } from '../../../lib/premises'
import { BallotForm } from './BallotForm'
import { CountersignCard } from './CountersignCard'

function BallotDetails({ m, b, onClose }: { m: Meeting; b: Ballot; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const annul = useAnnulBallot(m.id)
  const scans = useAddScans(m.id)
  const [annulling, setAnnulling] = useState(false)
  const [reason, setReason] = useState('')
  const [files, setFiles] = useState<MeetingFile[]>([])
  const live = m.state === 'open' && !b.annulledAt
  const answer = new Map(b.answers.map((a) => [a.questionId, a.answer]))
  const facts: [string, string][] = [
    [t('meetings.ballot.signedOn'), formatDay(b.signedOn, i18n.language) || '—'],
    [t('meetings.voters.weight'), formatArea(b.weight, i18n.language)],
    [t('meetings.ballot.enteredAt'), formatDateTime(b.createdAt, i18n.language)],
    ...(b.electronic && !b.annulledAt && !b.invalid ? [[t('meetings.countersign.title'), t(`meetings.countersign.status.${b.countersign || 'none'}`)] as [string, string]] : []),
    ...(b.signer ? [[t('meetings.ballot.signer'), b.signer] as [string, string]] : []),
    ...(b.document ? [[t('meetings.ballot.document'), b.document] as [string, string]] : []),
    ...(b.note ? [[t('meetings.ballot.note'), b.note] as [string, string]] : []),
  ]
  return (
    <Stack>
      {b.annulledAt && <Alert color="red" variant="light">{t('meetings.ballot.annulledBecause', { reason: b.annulReason === 'replaced' ? t('meetings.ballot.replaced') : b.annulReason })}</Alert>}
      {b.invalid && <Alert color="orange" variant="light">{t('meetings.ballot.invalidBecause', { reason: t(`meetings.invalid.${b.invalid}`) })}</Alert>}
      {b.shares.map((s, i) => (
        <div key={i}>
          <Text fw={600}>{s.house ? `${s.house}, ` : ''}{premiseLabel(t, s)}</Text>
          <Text size="sm">{s.owner}, {t('meetings.voters.share').toLowerCase()} {s.share}</Text>
        </div>
      ))}
      <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="sm">
        {facts.map(([k, v]) => <div key={k}><Text size="xs" c="dimmed">{k}</Text><Text size="sm">{v}</Text></div>)}
      </SimpleGrid>
      {b.answers.length > 0 && (
        <Card withBorder p={0}>
          {m.questions.map((q, i) => ({ q, n: i + 1 })).filter(({ q }) => answer.has(q.id)).map(({ q, n }, i) => (
            <Group key={q.id} justify="space-between" wrap="nowrap" align="flex-start" px="sm" py={6} style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
              <Text size="sm" style={{ minWidth: 0 }}>{n}. {q.title}</Text>
              <Text size="sm" fw={600} style={{ flexShrink: 0 }}>{m.settings.answers[answer.get(q.id)!]}</Text>
            </Group>
          ))}
        </Card>
      )}
      {b.files.length > 0 && (
        <Group gap="sm">
          {b.files.map((f) => <Anchor key={f.id} href={f.url} target="_blank" rel="noopener" size="sm"><Group gap={4} wrap="nowrap"><IconFile size={14} />{f.name}</Group></Anchor>)}
        </Group>
      )}
      {b.electronic && (
        <Group gap="md">
          <Anchor href={ballotCopyURL(m.id, b.id, i18n.language)} target="_blank" rel="noopener" size="sm"><Group gap={4} wrap="nowrap"><IconFile size={14} />{t('meetings.ballot.copy')}</Group></Anchor>
          <Anchor href={ballotBundleURL(m.id, b.id)} size="sm"><Group gap={4} wrap="nowrap"><IconDownload size={14} />{t('meetings.ballot.bundle')}</Group></Anchor>
        </Group>
      )}
      {live && !b.electronic && (
        <FilesPicker files={files} onChange={setFiles} upload={uploadScan} label={t('meetings.ballot.scan')} />
      )}
      {files.length > 0 && <Group><Button size="xs" loading={scans.isPending} onClick={() => scans.mutate({ ballot: b.id, fileIds: files.map((f) => f.id) }, { onSuccess: onClose })}>{t('meetings.ballot.saveScans')}</Button></Group>}
      {scans.isError && <Text size="sm" c="red">{errorText(t, scans.error)}</Text>}
      {live && (annulling ? (
        <Stack gap="xs">
          <Textarea label={t('meetings.ballot.annulReason')} description={t('meetings.ballot.annulHint')} value={reason} maxLength={500} autosize minRows={2} required
            onChange={(e) => setReason(e.currentTarget.value)} />
          {annul.isError && <Text size="sm" c="red">{errorText(t, annul.error)}</Text>}
          <Group justify="flex-end">
            <Button variant="default" onClick={() => setAnnulling(false)}>{t('common.cancel')}</Button>
            <Button color="red" disabled={!reason.trim()} loading={annul.isPending} onClick={() => annul.mutate({ ballot: b.id, reason }, { onSuccess: onClose })}>{t('meetings.ballot.annul')}</Button>
          </Group>
        </Stack>
      ) : <Group justify="flex-end"><Button color="red" variant="light" onClick={() => setAnnulling(true)}>{t('meetings.ballot.annul')}</Button></Group>)}
    </Stack>
  )
}

const filters = ['all', 'counted', 'electronic', 'no_scan', 'invalid', 'annulled'] as const

/** The votes entered: who voted how. Only for people with the meetings.votes permission. */
export function BallotsTab({ m }: { m: Meeting }) {
  const { t, i18n } = useTranslation()
  const phone = useMediaQuery('(max-width: 48em)')
  const [q, setQ] = useState('')
  const [state, setState] = useState<string>('all')
  const [page, setPage] = useState(1)
  const [adding, setAdding] = useState(false)
  const [shown, setShown] = useState<Ballot | null>(null)
  const [search] = useDebouncedValue(q.trim(), 300)
  const list = useBallots(m.id, search, state === 'all' ? '' : state, page)
  const items = list.data?.items ?? []
  const status = (b: Ballot): [string, string] => b.annulledAt ? ['red', t('meetings.ballot.status.annulled')] : b.invalid ? ['orange', t('meetings.ballot.status.invalid')]
    : b.way === 'sheet' && !b.electronic && b.files.length === 0 ? ['yellow', t('meetings.ballot.status.noScan')] : ['teal', t('meetings.ballot.status.counted')]
  return (
    <Stack>
      <CountersignCard m={m} />
      <Group justify="space-between" gap="sm" align="flex-end">
        <Group gap="sm" style={{ flex: '1 1 auto' }}>
          <TextInput value={q} onChange={(e) => { setQ(e.currentTarget.value); setPage(1) }} leftSection={<IconSearch size={16} />} w={{ base: '100%', sm: 280 }}
            placeholder={t('meetings.voters.search')} aria-label={t('meetings.voters.search')} />
          <Select value={state} onChange={(v) => { setState(v ?? 'all'); setPage(1) }} allowDeselect={false} w={{ base: '100%', sm: 200 }} aria-label={t('meetings.ballot.filter')}
            data={filters.map((v) => ({ value: v, label: t(`meetings.ballot.filters.${v}`) }))} />
        </Group>
        {m.state === 'open' && <Button leftSection={<IconPlus size={16} />} onClick={() => setAdding(true)} fullWidth={phone} data-testid="ballot-add">{t('meetings.ballot.add')}</Button>}
      </Group>
      {list.isPending && <Loader />}
      {list.isError && <Alert color="red">{errorText(t, list.error)}</Alert>}
      {list.data && items.length === 0 && <Card withBorder><Text size="sm" c="dimmed">{t(search || state !== 'all' ? 'meetings.voters.notFound' : 'meetings.ballot.none')}</Text></Card>}
      {items.length > 0 && (
        <Card withBorder p={0}>
          {items.map((b, i) => {
            const [color, label] = status(b)
            return (
              <Group key={b.id} justify="space-between" wrap="nowrap" px="md" py="sm" data-clickable onClick={() => setShown(b)} data-testid={`ballot-${b.id}`}
                style={i > 0 ? { borderTop: '1px solid var(--mantine-color-default-border)' } : undefined}>
                <div style={{ minWidth: 0 }}>
                  <Anchor component="button" type="button" size="sm" ta="left">{b.shares.map((s) => premiseLabel(t, s)).join(', ')}</Anchor>
                  <Text size="sm">{b.shares[0]?.owner}</Text>
                  <Text size="xs" c="dimmed">{t(`meetings.ballot.way.${b.electronic ? 'electronic' : b.way}`)}{b.signedOn && `, ${formatDay(b.signedOn, i18n.language)}`}</Text>
                </div>
                <Stack gap={4} align="flex-end" style={{ flexShrink: 0 }}>
                  <Text size="sm" fw={500} td={b.annulledAt || b.invalid ? 'line-through' : undefined}>{formatArea(b.weight, i18n.language)}</Text>
                  <Badge color={color} variant="light" tt="none">{label}</Badge>
                </Stack>
              </Group>
            )
          })}
        </Card>
      )}
      {list.data && list.data.total > votersPage && (
        <Group justify="center"><Pagination value={page} onChange={setPage} total={Math.ceil(list.data.total / votersPage)} /></Group>
      )}
      <Modal opened={adding} onClose={() => setAdding(false)} title={t('meetings.ballot.add')} size="lg" fullScreen={phone}>
        {adding && <BallotForm m={m} onClose={() => setAdding(false)} />}
      </Modal>
      <Modal opened={!!shown} onClose={() => setShown(null)} title={t('meetings.ballot.title')} size="lg" fullScreen={phone}>
        {shown && <BallotDetails m={m} b={shown} onClose={() => setShown(null)} />}
      </Modal>
    </Stack>
  )
}
