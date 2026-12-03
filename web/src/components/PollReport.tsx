import { useTranslation } from 'react-i18next'
import { pollReportFile, pollReportPath } from '../api/polls'
import { adminCardBase } from '../api/reportCards'
import { PostToChats } from './PostToChats'
import { ReportPanel, ReportPdfButton } from './ReportPanel'

/** The Report tab of a poll in the admin panel: the card's preview, the level, the downloads and Post to chats. */
export function AdminPollReport({ pollId, canPost = true }: { pollId: number; canPost?: boolean }) {
  const { t } = useTranslation()
  return (
    <ReportPanel testId="poll-report" closedHint={t('reports.level.closedHint')}
      post={canPost ? <PostToChats base={adminCardBase('poll', pollId)} /> : undefined}
      files={{ key: ['admin', 'polls', pollId, 'report'], path: (f, l, lang) => pollReportPath(pollId, f, l, lang), file: (f, l) => pollReportFile(pollId, f, l) }} />
  )
}

/** The cabinet's Report button: the open level as a PDF, in the person's language. */
export function CabinetReportButton({ pollId }: { pollId: number }) {
  return <ReportPdfButton path={(lang) => `/polls/${pollId}/report/pdf?lang=${lang}`} file={pollReportFile(pollId, 'pdf', 'open')} />
}
