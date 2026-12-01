import { Alert, Anchor, Button, Card, FileInput, Group, Loader, Select, SimpleGrid, Stack, Text, Title } from '@mantine/core'
import { IconDownload, IconFileTypeCsv } from '@tabler/icons-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useHouses } from '../../../api/admin'
import { exportUrl, useImportPremises, type ImportResult } from '../../../api/stock'
import { pickLines, saveBlob } from '../../../lib/csvLines'
import { useApiErrors } from '../../../lib/errors'
import { orderedHouses } from '../../../lib/premises'
import { ImportPreview } from './ImportPreview'
import { StockHeader } from './StockHeader'

const docs = 'https://igorrius.github.io/homelander-bot/'

/**
 * Areas and premises from a spreadsheet: download the stock as CSV, fill it in, upload it, look at
 * what would change (nothing is written yet), then apply.
 */
export function ImportPage() {
  const { t, i18n } = useTranslation()
  const houses = useHouses(false)
  const [house, setHouse] = useState<string | null>(null)
  const [file, setFile] = useState<File | null>(null)
  const [preview, setPreview] = useState<ImportResult | null>(null)
  const [done, setDone] = useState<ImportResult | null>(null)
  // The applied file, to hand back the lines it skipped.
  const [doneFile, setDoneFile] = useState<File | null>(null)
  const run = useImportPremises()
  const { message, fields } = useApiErrors(run.error)
  // A problem with the file shows under the input; anything else (a number taken meanwhile) above the preview.
  const problem = message ?? (Object.entries(fields).filter(([k]) => k !== 'file').map(([, v]) => v).join('; ') || null)
  const lang = i18n.language.startsWith('uk') ? 'uk' : 'en'
  const houseKey = house === 'common' ? 'common' : house ? Number(house) : undefined
  const choose = (f: File | null) => {
    setFile(f)
    setPreview(null)
    setDone(null)
    setDoneFile(null)
    run.reset()
    if (f) run.mutate({ file: f, dryRun: true }, { onSuccess: setPreview })
  }
  const apply = () => {
    if (!file) return
    run.mutate({ file, dryRun: false }, {
      onSuccess: (res) => {
        setDone(res)
        setDoneFile(file)
        setPreview(null)
        setFile(null)
      },
    })
  }
  /** Saves the skipped lines of `from` with its header, as they were in the file. */
  const downloadSkipped = (res: ImportResult, from: File | null) => {
    if (!from) return
    const lines = res.lines.filter((l) => l.outcome === 'error').map((l) => l.line)
    void pickLines(from, lines).then((blob) => saveBlob(blob, from.name.replace(/\.csv$/i, '') + '-errors.csv'))
  }
  return (
    <Stack>
      <StockHeader view="import" />
      <SimpleGrid cols={{ base: 1, md: preview ? 1 : 2 }}>
        {/* Once a file is checked the download step is done: the page keeps to the file and its preview. */}
        {!preview && (
          <Card>
            <Stack gap="sm">
              <Title order={3} size="h4">{t('admin.import.download')}</Title>
              <Text size="sm" c="dimmed">{t('admin.import.downloadHint')}</Text>
              <Group align="flex-end" gap="sm">
                <Select label={t('admin.import.house')} value={house} onChange={setHouse} clearable placeholder={t('admin.import.allHouses')} w={200}
                  data={[...orderedHouses(houses.data ?? []).map((h) => ({ value: String(h.id), label: h.name })), { value: 'common', label: t('premise.common') }]} />
                <Button component="a" href={exportUrl(lang, houseKey)} download="premises.csv" variant="light" leftSection={<IconDownload size={16} />}>
                  {t('admin.import.downloadAll')}
                </Button>
              </Group>
              <Anchor href={`${docs}${lang === 'uk' ? 'uk/' : ''}guide/stock#import`} target="_blank" rel="noreferrer" size="sm">
                {t('admin.import.sample')}
              </Anchor>
            </Stack>
          </Card>
        )}
        <Card>
          <Stack gap="sm">
            <Title order={3} size="h4">{t('admin.import.upload')}</Title>
            <Text size="sm" c="dimmed">{t('admin.import.uploadHint')}</Text>
            <FileInput label={t('admin.import.file')} placeholder={t('admin.import.choose')} accept=".csv,text/csv" value={file} onChange={choose}
              clearable leftSection={<IconFileTypeCsv size={16} />} error={fields.file} />
            {run.isPending && !preview && (
              <Group gap="xs"><Loader size="sm" /><Text size="sm">{t('admin.import.checking')}</Text></Group>
            )}
            {problem && <Alert color="red">{problem}</Alert>}
            {done && (
              <Alert color="green" data-testid="import-done">
                {t('admin.import.done', { created: done.created, updated: done.updated, unchanged: done.unchanged, skipped: done.skipped })}
              </Alert>
            )}
          </Stack>
        </Card>
      </SimpleGrid>
      {preview && (
        <ImportPreview result={preview} busy={run.isPending} onApply={apply} onCancel={() => choose(null)}
          onDownloadSkipped={() => downloadSkipped(preview, file)} />
      )}
      {done && done.skipped > 0 && (
        <ImportPreview key={`done-${done.skipped}`} result={done} applied onCancel={() => choose(null)}
          onDownloadSkipped={() => downloadSkipped(done, doneFile)} />
      )}
    </Stack>
  )
}
