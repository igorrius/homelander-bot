import { ActionIcon, Alert, Anchor, Badge, Button, Card, Checkbox, Group, Loader, SegmentedControl, Select, SimpleGrid, Stack, Text, TextInput, UnstyledButton } from '@mantine/core'
import { useDebouncedValue } from '@mantine/hooks'
import { notifications } from '@mantine/notifications'
import { IconPlus, IconSearch, IconX } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  invalidReasons, uploadScan, useAddBallot, useFindVoters, type Answer, type BallotWay, type FoundPremise, type InvalidReason, type Meeting, type MeetingFile,
  type VoterStatus,
} from '../../../api/meetings'
import { DayInput } from '../../../components/DayInput'
import { FilesPicker } from '../../../components/FilesPicker'
import { ShareInput } from '../../../components/ShareInput'
import { formatArea } from '../../../lib/area'
import { errorText, useApiErrors } from '../../../lib/errors'
import { premiseLabel } from '../../../lib/premises'

/** A part of a premise the vote is given with: a voter of the list, or an owner typed by hand (ownershipId 0). */
interface Chosen {
  ownershipId: number
  premiseId: number
  place: string
  name: string
  share: string
  replaces: boolean
}

/** Finds the premise and its people; one the list does not have is typed by hand. */
function VoterSearch({ m, way, onPick }: { m: Meeting; way: BallotWay; onPick(c: Chosen, rep: string): void }) {
  const { t, i18n } = useTranslation()
  const [q, setQ] = useState('')
  const [search] = useDebouncedValue(q.trim(), 250)
  const found = useFindVoters(m.id, search)
  const [manual, setManual] = useState<number | null>(null)
  const [name, setName] = useState('')
  const [num, setNum] = useState<number | string>(1)
  const [den, setDen] = useState<number | string>(1)
  const items = search ? found.data?.items ?? [] : []
  const houses = new Set(items.map((p) => p.house)).size > 1
  const place = (p: FoundPremise) => `${houses && p.house ? `${p.house}, ` : ''}${premiseLabel(t, p)}`
  // A second sheet is possible only where the voting lets people change their vote.
  const blocked = (v: VoterStatus) => way === 'sheet' && v.sheetDone && !(m.settings.revote && v.voted === 'sheet')
  const openManual = (p: FoundPremise) => {
    const [n, d] = p.free.split('/').map(Number)
    setManual(p.premiseId); setName(''); setNum(n || 1); setDen(d || 1)
  }
  return (
    <Stack gap="xs">
      <TextInput label={t('meetings.ballot.find')} value={q} onChange={(e) => { setQ(e.currentTarget.value); setManual(null) }} leftSection={<IconSearch size={16} />}
        placeholder={t('meetings.voters.search')} data-autofocus autoComplete="off" />
      {search && found.isPending && <Loader size="sm" />}
      {found.isError && <Text size="sm" c="red">{errorText(t, found.error)}</Text>}
      {search && found.data && items.length === 0 && <Text size="sm" c="dimmed">{t('meetings.ballot.notFound')}</Text>}
      {items.slice(0, 5).map((p) => (
        <Card key={p.premiseId} withBorder p="sm" data-testid={`found-${p.number}`}>
          <Stack gap={6}>
            <Group justify="space-between" wrap="nowrap">
              <Text size="sm" fw={600}>{place(p)}</Text>
              <Text size="sm" c="dimmed" style={{ whiteSpace: 'nowrap' }}>{formatArea(p.area || null, i18n.language)}</Text>
            </Group>
            {p.voters.map((v, i) => (
              <UnstyledButton key={`${v.ownershipId}-${i}`} disabled={blocked(v) || v.ownershipId === 0} py={4}
                style={{ borderTop: '1px solid var(--mantine-color-default-border)', opacity: blocked(v) || v.ownershipId === 0 ? 0.6 : 1 }}
                onClick={() => { onPick({ ownershipId: v.ownershipId, premiseId: p.premiseId, place: place(p), name: v.name, share: v.share, replaces: way === 'sheet' && v.sheetDone }, v.rep); setQ('') }}>
                <Group justify="space-between" wrap="nowrap">
                  <div style={{ minWidth: 0 }}>
                    <Text size="sm">{v.name}</Text>
                    <Text size="xs" c="dimmed">{t('meetings.voters.share')} {v.share}{v.rep && ` · ${t('meetings.voters.rep', { name: v.rep })}`}</Text>
                  </div>
                  {v.voted ? <Badge color="teal" variant="light" tt="none" style={{ flexShrink: 0 }}>{t(`meetings.ballot.voted.${v.voted}`)}</Badge>
                    : <Text size="sm" c="blue" style={{ flexShrink: 0 }}>{t('meetings.ballot.pick')}</Text>}
                </Group>
              </UnstyledButton>
            ))}
            {manual === p.premiseId ? (
              <Stack gap="xs" pt="xs" style={{ borderTop: '1px solid var(--mantine-color-default-border)' }}>
                <TextInput label={t('meetings.ballot.ownerName')} value={name} maxLength={200} onChange={(e) => setName(e.currentTarget.value)} required />
                <ShareInput num={num} den={den} onNum={setNum} onDen={setDen} />
                <Group justify="flex-end">
                  <Button variant="default" size="xs" onClick={() => setManual(null)}>{t('common.cancel')}</Button>
                  <Button size="xs" disabled={!name.trim() || !num || !den} onClick={() => {
                    onPick({ ownershipId: 0, premiseId: p.premiseId, place: place(p), name: name.trim(), share: `${num}/${den}`, replaces: false }, '')
                    setManual(null); setQ('')
                  }}>{t('common.add')}</Button>
                </Group>
              </Stack>
            ) : p.free !== '0/1' && (
              <Group pt={4} style={{ borderTop: '1px solid var(--mantine-color-default-border)' }}>
                <Anchor component="button" type="button" size="sm" onClick={() => openManual(p)}>{t('meetings.ballot.other')}</Anchor>
              </Group>
            )}
          </Stack>
        </Card>
      ))}
      {items.length > 5 && <Text size="xs" c="dimmed">{t('meetings.ballot.more')}</Text>}
    </Stack>
  )
}

/** Enters one person's vote; after saving, the way and the date stay for the next sheet of the pile. */
export function BallotForm({ m, onClose }: { m: Meeting; onClose(): void }) {
  const { t } = useTranslation()
  const add = useAddBallot(m.id)
  const { message, fields } = useApiErrors(add.error)
  const [way, setWay] = useState<BallotWay>('sheet')
  const [signedOn, setSignedOn] = useState('')
  const [chosen, setChosen] = useState<Chosen[]>([])
  const [more, setMore] = useState(false)
  const [signer, setSigner] = useState('')
  const [document, setDocument] = useState('')
  const [answers, setAnswers] = useState<Record<number, Answer>>({})
  const [bad, setBad] = useState(false)
  const [invalid, setInvalid] = useState<InvalidReason | ''>('')
  const [note, setNote] = useState('')
  const [files, setFiles] = useState<MeetingFile[]>([])
  const asked = m.questions.map((q, i) => ({ ...q, n: i + 1 })).filter((q) => !q.withdrawn && (way === 'meeting' || q.onSheet))
  const words = m.settings.answers
  const several = way === 'meeting' || m.settings.sheet === 'one'
  const manual = chosen.some((c) => c.ownershipId === 0)
  const given = asked.filter((q) => answers[q.id])
  const full = way === 'sheet' ? given.length === asked.length : given.length > 0
  const ready = chosen.length > 0 && (bad ? invalid !== '' && (invalid !== 'other' || note.trim() !== '') : full && (way === 'meeting' || signedOn !== '') && (!manual || document.trim() !== ''))
  const all = (a: Answer) => setAnswers(Object.fromEntries(asked.map((q) => [q.id, a])))
  const pick = (c: Chosen, rep: string) => { setChosen((x) => [...x, c]); setMore(false); if (rep) setSigner(rep); add.reset() }

  const submit = (next: boolean) => add.mutate({
    way, signedOn: way === 'sheet' ? signedOn : '', signer, document: manual ? document : '',
    shares: chosen.map((c) => (c.ownershipId ? { ownershipId: c.ownershipId } : { premiseId: c.premiseId, ownerName: c.name, share: c.share })),
    answers: bad ? [] : given.map((q) => ({ questionId: q.id, answer: answers[q.id] })),
    invalid: bad ? invalid : '', note, fileIds: files.map((f) => f.id), replace: chosen.some((c) => c.replaces),
  }, {
    onSuccess: () => {
      notifications.show({ message: t(bad ? 'meetings.ballot.savedInvalid' : 'meetings.ballot.saved', { place: chosen.map((c) => c.place).join(', ') }), color: bad ? 'orange' : 'green' })
      if (!next) return onClose()
      setChosen([]); setSigner(''); setDocument(''); setAnswers({}); setBad(false); setInvalid(''); setNote(''); setFiles([]); setMore(false)
    },
  })
  const answerError = Object.entries(fields).find(([k]) => k.startsWith('answers'))?.[1]
  const shareError = Object.entries(fields).find(([k]) => k.startsWith('shares'))?.[1]

  return (
    <Stack>
      <SegmentedControl fullWidth value={way} onChange={(v) => { setWay(v as BallotWay); setChosen([]); setBad(false); setAnswers({}); add.reset() }}
        data={(['sheet', 'meeting'] as const).map((v) => ({ value: v, label: t(`meetings.ballot.way.${v}`) }))} />
      {chosen.length > 0 && (
        <Stack gap="xs">
          <Text size="sm" fw={500}>{t('meetings.ballot.voter')}</Text>
          {chosen.map((c, i) => (
            <Card key={`${c.premiseId}-${c.ownershipId}-${c.name}`} withBorder p="sm" data-testid="chosen-voter">
              <Group justify="space-between" wrap="nowrap">
                <div style={{ minWidth: 0 }}>
                  <Text size="sm" fw={600}>{c.place}</Text>
                  <Text size="sm">{c.name}, {t('meetings.voters.share').toLowerCase()} {c.share}</Text>
                </div>
                <ActionIcon variant="subtle" color="gray" aria-label={t('meetings.ballot.remove')} onClick={() => setChosen(chosen.filter((_, j) => j !== i))}><IconX size={16} /></ActionIcon>
              </Group>
            </Card>
          ))}
          {chosen.some((c) => c.replaces) && <Alert color="orange" variant="light">{t('meetings.ballot.replaces')}</Alert>}
          {several && !more && <Group><Button size="xs" variant="subtle" leftSection={<IconPlus size={14} />} onClick={() => setMore(true)}>{t('meetings.ballot.addPremise')}</Button></Group>}
        </Stack>
      )}
      {(chosen.length === 0 || more) && <VoterSearch m={m} way={way} onPick={pick} />}
      {shareError && <Text size="sm" c="red">{shareError}</Text>}
      {chosen.length > 0 && (
        <>
          {way === 'sheet' && <DayInput label={t('meetings.ballot.signedOn')} value={signedOn} onChange={setSignedOn} error={fields.signedOn} required={!bad} />}
          <TextInput label={t('meetings.ballot.signer')} description={t('meetings.ballot.signerHint')} value={signer} maxLength={200} error={fields.signer}
            onChange={(e) => setSigner(e.currentTarget.value)} />
          {manual && !bad && <TextInput label={t('meetings.ballot.document')} description={t('meetings.ballot.documentHint')} value={document} maxLength={500} required error={fields.document}
            onChange={(e) => setDocument(e.currentTarget.value)} />}
          {way === 'sheet' && <Checkbox label={t('meetings.ballot.bad')} description={t('meetings.ballot.badHint')} checked={bad} onChange={(e) => setBad(e.currentTarget.checked)} />}
          {bad ? (
            <Select label={t('meetings.ballot.reason')} value={invalid || null} onChange={(v) => setInvalid((v ?? '') as InvalidReason | '')} required error={fields.invalid}
              data={invalidReasons.map((v) => ({ value: v, label: t(`meetings.invalid.${v}`) }))} />
          ) : (
            <Stack gap="xs">
              <Group justify="space-between">
                <Text size="sm" fw={500}>{t('meetings.ballot.answers', { n: given.length, of: asked.length })}</Text>
                <Group gap="md">
                  <Anchor component="button" type="button" size="sm" onClick={() => all('for')}>{t('meetings.ballot.all', { word: words.for })}</Anchor>
                  <Anchor component="button" type="button" size="sm" onClick={() => all('against')}>{t('meetings.ballot.all', { word: words.against })}</Anchor>
                </Group>
              </Group>
              {asked.map((q) => (
                <Card key={q.id} withBorder p="sm" data-testid={`answer-${q.n}`}>
                  <Group justify="space-between" gap="xs" align="center">
                    <Text size="sm" style={{ flex: '1 1 220px', minWidth: 0 }}>{q.n}. {q.title}</Text>
                    <Group gap={6} wrap="nowrap">
                      {([['for', words.for, 'teal'], ['against', words.against, 'red'], ...(words.abstain ? [['abstain', words.abstain, 'gray']] : [])] as [Answer, string, string][])
                        .map(([a, w, color]) => (
                          <Button key={a} size="xs" miw={76} variant={answers[q.id] === a ? 'filled' : 'default'} color={color} aria-pressed={answers[q.id] === a}
                            onClick={() => setAnswers((x) => { const { [q.id]: old, ...rest } = x; return old === a ? rest : { ...rest, [q.id]: a } })}>{w}</Button>
                        ))}
                    </Group>
                  </Group>
                </Card>
              ))}
              {answerError && <Text size="sm" c="red">{answerError}</Text>}
            </Stack>
          )}
          <TextInput label={t('meetings.ballot.note')} value={note} maxLength={500} required={invalid === 'other' && bad} error={fields.note} onChange={(e) => setNote(e.currentTarget.value)} />
          <FilesPicker files={files} onChange={setFiles} upload={uploadScan} label={t('meetings.ballot.scan')} error={fields.files}
            hint={way === 'sheet' ? t('meetings.ballot.scanHint') : undefined} />
        </>
      )}
      {message && <Alert color="red">{message}</Alert>}
      <SimpleGrid cols={{ base: 1, xs: 2 }} spacing="xs">
        <Button variant="default" disabled={!ready} loading={add.isPending} onClick={() => submit(false)}>{t('common.save')}</Button>
        <Button disabled={!ready} loading={add.isPending} onClick={() => submit(true)} data-testid="ballot-next">{t('meetings.ballot.next')}</Button>
      </SimpleGrid>
    </Stack>
  )
}
