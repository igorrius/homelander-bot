import { Alert, Anchor, Badge, Button, Card, Drawer, Group, Image, Pagination, Progress, SegmentedControl, Select, SimpleGrid, Skeleton, Stack, Table, Text } from '@mantine/core'
import { IconDownload, IconFile, IconFileSpreadsheet, IconPhoto } from '@tabler/icons-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import {
  questionnaireExportUrl, questionnaireFileUrl, useQuestionnaireResults,
  type AdminQuestionnaire, type QAnswer, type QQuestion, type QResultRow, type QRowState, type QSummary,
} from '../../api/questionnaires'
import { errorText } from '../../lib/errors'
import { formatDateTime } from '../../lib/format'
import { entranceLabel, premiseLabel } from '../../lib/premises'
import { visible } from '../../lib/questionnaire'

const stateColor: Record<QRowState, string> = { none: 'gray', draft: 'yellow', submitted: 'teal' }

const fmt = (n: number, lang: string) => n.toLocaleString(lang, { maximumFractionDigits: 2 })

/** How many units one page of the responses table shows. */
const rowsPerPage = 50

/** How many texts a summary card lists before "Show all". */
const shortList = 5

/** Phones and e-mails are contacts, not answers to read through: the summary counts them, the table lists them. */
const contactTypes = new Set<QQuestion['type']>(['phone', 'email'])

/** A summary's texts: the first few, then all of them in a scrolling box on demand. */
function TextList({ texts }: { texts: string[] }) {
  const { t } = useTranslation()
  const [all, setAll] = useState(false)
  if (texts.length === 0) return null
  const shown = all ? texts : texts.slice(0, shortList)
  return (
    <Stack gap={4}>
      <Stack gap={4} mah={all ? 320 : undefined} style={all ? { overflowY: 'auto' } : undefined}>
        {shown.map((x, i) => <Text key={i} size="sm" lineClamp={all ? undefined : 3} style={{ whiteSpace: 'pre-wrap' }}>• {x}</Text>)}
      </Stack>
      {texts.length > shortList && (
        <Anchor component="button" type="button" size="sm" onClick={() => setAll(!all)}>
          {all ? t('questionnaire.results.showLess') : t('questionnaire.results.showAll', { count: texts.length })}
        </Anchor>
      )}
    </Stack>
  )
}

/** One question's summary: bars for choices, average for numbers, a few texts; contacts only as a count. */
function SummaryCard({ s, onShowResponses }: { s: QSummary; onShowResponses?: () => void }) {
  const { t, i18n } = useTranslation()
  const optionText = (o: QSummary['options'][number]) =>
    o.id === 'other' ? t('questionnaire.fill.other') : s.type === 'yes_no' ? t(`questionnaire.fill.${o.id}`) : o.text
  return (
    <Card withBorder data-testid={`summary-${s.id}`}>
      <Stack gap="xs">
        <Text fw={600}>{s.title || s.id}</Text>
        <Text size="xs" c="dimmed">{t('questionnaire.results.answeredOf', { answered: s.answered, shown: s.shown })}</Text>
        {s.options.map((o) => {
          const pct = s.answered > 0 ? (o.count / s.answered) * 100 : 0
          return (
            <Stack key={o.id} gap={2}>
              <Group justify="space-between" gap="xs" wrap="nowrap">
                <Text size="sm">{optionText(o)}</Text>
                <Text size="sm" c="dimmed" style={{ flex: 'none' }}>{o.count} · {Math.round(pct)}%</Text>
              </Group>
              <Progress value={pct} size="sm" />
            </Stack>
          )
        })}
        {s.avg !== null && (
          <Text size="sm">{t('questionnaire.results.numbers', { avg: fmt(s.avg, i18n.language), min: fmt(s.min ?? 0, i18n.language), max: fmt(s.max ?? 0, i18n.language) })}</Text>
        )}
        {s.type === 'files' && <Text size="sm">{t('questionnaire.results.files', { count: s.files })}</Text>}
        {s.type === 'consent' && <Text size="sm">{t('questionnaire.results.checked', { count: s.checked })}</Text>}
        {contactTypes.has(s.type) ? (
          s.texts.length > 0 && onShowResponses && (
            <Anchor component="button" type="button" size="sm" onClick={onShowResponses}>{t('questionnaire.results.contactsInTable')}</Anchor>
          )
        ) : <TextList texts={[...s.texts, ...s.otherTexts]} />}
      </Stack>
    </Card>
  )
}

/** The summary of every question. */
export function QuestionnaireSummary({ summary, onShowResponses }: { summary: QSummary[]; onShowResponses?: () => void }) {
  const { t } = useTranslation()
  if (summary.length === 0) return <Text c="dimmed">{t('questionnaire.results.noQuestions')}</Text>
  return (
    <SimpleGrid cols={{ base: 1, md: 2 }}>
      {summary.map((s) => <SummaryCard key={s.id} s={s} onShowResponses={onShowResponses} />)}
    </SimpleGrid>
  )
}

/** How a row reads: "кв. 3, буд. 1" or the person. */
function useRowLabel() {
  const { t } = useTranslation()
  return (r: QResultRow) => {
    const premise = r.number ? [premiseLabel(t, r), r.houseName && t('cabinet.questionnaires.house', { name: r.houseName })].filter(Boolean).join(', ') : ''
    return [r.personName, premise].filter(Boolean).join(' · ') || r.unit
  }
}

/** An answer in words, as the export writes it. */
function AnswerText({ id, q, a, row }: { id: number; q: QQuestion; a: QAnswer | undefined; row: QResultRow }) {
  const { t } = useTranslation()
  if (!a) return <Text size="sm" c="dimmed">—</Text>
  switch (q.type) {
    case 'single': case 'multiple': case 'dropdown': case 'yes_no':
      return <Text size="sm">{(a.choices ?? []).map((c) => c === 'other' ? `${t('questionnaire.fill.other')}: ${a.other ?? ''}`
        : q.type === 'yes_no' ? t(`questionnaire.fill.${c}`) : q.options?.find((o) => o.id === c)?.text ?? c).join('; ')}</Text>
    case 'number': case 'scale':
      return <Text size="sm">{a.number ?? '—'}{q.unit ? ` ${q.unit}` : ''}</Text>
    case 'consent':
      return <Text size="sm">{a.checked ? t('questionnaire.fill.yes') : '—'}</Text>
    case 'files':
      return (
        <Group gap="xs">
          {(a.files ?? []).map((n) => {
            const f = row.files.find((x) => x.name === n)
            const url = questionnaireFileUrl(id, n)
            return (
              <Anchor key={n} href={url} target="_blank" rel="noopener">
                {f?.contentType.startsWith('image/')
                  ? <Image src={url} w={96} h={72} fit="cover" radius="sm" alt={f.fileName} />
                  : <Group gap={4}><IconFile size={16} />{f?.fileName ?? n}</Group>}
              </Anchor>
            )
          })}
        </Group>
      )
    default:
      return <Text size="sm" style={{ whiteSpace: 'pre-wrap' }}>{a.text || '—'}</Text>
  }
}

/** One response in full, with its photos. */
function ResponseDrawer({ q, row, onClose }: { q: AdminQuestionnaire; row: QResultRow | null; onClose(): void }) {
  const { t, i18n } = useTranslation()
  const label = useRowLabel()
  const shown = useMemo(() => row ? visible(q.schema, row.answers) : null, [q.schema, row])
  return (
    <Drawer opened={row !== null} onClose={onClose} position="right" size="lg" title={row ? label(row) : ''}>
      {row && shown && (
        <Stack>
          <Group gap="xs">
            <Badge color={stateColor[row.state]} variant="light">{t(`questionnaire.results.state.${row.state}`)}</Badge>
            {row.byName && <Text size="sm" c="dimmed">{row.byName}</Text>}
            {row.submittedAt && <Text size="sm" c="dimmed">{formatDateTime(row.submittedAt, i18n.language)}</Text>}
          </Group>
          {row.floor !== null && <Text size="sm">{[row.entranceNumber || row.entranceName ? entranceLabel(t, { number: row.entranceNumber, name: row.entranceName }) : '',
            t('cabinet.questionnaires.floor', { n: row.floor })].filter(Boolean).join(', ')}</Text>}
          {q.schema.pages.flatMap((p) => p.questions).filter((x) => x.type !== 'info' && x.type !== 'premise' && shown.questions.has(x.id)).map((x) => (
            <Stack key={x.id} gap={2}>
              <Text size="sm" fw={600}>{x.title || x.id}</Text>
              <AnswerText id={q.id} q={x} a={row.answers[x.id]} row={row} />
            </Stack>
          ))}
        </Stack>
      )}
    </Drawer>
  )
}

/** Admins' view of the answers: summary, the table of units, one response, and the downloads. */
export function QuestionnaireResults({ q }: { q: AdminQuestionnaire }) {
  const { t, i18n } = useTranslation()
  const results = useQuestionnaireResults(q.id)
  const label = useRowLabel()
  const [view, setView] = useState('summary')
  const [state, setState] = useState<string | null>(null)
  const [entrance, setEntrance] = useState<string | null>(null)
  const [open, setOpen] = useState<QResultRow | null>(null)
  const [page, setPage] = useState(1)
  if (results.isPending) return <Skeleton h={200} radius="md" />
  if (results.isError) return <Alert color="red">{errorText(t, results.error)}</Alert>
  const r = results.data
  const entrances = [...new Set(r.rows.filter((x) => x.entranceNumber || x.entranceName).map((x) => `${x.houseName}|${x.entranceNumber}|${x.entranceName}`))]
  const entranceOf = (x: QResultRow) => `${x.houseName}|${x.entranceNumber}|${x.entranceName}`
  const rows = r.rows.filter((x) => (!state || x.state === state) && (!entrance || entranceOf(x) === entrance))
  const pages = Math.ceil(rows.length / rowsPerPage)
  const shown = rows.slice((Math.min(page, Math.max(pages, 1)) - 1) * rowsPerPage, Math.min(page, Math.max(pages, 1)) * rowsPerPage)
  const lang = i18n.language.startsWith('uk') ? 'uk' : 'en'
  const contacts = q.schema.pages.flatMap((p) => p.questions).filter((x) => contactTypes.has(x.type))
  return (
    <Stack>
      <Group justify="space-between" gap="sm">
        <SegmentedControl value={view} onChange={setView}
          data={[{ value: 'summary', label: t('questionnaire.results.summary') }, { value: 'responses', label: t('questionnaire.results.responses', { count: r.rows.length }) }]} />
        <Group gap="xs">
          <Button component="a" href={questionnaireExportUrl(q.id, 'xlsx', lang)} variant="light" size="xs" leftSection={<IconFileSpreadsheet size={16} />}>XLSX</Button>
          <Button component="a" href={questionnaireExportUrl(q.id, 'csv', lang)} variant="light" size="xs" leftSection={<IconDownload size={16} />}>CSV</Button>
          {q.schema.pages.some((p) => p.questions.some((x) => x.type === 'files')) && (
            <Button component="a" href={questionnaireExportUrl(q.id, 'files', lang)} variant="light" size="xs" leftSection={<IconPhoto size={16} />}>
              {t('questionnaire.results.photosZip')}
            </Button>
          )}
        </Group>
      </Group>
      {view === 'summary' ? <QuestionnaireSummary summary={r.summary} onShowResponses={() => setView('responses')} /> : (
        <Stack>
          <Group gap="sm">
            <Select placeholder={t('questionnaire.results.allStates')} clearable value={state} onChange={(v) => { setState(v); setPage(1) }} w={200}
              data={(['submitted', 'draft', 'none'] as const).map((s) => ({ value: s, label: t(`questionnaire.results.state.${s}`) }))} />
            {entrances.length > 1 && (
              <Select placeholder={t('questionnaire.results.allEntrances')} clearable value={entrance} onChange={(v) => { setEntrance(v); setPage(1) }} w={220}
                data={entrances.map((e) => {
                  const [house, num, name] = e.split('|')
                  return { value: e, label: [house, entranceLabel(t, { number: Number(num), name: name ?? '' }, true)].filter(Boolean).join(', ') }
                })} />
            )}
          </Group>
          {rows.length === 0 ? <Text c="dimmed">{t('questionnaire.results.noRows')}</Text> : (
            <Table.ScrollContainer minWidth={560}>
              <Table highlightOnHover verticalSpacing="xs">
                <Table.Thead>
                  <Table.Tr>
                    <Table.Th>{t('questionnaire.results.unit')}</Table.Th>
                    <Table.Th>{t('questionnaire.results.where')}</Table.Th>
                    {contacts.map((c) => <Table.Th key={c.id}>{c.title || c.id}</Table.Th>)}
                    <Table.Th>{t('questionnaire.results.stateTitle')}</Table.Th>
                    <Table.Th>{t('questionnaire.results.by')}</Table.Th>
                  </Table.Tr>
                </Table.Thead>
                <Table.Tbody>
                  {shown.map((x) => (
                    <Table.Tr key={x.unit} style={{ cursor: x.state === 'none' ? undefined : 'pointer' }} data-testid={`row-${x.unit}`}
                      onClick={() => x.state !== 'none' && setOpen(x)}>
                      <Table.Td>{label(x)}{!x.inAudience && <Text span size="xs" c="dimmed"> · {t('questionnaire.results.left')}</Text>}</Table.Td>
                      <Table.Td>
                        <Text size="sm">{[x.entranceNumber || x.entranceName ? entranceLabel(t, { number: x.entranceNumber, name: x.entranceName }, true) : '',
                          x.floor !== null ? t('cabinet.questionnaires.floor', { n: x.floor }) : ''].filter(Boolean).join(', ')}</Text>
                      </Table.Td>
                      {contacts.map((c) => {
                        const v = x.answers[c.id]?.text
                        return (
                          <Table.Td key={c.id} onClick={(e) => v && e.stopPropagation()}>
                            {v ? <Anchor size="sm" href={`${c.type === 'phone' ? 'tel' : 'mailto'}:${v}`} style={{ whiteSpace: 'nowrap' }}>{v}</Anchor>
                              : <Text size="sm" c="dimmed">—</Text>}
                          </Table.Td>
                        )
                      })}
                      <Table.Td><Badge color={stateColor[x.state]} variant="light">{t(`questionnaire.results.state.${x.state}`)}</Badge></Table.Td>
                      <Table.Td>
                        <Text size="sm">{x.byName}</Text>
                        {(x.submittedAt ?? x.updatedAt) && <Text size="xs" c="dimmed">{formatDateTime(x.submittedAt ?? x.updatedAt, i18n.language)}</Text>}
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </Table.ScrollContainer>
          )}
          {pages > 1 && <Pagination size="sm" total={pages} value={Math.min(page, pages)} onChange={setPage} data-testid="responses-pages" />}
        </Stack>
      )}
      <ResponseDrawer q={q} row={open} onClose={() => setOpen(null)} />
    </Stack>
  )
}

