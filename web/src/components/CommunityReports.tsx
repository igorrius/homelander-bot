import { Stack, Tabs, Text } from '@mantine/core'
import { IconFileCertificate, IconUsersGroup } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import { communityReportFile, communityReportPath, type CommunityReportKind } from '../api/communityReports'
import { adminCardBase } from '../api/reportCards'
import { PostToChats } from './PostToChats'
import { ReportPanel } from './ReportPanel'

/** One community report in the admin panel: what it is, then the card's preview, the level and the downloads. */
export function CommunityReportPanel({ kind }: { kind: CommunityReportKind }) {
  const { t } = useTranslation()
  return (
    <Stack gap="sm">
      <Text size="sm" c="dimmed">{t(`reports.${kind}.description`)}</Text>
      <ReportPanel testId={`${kind}-report`} closedHint={t(`reports.${kind}.closedHint`)}
        post={<PostToChats base={adminCardBase(kind)} pickLabels />}
        files={{ key: ['admin', 'reports', kind], path: (f, l, lang) => communityReportPath(kind, f, l, lang), file: (f, l) => communityReportFile(kind, f, l) }} />
    </Stack>
  )
}

/**
 * The Housing stock's Reports: who is in the system and, while Property is on, the register of ownership — one at a
 * time, chosen by tabs (?report=).
 */
export function CommunityReportTabs({ register }: { register: boolean }) {
  const { t } = useTranslation()
  const [params, setParams] = useSearchParams()
  const kinds: CommunityReportKind[] = register ? ['coverage', 'register'] : ['coverage']
  const asked = params.get('report') as CommunityReportKind | null
  const kind = asked && kinds.includes(asked) ? asked : kinds[0]
  const icon = { coverage: IconUsersGroup, register: IconFileCertificate }
  return (
    <Tabs value={kind} variant="pills" keepMounted={false} onChange={(v) => setParams(v ? { report: v } : {}, { replace: true })}>
      <Tabs.List mb="md">
        {kinds.map((k) => {
          const Icon = icon[k]
          return <Tabs.Tab key={k} value={k} leftSection={<Icon size={16} />}>{t(`reports.${k}.title`)}</Tabs.Tab>
        })}
      </Tabs.List>
      {kinds.map((k) => (
        <Tabs.Panel key={k} value={k}>
          <CommunityReportPanel kind={k} />
        </Tabs.Panel>
      ))}
    </Tabs>
  )
}
