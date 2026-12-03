import { Button, Modal } from '@mantine/core'
import { useDisclosure } from '@mantine/hooks'
import { IconReportAnalytics } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { projectReportFile, projectReportPath, useProjectsPlace, type Project } from '../../api/projects'
import { adminCardBase, cabinetCardBase } from '../../api/reportCards'
import { PostToChats } from '../PostToChats'
import { ReportPanel, ReportPdfButton } from '../ReportPanel'

/**
 * A project's report as the person may get it (reports design §6): the card's preview, the levels and the files
 * the server lists for them. The admin panel's Report tab, and the Money and Project team's report in the cabinet.
 */
export function ProjectReportPanel({ p }: { p: Project }) {
  const { t } = useTranslation()
  const place = useProjectsPlace()
  if (!p.report) return null
  return (
    <ReportPanel testId="project-report" closedHint={t('reports.project.closedHint')} levels={p.report.levels}
      post={p.report.post ? <PostToChats base={place === 'admin' ? adminCardBase('project', p.id) : cabinetCardBase(p.id)} /> : undefined}
      formats={p.report.formats.filter((f) => f !== 'svg')}
      files={{ key: [place, 'projects', p.id, 'report'], path: (f, l, lang) => projectReportPath(place, p.id, f, l, lang), file: (f, l) => projectReportFile(p.id, f, l) }} />
  )
}

/**
 * The cabinet's Report button on a project: the open PDF for residents and the Work tick; for the Money and Project
 * team it opens the report with its level switch, the PDF and the CSV.
 */
export function ProjectReportButton({ p }: { p: Project }) {
  const { t } = useTranslation()
  const [opened, { open, close }] = useDisclosure(false)
  if (!p.report) return null
  if (!p.report.levels.includes('closed')) {
    return <ReportPdfButton path={(lang) => projectReportPath('cabinet', p.id, 'pdf', 'open', lang)} file={projectReportFile(p.id, 'pdf', 'open')} />
  }
  return (
    <>
      <Button variant="light" leftSection={<IconReportAnalytics size={18} />} onClick={open} data-testid="project-report-open">
        {t('reports.project.button')}
      </Button>
      <Modal opened={opened} onClose={close} title={t('reports.project.title')} size="lg" centered>
        {opened && <ProjectReportPanel p={p} />}
      </Modal>
    </>
  )
}
