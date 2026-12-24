import { Badge, Group, SimpleGrid, Text } from '@mantine/core'
import { useTranslation } from 'react-i18next'
import type { MeetingSettings, QuestionResult } from '../../api/meetings'
import { formatArea, formatPart } from '../../lib/area'

const verdictColor: Record<QuestionResult['verdict'], string> = { accepted: 'teal', rejected: 'red', waiting: 'blue', no_owners: 'orange', withdrawn: 'gray' }

export function VerdictBadge({ r }: { r: QuestionResult }) {
  const { t } = useTranslation()
  return <Badge color={verdictColor[r.verdict]} variant="light" tt="none" style={{ flexShrink: 0 }}>{t(`meetings.results.verdict.${r.verdict}`)}</Badge>
}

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

/** The count of one question: the line, each answer's part and what is still missing. */
export function QuestionVotes({ r, words }: { r: QuestionResult; words: MeetingSettings['answers'] }) {
  const { t, i18n } = useTranslation()
  const lang = i18n.language
  const amount = (n: number) => (r.base === 'area' ? formatArea(n, lang) : t('meetings.results.people', { count: n }))
  const cells = [['for', words.for, r.for, 'teal'], ['against', words.against, r.against, 'red'],
    ...(words.abstain ? [['abstain', words.abstain, r.abstain, 'gray']] : [])] as [string, string, number, string][]
  if (r.verdict === 'withdrawn') return null
  return (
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
  )
}
