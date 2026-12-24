import { Alert, SegmentedControl, Select, Stack, Text } from '@mantine/core'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { meetingReportFile, meetingReportPath, useMeetingSections, type MeetingReportPart } from '../../../api/meetingReports'
import type { Meeting } from '../../../api/meetings'
import { ReportPanel } from '../../../components/ReportPanel'
import { errorText } from '../../../lib/errors'

/** The voting's report: the whole, one section or the public one. */
export function ReportTab({ m }: { m: Meeting }) {
  const { t } = useTranslation()
  const sections = useMeetingSections(m.id)
  const [part, setPart] = useState<MeetingReportPart>('all')
  const [picked, setPicked] = useState<string | null>(null)
  const list = sections.data ?? []
  const parts: MeetingReportPart[] = list.length ? ['all', 'section', 'public'] : ['all', 'public']
  const section = part === 'section' ? (picked ?? list[0]?.key ?? '') : ''
  return (
    <Stack>
      <SegmentedControl data-testid="report-part" value={part} onChange={(v) => setPart(v as MeetingReportPart)} aria-label={t('meetings.reports.part')}
        w={{ base: '100%', sm: 'fit-content' }} data={parts.map((p) => ({ value: p, label: t(`meetings.reports.parts.${p}`) }))} />
      <Text size="sm" c="dimmed">{t(`meetings.reports.hint.${part}`)}</Text>
      {sections.isError && <Alert color="red">{errorText(t, sections.error)}</Alert>}
      {part === 'section' && (
        <Select label={t('meetings.reports.section')} value={section} onChange={(v) => setPicked(v)} allowDeselect={false} searchable maw={420}
          data={list.map((s) => ({ value: s.key, label: s.name }))} />
      )}
      <ReportPanel key={`${part}-${section}`} testId="meeting-report" closedHint={t('meetings.reports.closedHint')}
        levels={part === 'public' ? ['open'] : ['open', 'closed']} formats={part === 'public' ? ['pdf', 'png'] : ['pdf', 'png', 'csv']}
        files={{
          key: ['admin', 'meetings', m.id, 'report', part, section],
          path: (f, l, lang) => meetingReportPath(m.id, part, section, f, l, lang), file: (f, l) => meetingReportFile(m.id, part, section, f, l),
        }} />
    </Stack>
  )
}
