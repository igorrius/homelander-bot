import { Alert, Button, Card, Group, SegmentedControl, Skeleton, Stack, Text } from '@mantine/core'
import { IconDownload, IconReportAnalytics } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { apiBlob } from '../api/client'
import { pollReportFile, pollReportPath, usePollReportPreview, type ReportFormat, type ReportLevel } from '../api/polls'
import { saveBlob } from '../lib/csvLines'
import { errorText } from '../lib/errors'

/** Downloads a report file; remembers which one is on its way and the last error. */
function useReportDownload() {
  const [busy, setBusy] = useState<string | null>(null)
  const [error, setError] = useState<unknown>(null)
  const download = async (key: string, path: string, name: string) => {
    setBusy(key)
    setError(null)
    try {
      saveBlob(await apiBlob(path), name)
    } catch (e) {
      setError(e)
    } finally {
      setBusy(null)
    }
  }
  return { busy, error, download }
}

const formats: ReportFormat[] = ['pdf', 'png', 'csv']

/** The Report tab of a poll in the admin panel: the card's preview, the level, and the downloads. */
export function AdminPollReport({ pollId }: { pollId: number }) {
  const { t, i18n } = useTranslation()
  const [level, setLevel] = useState<ReportLevel>('open')
  const preview = usePollReportPreview(pollId, level, i18n.language)
  const url = preview.data
  const { busy, error, download } = useReportDownload()
  return (
    <Card withBorder data-testid="poll-report">
      <Stack gap="md">
        <Group justify="space-between" gap="sm">
          <SegmentedControl data-testid="report-level" value={level} onChange={(v) => setLevel(v as ReportLevel)} aria-label={t('reports.level.label')}
            data={[{ value: 'open', label: t('reports.level.open') }, { value: 'closed', label: t('reports.level.closed') }]} />
          <Group gap="xs">
            {formats.map((f) => (
              <Button key={f} variant="light" size="sm" leftSection={<IconDownload size={16} />} loading={busy === f}
                disabled={busy !== null && busy !== f} onClick={() => download(f, pollReportPath(pollId, f, level, i18n.language), pollReportFile(pollId, f, level))}>
                {t(`reports.format.${f}`)}
              </Button>
            ))}
          </Group>
        </Group>
        <Text size="sm" c="dimmed">{t(`reports.level.${level}Hint`)}</Text>
        {error !== null && <Alert color="red" data-testid="report-error">{errorText(t, error)}</Alert>}
        {preview.isError ? (
          <Alert color="red" data-testid="report-error">{errorText(t, preview.error)}</Alert>
        ) : url ? (
          <img src={url} alt={t('reports.preview')} data-testid="report-preview"
            style={{ width: '100%', maxWidth: 640, aspectRatio: '1 / 1', alignSelf: 'center', border: '1px solid var(--mantine-color-default-border)', borderRadius: 8 }} />
        ) : (
          <Skeleton w="100%" maw={640} style={{ aspectRatio: '1 / 1', alignSelf: 'center' }} radius="md" />
        )}
      </Stack>
    </Card>
  )
}

/** The cabinet's Report button: the open level as a PDF, in the person's language. */
export function CabinetReportButton({ pollId }: { pollId: number }) {
  const { t, i18n } = useTranslation()
  const { busy, error, download } = useReportDownload()
  return (
    <Stack gap="xs" align="flex-start">
      <Button variant="light" leftSection={<IconReportAnalytics size={18} />} loading={busy !== null}
        onClick={() => download('pdf', `/polls/${pollId}/report/pdf?lang=${i18n.language}`, pollReportFile(pollId, 'pdf', 'open'))}>
        {t('reports.button')}
      </Button>
      {error !== null && <Alert color="red" data-testid="report-error">{errorText(t, error)}</Alert>}
    </Stack>
  )
}
