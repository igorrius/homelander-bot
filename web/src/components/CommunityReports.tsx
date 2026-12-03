import { Group, Paper, Progress, SimpleGrid, Stack, Tabs, Text, Title } from '@mantine/core'
import { IconBuildingCommunity, IconFileCertificate, IconUsersGroup } from '@tabler/icons-react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'
import {
  cabinetCommunityReportPath, communityReportFile, communityReportPath, useCommunitySummary, type CommunityReportKind,
} from '../api/communityReports'
import { adminCardBase } from '../api/reportCards'
import { PostToChats } from './PostToChats'
import { ReportPanel, ReportPdfButton } from './ReportPanel'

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

function Share({ label, done, of, note, kind }: { label: string; done: number; of: number; note?: string; kind: CommunityReportKind }) {
  const { t, i18n } = useTranslation()
  const pct = of > 0 ? Math.round((done / of) * 100) : 0
  const n = (v: number) => v.toLocaleString(i18n.language === 'uk' ? 'uk-UA' : 'en-GB')
  return (
    <Paper withBorder p="md" data-testid={`community-${kind}`}>
      <Stack gap={6}>
        <Text size="sm" c="dimmed">{label}</Text>
        <Group gap={6} align="baseline">
          <Text fw={700} size="xl">{n(done)}</Text>
          <Text size="sm" c="dimmed">{t('cabinet.numbers.of', { of: n(of), pct })}</Text>
        </Group>
        <Progress value={pct} color="teal" size="sm" aria-label={label} />
        {note && <Text size="xs" c="dimmed">{note}</Text>}
        <ReportPdfButton label={t(`reports.${kind}.button`)} path={(lang) => cabinetCommunityReportPath(kind, lang)} file={communityReportFile(kind, 'pdf', 'open')} />
      </Stack>
    </Paper>
  )
}

/** The cabinet's "Our community in numbers" on My home: the open level's counts with each report's PDF. */
export function CommunityNumbers() {
  const { t } = useTranslation()
  const q = useCommunitySummary()
  if (!q.data) return null
  const { coverage, register } = q.data
  return (
    <Stack gap="sm" mt="lg" data-testid="community-numbers">
      <Group gap="xs">
        <IconBuildingCommunity size={18} stroke={1.7} color="var(--mantine-color-teal-filled)" />
        <Title order={3} size="h5">{t('cabinet.numbers.title')}</Title>
      </Group>
      <Text size="sm" c="dimmed">{t('cabinet.numbers.hint')}</Text>
      <SimpleGrid cols={{ base: 1, sm: register ? 2 : 1 }} spacing="sm">
        <Share kind="coverage" label={t(coverage.apartments ? 'cabinet.numbers.coverage' : 'cabinet.numbers.coveragePremises')}
          done={coverage.covered} of={coverage.premises} />
        {register && (
          <Share kind="register" label={t('cabinet.numbers.ownership')} done={register.verified} of={register.premises}
            note={register.pending > 0 ? t('cabinet.numbers.pending', { count: register.pending }) : undefined} />
        )}
      </SimpleGrid>
    </Stack>
  )
}
