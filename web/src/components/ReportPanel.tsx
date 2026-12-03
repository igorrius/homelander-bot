import { Alert, Button, Card, Group, SegmentedControl, Skeleton, Stack, Text } from '@mantine/core'
import { IconDownload, IconReportAnalytics } from '@tabler/icons-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { apiBlob } from '../api/client'
import { useReportPreview, type ReportFormat, type ReportLevel } from '../api/reports'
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

/** Where a report's files are: the path of a file in a format, level and language, and its download name. */
export interface ReportFiles {
  /** Names the report for the preview's cache. */
  key: readonly unknown[]
  path(format: ReportFormat, level: ReportLevel, lang: string): string
  file(format: ReportFormat, level: ReportLevel): string
}

/**
 * A report's panel: the card's preview, the level (when there is a choice) with what it means, and the downloads.
 * The admin panel's Report tabs and the team's report in the cabinet.
 */
export function ReportPanel({ files, levels = ['open', 'closed'], formats = ['pdf', 'png', 'csv'], closedHint, testId, post }: {
  files: ReportFiles
  levels?: ReportLevel[]
  formats?: ReportFormat[]
  /** What the closed level shows, in words (each report says it its own way). */
  closedHint: string
  testId?: string
  /** Post to chats, for those who may post the report's card. */
  post?: ReactNode
}) {
  const { t, i18n } = useTranslation()
  const [level, setLevel] = useState<ReportLevel>(levels[0] ?? 'open')
  const preview = useReportPreview(files.key, files.path('svg', level, i18n.language))
  const url = preview.data
  const { busy, error, download } = useReportDownload()
  return (
    <Card withBorder data-testid={testId}>
      <Stack gap="md">
        <Group justify="space-between" gap="sm">
          {levels.length > 1 ? (
            <SegmentedControl data-testid="report-level" value={level} onChange={(v) => setLevel(v as ReportLevel)} aria-label={t('reports.level.label')}
              data={levels.map((l) => ({ value: l, label: t(`reports.level.${l}`) }))} />
          ) : <span />}
          <Group gap="xs">
            {formats.map((f) => (
              <Button key={f} variant="light" size="sm" leftSection={<IconDownload size={16} />} loading={busy === f}
                disabled={busy !== null && busy !== f} onClick={() => download(f, files.path(f, level, i18n.language), files.file(f, level))}>
                {t(`reports.format.${f}`)}
              </Button>
            ))}
            {post}
          </Group>
        </Group>
        <Text size="sm" c="dimmed">{level === 'closed' ? closedHint : t('reports.level.openHint')}</Text>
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

/** A button that downloads the open level as a PDF in the person's language: the cabinet's Report. */
export function ReportPdfButton({ path, file, label }: { path: (lang: string) => string; file: string; label?: string }) {
  const { t, i18n } = useTranslation()
  const { busy, error, download } = useReportDownload()
  return (
    <Stack gap="xs" align="flex-start">
      <Button variant="light" leftSection={<IconReportAnalytics size={18} />} loading={busy !== null}
        onClick={() => download('pdf', path(i18n.language), file)}>
        {label ?? t('reports.button')}
      </Button>
      {error !== null && <Alert color="red" data-testid="report-error">{errorText(t, error)}</Alert>}
    </Stack>
  )
}
