import { Alert, Badge, Button, Card, Group, Loader, NumberInput, SimpleGrid, Stack, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useMeetingResults, useSetOwners, type Meeting, type MeetingResults, type QuestionResult } from '../../../api/meetings'
import { formatArea, formatPart } from '../../../lib/area'
import { errorText, useApiErrors } from '../../../lib/errors'

const verdictColor: Record<QuestionResult['verdict'], string> = { accepted: 'teal', rejected: 'red', waiting: 'blue', no_owners: 'orange', withdrawn: 'gray' }

/** The votes on one line of 100 %, with a mark where the majority begins. */
function VotesBar({ r, label }: { r: QuestionResult; label: string }) {
  const part = (n: number) => `${r.total > 0 ? Math.min((n * 100) / r.total, 100) : 0}%`
  return (
    <div role="img" aria-label={label} style={{ position: 'relative', padding: '4px 0' }}>
      <div style={{ display: 'flex', height: 12, borderRadius: 6, overflow: 'hidden', background: 'var(--mantine-color-default-border)' }}>
        <div style={{ width: part(r.for), background: 'var(--mantine-color-teal-6)' }} />
        <div style={{ width: part(r.against), background: 'var(--mantine-color-red-6)' }} />
        <div style={{ width: part(r.abstain), background: 'var(--mantine-color-gray-6)' }} />
      </div>
      <div style={{ position: 'absolute', top: 0, bottom: 0, left: `${r.majority}%`, width: 2, background: 'var(--mantine-color-text)' }} />
    </div>
  )
}

function QuestionCard({ m, r }: { m: Meeting; r: QuestionResult }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const q = m.questions[r.number - 1]
  const amount = (n: number) => (r.base === 'area' ? formatArea(n, lang) : t('meetings.results.people', { count: n }))
  const words = m.settings.answers
  const cells = [['for', words.for, r.for, 'teal'], ['against', words.against, r.against, 'red'],
    ...(words.abstain ? [['abstain', words.abstain, r.abstain, 'gray']] : [])] as [string, string, number, string][]
  return (
    <Card withBorder data-testid={`result-${r.number}`}>
      <Stack gap="sm">
        <Group justify="space-between" align="flex-start" gap="xs">
          <Text fw={600} style={{ flex: '1 1 260px', minWidth: 0 }}>{r.number}. {q?.title}</Text>
          <Badge color={verdictColor[r.verdict]} variant="light" tt="none" style={{ flexShrink: 0 }}>{t(`meetings.results.verdict.${r.verdict}`)}</Badge>
        </Group>
        {r.verdict !== 'withdrawn' && (
          <>
            {r.total > 0 && <VotesBar r={r} label={cells.map(([, w, n]) => `${w}: ${formatPart(n, r.total, lang)}`).join(', ')} />}
            <SimpleGrid cols={cells.length} spacing="sm">
              {cells.map(([k, w, n, color]) => (
                <div key={k}>
                  <Group gap={6} wrap="nowrap">
                    <span aria-hidden style={{ width: 8, height: 8, borderRadius: 4, flexShrink: 0, background: `var(--mantine-color-${color}-6)` }} />
                    <Text size="sm" c="dimmed">{w}</Text>
                  </Group>
                  <Text fw={600}>{r.total > 0 ? formatPart(n, r.total, lang) : amount(n)}</Text>
                  {r.total > 0 && <Text size="xs" c="dimmed">{amount(n)}</Text>}
                </div>
              ))}
            </SimpleGrid>
            <Text size="sm" c="dimmed">
              {t(`meetings.results.need.${r.base}`, { majority: r.majority })}
              {r.verdict === 'waiting' && r.total > 0 && ` ${t('meetings.results.missing', { amount: amount(r.missing) })}`}
            </Text>
          </>
        )}
      </Stack>
    </Card>
  )
}

/** How many co-owners there are, when a question is measured against it and the register can't say. */
function OwnersCard({ m, r }: { m: Meeting; r: MeetingResults }) {
  const { t } = useTranslation()
  const save = useSetOwners(m.id)
  const { message, fields } = useApiErrors(save.error)
  const [n, setN] = useState<number | string>(r.ownersTotal || '')
  return (
    <Card withBorder>
      <form onSubmit={(e) => { e.preventDefault(); save.mutate(Number(n) || 0) }}>
        <Stack gap="xs">
          <Group align="flex-end" gap="sm">
            <NumberInput label={t('meetings.results.owners')} value={n} onChange={setN} min={1} max={1000000} allowDecimal={false} allowNegative={false}
              hideControls w={260} maw="100%" disabled={m.state !== 'open'} error={fields.owners} />
            {m.state === 'open' && <Button type="submit" variant="light" loading={save.isPending} disabled={(Number(n) || 0) === r.ownersTotal}>{t('common.save')}</Button>}
          </Group>
          <Text size="xs" c="dimmed">{t('meetings.results.ownersHint')}</Text>
          {message && <Text size="sm" c="red">{message}</Text>}
        </Stack>
      </form>
    </Card>
  )
}

/** The count of every question while people vote and after. */
export function ResultsTab({ m }: { m: Meeting }) {
  const { t } = useTranslation()
  const res = useMeetingResults(m.id, true)
  if (res.isPending) return <Loader />
  if (res.isError) return <Alert color="red">{errorText(t, res.error)}</Alert>
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t(m.state === 'closed' ? 'meetings.results.final' : 'meetings.results.running')}</Text>
      {res.data.needOwners && !res.data.ownersKnown && <OwnersCard key={res.data.ownersTotal} m={m} r={res.data} />}
      {res.data.questions.map((r) => <QuestionCard key={r.questionId} m={m} r={r} />)}
    </Stack>
  )
}
