import { useTranslation } from 'react-i18next'
import { adminCardBase } from '../../api/reportCards'
import type { ReportFormat, ReportLevel } from '../../api/reports'
import { PostToChats } from '../PostToChats'
import { ReportPanel } from '../ReportPanel'

const reportPath = (id: number, format: ReportFormat, level: ReportLevel, lang: string) =>
  `/admin/questionnaires/${id}/report/${format}?level=${level}&lang=${lang}`

const reportFile = (id: number, format: ReportFormat, level: ReportLevel) => `questionnaire-${id}-report-${level}.${format}`

/** The Report tab of a questionnaire: the card's preview, the level, the downloads and Post to chats. */
export function AdminQuestionnaireReport({ id, canPost }: { id: number; canPost: boolean }) {
  const { t } = useTranslation()
  return (
    <ReportPanel testId="questionnaire-report" closedHint={t('admin.questionnaires.report.closedHint')}
      post={canPost ? <PostToChats base={adminCardBase('questionnaire', id)} /> : undefined}
      files={{ key: ['admin', 'questionnaires', id, 'report'], path: (f, l, lang) => reportPath(id, f, l, lang), file: (f, l) => reportFile(id, f, l) }} />
  )
}
