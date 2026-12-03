import { useTranslation } from 'react-i18next'
import { pollReportFile, pollReportPath } from '../api/polls'
import { ReportPanel, ReportPdfButton } from './ReportPanel'

/** The Report tab of a poll in the admin panel: the card's preview, the level, and the downloads. */
export function AdminPollReport({ pollId }: { pollId: number }) {
  const { t } = useTranslation()
  return (
    <ReportPanel testId="poll-report" closedHint={t('reports.level.closedHint')}
      files={{ key: ['admin', 'polls', pollId, 'report'], path: (f, l, lang) => pollReportPath(pollId, f, l, lang), file: (f, l) => pollReportFile(pollId, f, l) }} />
  )
}

/** The cabinet's Report button: the open level as a PDF, in the person's language. */
export function CabinetReportButton({ pollId }: { pollId: number }) {
  return <ReportPdfButton path={(lang) => `/polls/${pollId}/report/pdf?lang=${lang}`} file={pollReportFile(pollId, 'pdf', 'open')} />
}
